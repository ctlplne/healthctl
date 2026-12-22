package server

import (
	"context"
	"database/sql"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ctlplne/healthctl/internal/clinical"
	"github.com/ctlplne/healthctl/internal/store"
)

// Simulate a second process doing startup recovery while the original
// replica is alive. Both kinds of request must be protected in PostgreSQL.
func TestSynchronousReplicaRecoveryPostgres(t *testing.T) {
	db, _, _ := testStore(t)
	var cancelled, concurrent, peak atomic.Int32
	started, release := make(chan struct{}, 2), make(chan struct{}, 1)
	mock := blockingModel(t, started, release, &cancelled, &concurrent, &peak)
	defer mock.Close()
	defer close(release)
	base := mock.URL + "/v1"
	t.Setenv("CLINICAL_ALLOWED_ENDPOINTS", base)
	s := newTestServer(db, io.Discard)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	s.Lifetime = ctx
	c := caller{h: s.Handler()}
	c.signup(t)
	cfg := clinical.ProviderRef{Kind: "compatible", Endpoint: base, Model: "fixture", Structured: "prompt"}
	selectProvider(t, c, cfg)
	body := intake(cfg, "Fictional first shoulder concern")
	done := make(chan *httptest.ResponseRecorder, 1)
	go func() { done <- c.call("POST", "/api/encounters", body) }()
	select {
	case <-started:
	case <-time.After(15 * time.Second):
		t.Fatal("no synchronous call")
	}
	if err := db.RecoverPending(ctx); err != nil {
		t.Fatal(err)
	}
	release <- struct{}{}
	var result clinical.Encounter
	check(t, <-done, 200, &result)
	if len(result.Turns) != 1 || result.Failure != "" {
		t.Fatal("lost healthy request")
	}
	var replay clinical.Encounter
	check(t, c.call("POST", "/api/encounters", body), 200, &replay)
	if replay.ID != result.ID || replay.Revision != result.Revision || len(started) != 0 {
		t.Fatal("duplicate request")
	}
}

func TestExpiredWorkerDiscardedPostgres(t *testing.T) {
	db, _, _ := testStore(t)
	var cancelled, concurrent, peak atomic.Int32
	started, release := make(chan struct{}, 2), make(chan struct{}, 1)
	mock := blockingModel(t, started, release, &cancelled, &concurrent, &peak)
	defer mock.Close()
	defer close(release)
	base := mock.URL + "/v1"
	t.Setenv("CLINICAL_ALLOWED_ENDPOINTS", base)
	s := newTestServer(db, io.Discard)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	s.Lifetime = ctx
	c := caller{h: s.Handler()}
	c.signup(t)
	cfg := clinical.ProviderRef{Kind: "compatible", Endpoint: base, Model: "fixture", Structured: "prompt"}
	selectProvider(t, c, cfg)
	body := intake(cfg, "Fictional second shoulder concern")
	e := postAsync(t, c, body)
	select {
	case <-started:
	case <-time.After(15 * time.Second):
		t.Fatal("no asynchronous call")
	}
	if _, err := db.DB.ExecContext(ctx, "UPDATE model_jobs SET lease_until=clock_timestamp()-interval '1 second' WHERE encounter_id=$1", e.ID); err != nil {
		t.Fatal(err)
	}
	second := newTestServer(db, io.Discard)
	second.expireJob(ctx)
	release <- struct{}{}
	waitFor(t, "late response to drain", func() bool {
		r := s.jobRunner()
		r.mu.Lock()
		defer r.mu.Unlock()
		_, ok := r.running[e.ID]
		return !ok
	})
	before := e.Answers
	e = clinical.Encounter{}
	check(t, c.call("POST", "/api/encounters", body), 200, &e)
	if e.Pending != "" || e.FailedTask != "interview" || !strings.Contains(e.Failure, "charge") || len(before) != 2 || !reflect.DeepEqual(before, e.Answers) || len(e.Turns) != 0 || len(started) != 0 {
		t.Fatal("expiry must keep answers, show cost uncertainty and never resubmit")
	}
	var status, reason string
	if err := db.DB.QueryRowContext(ctx, "SELECT status,error FROM model_jobs WHERE encounter_id=$1", e.ID).Scan(&status, &reason); err != nil || status != "failed" || reason != "outcome_unknown" {
		t.Fatal("lost expiry decision", err, status, reason)
	}
	release <- struct{}{}
	command(t, c, &e, object{"action": "retry"})
	if len(started) != 1 || e.Pending != "" || len(e.Turns) != 1 {
		t.Fatal("explicit retry did not produce exactly one saved reply")
	}
}

