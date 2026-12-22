package server

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"os"
	"strconv"
	"sync"
	"time"

	"github.com/ctlplne/healthctl/internal/clinical"
	"github.com/ctlplne/healthctl/internal/store"
)

// Background model calls run as rows in model_jobs. A bounded pool of workers
// claims them, one encounter at a time, recovers from a panic in one call and,
// after a restart, picks up calls that were running. A newer submission to the
// same encounter supersedes an older call: a queued one is skipped and a
// running one is cancelled, so it stops spending tokens on an answer that
// could no longer be saved.

const maxJobAttempts = 3

type jobRunner struct {
	once    sync.Once
	wake    chan struct{}
	mu      sync.Mutex
	running map[string]runningJob // encounter ID
	workers workerLoad
}

type runningJob struct {
	id       int64
	revision int
	cancel   context.CancelFunc
}

type modelJob struct {
	id          int64
	owner       int
	encounterID string
	task        string
	revision    int
	localPlan   bool
	attempts    int
}

func (s *Server) jobRunner() *jobRunner {
	s.jobsInit.Do(func() { s.jobs = &jobRunner{wake: make(chan struct{}, 1), running: map[string]runningJob{}} })
	return s.jobs
}

func workerCount() int {
	n, err := strconv.Atoi(os.Getenv("CLINICAL_MODEL_WORKERS"))
	if err != nil || n < 1 {
		return 2
	}
	return min(n, 8)
}

// Only legacy, unleased jobs resume automatically after a restart.
func (s *Server) startWorkers() {
	j := s.jobRunner()
	j.once.Do(func() {
		ctx := s.Lifetime
		if ctx == nil {
			ctx = context.Background()
		}
		if _, err := s.Store.DB.ExecContext(ctx, "UPDATE model_jobs SET status='queued' WHERE status='running' AND lease_until IS NULL"); err != nil && s.Logger != nil {
			s.Logger.Print("event=model_jobs_resume_unavailable")
		}
		for range workerCount() {
			go s.work(ctx)
		}
		j.notify()
	})
}

func (j *jobRunner) notify() {
	select {
	case j.wake <- struct{}{}:
	default:
	}
}

// reserve binds every external call to its saved revision before sending it.
// The encounter lock serializes this decision with startup recovery. Direct
// calls own their lease immediately and are never available for queue pickup.
func (s *Server) reserve(ctx context.Context, owner int, e *clinical.Encounter, task string, localPlan, async bool) (modelJob, error) {
	j := modelJob{owner: owner, encounterID: e.ID, task: task, revision: e.Revision, localPlan: localPlan}
	var session any
	if c := callerOf(ctx); c.Role == rolePatient {
		d := sha256.Sum256([]byte(c.raw))
		session = d[:]
	}
	err := s.Store.DB.QueryRowContext(ctx, `INSERT INTO model_jobs
		(owner_id,encounter_id,task,revision,local_plan,status,visit_session,attempts,started_at,lease_until)
		SELECT owner_id,id,$3,revision,$5,
		       CASE WHEN $7 THEN 'queued' ELSE 'running' END,$6,
		       CASE WHEN $7 THEN 0 ELSE 1 END,
		       CASE WHEN NOT $7 THEN clock_timestamp() END,
		       CASE WHEN NOT $7 THEN clock_timestamp()+interval '45 seconds' END
		FROM encounters WHERE owner_id=$1 AND id=$2 AND revision=$4 FOR UPDATE
		ON CONFLICT (encounter_id) WHERE status='running' DO NOTHING
		RETURNING id,attempts`, owner, e.ID, task, e.Revision, localPlan, session, async).Scan(&j.id, &j.attempts)
	if errors.Is(err, sql.ErrNoRows) {
		return j, store.ErrConflict
	}
	if err == nil && async {
		s.startWorkers()
		s.jobRunner().notify()
	}
	return j, err
}

// supersede skips queued calls and cancels a running call for older revisions
// of this encounter.
func (s *Server) supersede(ctx context.Context, encounterID string, revision int) {
	_, _ = s.Store.DB.ExecContext(ctx, "UPDATE model_jobs SET status='superseded', finished_at=now(), visit_session=NULL WHERE encounter_id=$1 AND status='queued' AND revision<$2", encounterID, revision)
	j := s.jobRunner()
	j.mu.Lock()
	if r, ok := j.running[encounterID]; ok && r.revision < revision {
		r.cancel()
	}
	j.mu.Unlock()
}

// Only background workers in this process contribute to capacity. Count
// main-workspace work separately, so a snapshot cannot expose activity in
// other journals. Direct requests and other replicas never occupy these slots.
type workerLoad struct {
	Busy     int `json:"busy"`
	Capacity int `json:"capacity"`
}

func (j *jobRunner) load() workerLoad {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.workers
}

func (j *jobRunner) changeLoad(capacity, busy int) {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.workers.Capacity += capacity
	j.workers.Busy += busy
}

func (s *Server) work(ctx context.Context) {
	j := s.jobRunner()
	j.changeLoad(1, 0)
	defer j.changeLoad(-1, 0)
	for ctx.Err() == nil {
		s.expireJob(ctx)
		job, ok, err := s.claim(ctx)
		if err != nil && ctx.Err() == nil && s.Logger != nil {
			s.Logger.Print("event=model_job_claim_unavailable")
		}
		if ok {
			if job.owner == 1 {
				j.changeLoad(0, 1)
			}
			s.runJob(ctx, job)
			if job.owner == 1 {
				j.changeLoad(0, -1)
			}
			continue
		}
		select {
		case <-ctx.Done():
			return
		case <-j.wake:
		case <-time.After(5 * time.Second):
		}
	}
}

// claim takes the oldest queued job whose encounter has no running call.
func (s *Server) claim(ctx context.Context) (modelJob, bool, error) {
	var job modelJob
	err := s.Store.DB.QueryRowContext(ctx, `UPDATE model_jobs SET status='running', started_at=now(), lease_until=clock_timestamp()+interval '45 seconds', attempts=attempts+1
		WHERE id = (SELECT q.id FROM model_jobs q WHERE q.status='queued'
			AND NOT EXISTS (SELECT 1 FROM model_jobs r WHERE r.encounter_id=q.encounter_id AND r.status='running')
			ORDER BY q.id FOR UPDATE SKIP LOCKED LIMIT 1)
		RETURNING id, owner_id, encounter_id, task, revision, local_plan, attempts`).Scan(&job.id, &job.owner, &job.encounterID, &job.task, &job.revision, &job.localPlan, &job.attempts)
	if errors.Is(err, sql.ErrNoRows) {
		return job, false, nil
	}
	return job, err == nil, err
}

func (s *Server) finishJob(job modelJob, status, reason string) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := s.Store.FailLease(ctx, job.id, job.attempts, status, reason); err != nil && !errors.Is(err, sql.ErrNoRows) && s.Logger != nil {
		s.Logger.Print("event=model_job_recovery_unavailable")
	}
}