func reservedVisit(t *testing.T) (*Server, *clinical.Encounter, modelJob) {
	t.Helper()
	db, _, _ := testStore(t)
	mock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("an unattended call was dispatched")
		w.WriteHeader(400)
	}))
	t.Cleanup(mock.Close)
	cfg := clinical.ProviderRef{Kind: "compatible", Endpoint: mock.URL + "/v1", Model: "fixture", Structured: "prompt"}
	t.Setenv("CLINICAL_ALLOWED_ENDPOINTS", cfg.Endpoint)
	s := newTestServer(db, io.Discard)
	ctx := t.Context()
	life, stop := context.WithCancel(ctx)
	s.Lifetime = life
	defer stop()
	c := caller{h: s.Handler()}
	c.signup(t)
	selectProvider(t, c, cfg)
	stop()
	e, err := clinical.New(token(16), clinical.Intake{Age: 38, Concern: "Fictional wait at the desk", NoticeVersion: clinical.NoticeVersion}, cfg, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, fresh, err := db.Create(ctx, 1, e, token(12), []byte("test"), cfg); err != nil || !fresh {
		t.Fatal(err)
	}
	j, err := s.reserve(ctx, 1, e, e.PendingTask(), false, false)
	if err != nil {
		t.Fatal(err)
	}
	return s, e, j
}

// Hold the encounter lock after the worker has acquired its job lock.
// The deadline must be checked again after the blocked write, before commit.
func TestLeaseExpiresDuringWritePostgres(t *testing.T) {
	s, e, j := reservedVisit(t)
	db, ctx := s.Store, t.Context()
	tx, err := db.DB.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, "SELECT id FROM encounters WHERE id=$1 FOR UPDATE", e.ID); err != nil {
		t.Fatal(err)
	}
	if _, err = db.DB.ExecContext(ctx, "UPDATE model_jobs SET lease_until=clock_timestamp()+interval '2 seconds' WHERE id=$1", j.id); err != nil {
		t.Fatal(err)
	}
	rev := e.Revision
	e.Fail(j.task)
	done := make(chan error, 1)
	go func() { done <- db.FinishLease(ctx, 1, e, rev, j.id, j.attempts) }()
	waitFor(t, "active attempt to acquire the job lock", func() bool {
		var id int64
		err := db.DB.QueryRowContext(ctx, "SELECT id FROM model_jobs WHERE id=$1 FOR UPDATE SKIP LOCKED", j.id).Scan(&id)
		if errors.Is(err, sql.ErrNoRows) {
			return true
		}
		if err != nil {
			t.Fatal(err)
		}
		return false
	})
	waitFor(t, "lease to expire in database time", func() bool {
		var expired bool
		if err := db.DB.QueryRowContext(ctx, "SELECT lease_until<=clock_timestamp() FROM model_jobs WHERE id=$1", j.id).Scan(&expired); err != nil {
			t.Fatal(err)
		}
		return expired
	})
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	if err := <-done; !errors.Is(err, store.ErrConflict) {
		t.Fatal("late commit", err)
	}
	fresh, err := db.Get(ctx, 1, e.ID)
	if err != nil || fresh.Revision != rev || fresh.PendingTask() != j.task {
		t.Fatal("stale write made visible", err)
	}
	s.expireJob(ctx)
	fresh, err = db.Get(ctx, 1, e.ID)
	if err != nil || fresh.FailedTask != j.task || !strings.Contains(fresh.Failure, "charge") {
		t.Fatal("expired lease lost retry instructions", err)
	}
}