// runJob runs one model call. The encounter is read again so a call only runs
// for the revision it was queued for. A panic is recorded as a failed job and
// a recoverable failure the user can retry.
func (s *Server) runJob(parent context.Context, job modelJob) (result *clinical.Encounter, resultErr error) {
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	j := s.jobRunner()
	j.mu.Lock()
	j.running[job.encounterID] = runningJob{job.id, job.revision, cancel}
	j.mu.Unlock()
	defer func() {
		j.mu.Lock()
		if r, ok := j.running[job.encounterID]; ok && r.id == job.id {
			delete(j.running, job.encounterID)
		}
		j.mu.Unlock()
	}()
	defer func() {
		if rec := recover(); rec != nil {
			if s.Logger != nil {
				s.Logger.Print("event=model_job_panic")
			}
			result, resultErr = nil, errors.New("model job interrupted")
			s.finishJob(job, "failed", "panic")
		}
	}()
	e, err := s.Store.Get(ctx, job.owner, job.encounterID)
	switch {
	case err != nil:
		s.finishJob(job, "failed", "encounter_unavailable")
		return nil, err
	case e.Revision != job.revision || e.PendingTask() != job.task:
		s.finishJob(job, "superseded", "")
		return nil, store.ErrConflict
	case job.attempts > maxJobAttempts:
		s.finishJob(job, "failed", "too_many_attempts")
		return nil, store.ErrConflict
	}
	if s.beforeModel != nil {
		s.beforeModel(e)
	}
	if !s.renewJob(ctx, job) {
		s.finishJob(job, "superseded", "authorization_changed")
		return nil, store.ErrConflict
	}
	go func() {
		ticker := time.NewTicker(10 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if !s.renewJob(ctx, job) {
					cancel()
					return
				}
			}
		}
	}()
	err = s.finishModel(context.WithValue(ctx, leaseKey{}, job), job.owner, e, job.task, job.localPlan)
	switch {
	case err == nil:
		// The result and completion were committed together.
		return e, nil
	case errors.Is(err, store.ErrConflict) || errors.Is(ctx.Err(), context.Canceled) && parent.Err() == nil:
		s.finishJob(job, "superseded", "")
		return nil, store.ErrConflict
	default:
		s.finishJob(job, "failed", "save_unavailable")
		if s.Logger != nil {
			s.Logger.Print("event=encounter_completion_unavailable")
		}
	}
	return nil, err
}

// saveFailure records a recoverable failure on a fresh copy of the encounter,
// so the history is kept and the user is told to retry.
func (s *Server) saveFailure(job modelJob) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	e, err := s.Store.Get(ctx, job.owner, job.encounterID)
	if err != nil || e.Revision != job.revision || e.PendingTask() != job.task {
		return
	}
	if err := s.Store.RecoverUnclaimed(ctx, job.owner, e, job.task); err != nil && s.Logger != nil {
		s.Logger.Print("event=model_job_recovery_unavailable")
	}
}

// Only legacy rows lack leases. Never implicitly retry an expired request:
// an upstream service might already have processed or billed it.
func (s *Server) expireJob(ctx context.Context) {
	var j modelJob
	err := s.Store.ExpireLease(ctx)
	if err == nil {
		return
	}
	if errors.Is(err, sql.ErrNoRows) {
		// Revocation can close an unclaimed job, and a worker can stop
		// between those writes on an earlier release.
		// A newer revision is never eligible for this repair.
		err = s.Store.DB.QueryRowContext(ctx, `SELECT j.id,j.owner_id,j.encounter_id,j.task,j.revision
			FROM model_jobs j JOIN encounters e ON e.owner_id=j.owner_id AND e.id=j.encounter_id AND e.revision=j.revision
			WHERE j.status IN ('failed','superseded')
			AND NOT EXISTS (SELECT 1 FROM model_jobs other WHERE other.encounter_id=j.encounter_id
			AND other.revision=j.revision AND other.status IN ('queued','running'))
			ORDER BY j.finished_at,j.id LIMIT 1`).Scan(&j.id, &j.owner, &j.encounterID, &j.task, &j.revision)
	}
	if err == nil {
		s.saveFailure(j)
	}
}

func (s *Server) renewJob(ctx context.Context, j modelJob) bool {
	res, err := s.Store.DB.ExecContext(ctx, `UPDATE model_jobs j SET lease_until=clock_timestamp()+interval '45 seconds'
 WHERE id=$1 AND attempts=$2 AND status='running' AND lease_until>clock_timestamp()
 AND EXISTS(SELECT 1 FROM encounters e WHERE e.owner_id=j.owner_id AND e.id=j.encounter_id AND e.revision=j.revision)
 AND (visit_session IS NULL OR EXISTS(SELECT 1 FROM sessions s JOIN visits v ON v.id=s.visit_id
 WHERE s.digest=j.visit_session AND v.encounter_id=j.encounter_id AND s.expires_at>now() AND v.link_expires_at>now()))`, j.id, j.attempts)
	if err != nil {
		return false
	}
	n, err := res.RowsAffected()
	return err == nil && n == 1
}

type leaseKey struct{}