// A visit-link revocation can close a queued job before it is ever picked
// up. A crash can also separate the terminal job update from the saved
// encounter. Neither case may leave a spinner until the next restart.
func TestRevokedWaiterRecoveryPostgres(t *testing.T) {
	s, e, j := reservedVisit(t)
	ctx := t.Context()
	db := s.Store
	if _, err := db.DB.ExecContext(ctx, `UPDATE model_jobs SET status='superseded',lease_until=NULL,finished_at=now(),visit_session=NULL WHERE id=$1`, j.id); err != nil {
		t.Fatal(err)
	}
	s.expireJob(ctx)
	next, err := db.Get(ctx, 1, e.ID)
	if err != nil || next.Pending != "" || next.FailedTask != j.task || next.Revision <= e.Revision || !reflect.DeepEqual(next.Answers, e.Answers) {
		t.Fatal("lost history or stranded wait after access withdrawal", err)
	}
	s.expireJob(ctx)
	again, err := db.Get(ctx, 1, e.ID)
	if err != nil || again.Revision != next.Revision {
		t.Fatal("recovered twice", err)
	}
	if s.renewJob(ctx, j) {
		t.Fatal("restored a revoked job")
	}
}

// An observer of the terminal state must be able to reopen the saved history
// immediately. Hold the chart row to make the earlier two-write gap explicit.
func TestInterruptedJobVisibilityPostgres(t *testing.T) {
	s, e, j := reservedVisit(t)
	ctx, db := t.Context(), s.Store
	tx, err := db.DB.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, "SELECT id FROM encounters WHERE id=$1 FOR UPDATE", e.ID); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		s.finishJob(j, "failed", "panic")
	}()
	waitFor(t, "the job write to start", func() bool {
		select {
		case <-done:
			return true
		default:
		}
		var locked int64
		err := db.DB.QueryRowContext(ctx, "SELECT id FROM model_jobs WHERE id=$1 FOR UPDATE SKIP LOCKED", j.id).Scan(&locked)
		if errors.Is(err, sql.ErrNoRows) {
			return true
		}
		if err != nil {
			t.Fatal(err)
		}
		return false
	})
	var visible string
	if err = tx.QueryRowContext(ctx, "SELECT status FROM model_jobs WHERE id=$1", j.id).Scan(&visible); err != nil {
		t.Fatal(err)
	}
	if err = tx.Commit(); err != nil {
		t.Fatal(err)
	}
	<-done
	if visible != "running" {
		t.Fatalf("the job became %s before the history could change", visible)
	}
	st := jobStatus(t, s, e.ID)
	fresh, err := db.Get(ctx, 1, e.ID)
	if err != nil || len(st) != 1 || st[0] != "failed" || fresh.State != clinical.StateFailedRecoverably ||
		fresh.Pending != "" || fresh.FailedTask != j.task || !strings.Contains(fresh.Failure, "charge") ||
		!reflect.DeepEqual(fresh.Answers, e.Answers) || fresh.Revision != e.Revision+1 {
		t.Fatal("failed job and retry state differ", err)
	}
}

func TestRecoveryWithOneConnectionPostgres(t *testing.T) {
	s, e, j := reservedVisit(t)
	db := s.Store
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	db.DB.SetMaxOpenConns(1)
	if err := db.RecoverPending(ctx); err != nil {
		t.Fatal(err)
	}
	fresh, err := db.Get(ctx, 1, e.ID)
	if err != nil || fresh.PendingTask() != j.task || fresh.Revision != e.Revision {
		t.Fatal("healthy job lost during startup", err)
	}
	if _, err = db.DB.ExecContext(ctx, "UPDATE model_jobs SET status='failed',lease_until=NULL WHERE id=$1", j.id); err != nil {
		t.Fatal(err)
	}
	if err = db.RecoverPending(ctx); err != nil {
		t.Fatal(err)
	}
	fresh, err = db.Get(ctx, 1, e.ID)
	if err != nil || fresh.Pending != "" || fresh.FailedTask != j.task || fresh.Revision != e.Revision+1 {
		t.Fatal("interrupted job not recovered", err)
	}
}
