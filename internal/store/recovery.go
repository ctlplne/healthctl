package store

import (
	"context"
	"database/sql"
	"errors"

	"github.com/ctlplne/healthctl/internal/clinical"
)

// RecoverPending runs on startup of each application replica. Reads never
// dispatch a model call. A call that was waiting in the job queue is left for
// the worker pool to resume; any other interrupted call becomes a failure the
// user can retry.
func (s *Store) RecoverPending(ctx context.Context) error {
	rows, err := s.DB.QueryContext(ctx, "SELECT owner_id,id,payload FROM encounters")
	if err != nil {
		return err
	}
	defer rows.Close()
	// Keep only identifiers. A cursor can occupy the entire connection
	// pool, so release it before starting recovery transactions.
	var pending []interruptedCall
	for rows.Next() {
		var owner int
		var id string
		var b []byte
		if err := rows.Scan(&owner, &id, &b); err != nil {
			return err
		}
		e, err := s.decode(owner, id, b)
		if err != nil {
			return err
		}
		if task := e.PendingTask(); task != "" {
			pending = append(pending, interruptedCall{owner, id, e.Revision, task})
		}
	}
	if err = rows.Err(); err != nil {
		return err
	}
	if err = rows.Close(); err != nil {
		return err
	}
	for _, call := range pending {
		if err = s.recoverCall(ctx, call); err != nil {
			return err
		}
	}
	return nil
}

type interruptedCall struct {
	owner    int
	id       string
	revision int
	task     string
}

// RecoverUnclaimed repairs a previously closed reservation, including rows
// left by earlier releases. The encrypted record is read under the lock.
func (s *Store) RecoverUnclaimed(ctx context.Context, owner int, e *clinical.Encounter, task string) error {
	return s.recoverCall(ctx, interruptedCall{owner, e.ID, e.Revision, task})
}

func (s *Store) recoverCall(ctx context.Context, call interruptedCall) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = s.recoverLocked(ctx, tx, call); err != nil {
		return err
	}
	return tx.Commit()
}

// FailLease makes a worker failure visible at exactly the same commit as
// the saved retry state. An expired or replaced worker has no authority.
func (s *Store) FailLease(ctx context.Context, job int64, attempt int, status, reason string) error {
	if status != "failed" && status != "superseded" {
		return ErrConflict
	}
	return s.closeInterrupted(ctx, `UPDATE model_jobs SET status=$3,error=$4,
        finished_at=clock_timestamp(),visit_session=NULL,lease_until=NULL
        WHERE id=$1 AND attempts=$2 AND status='running' AND lease_until>clock_timestamp()
        RETURNING owner_id,encounter_id,revision,task`, job, attempt, status, reason)
}

// ExpireLease claims one expired call for local recovery. A provider might
// already have completed it, so never dispatch a new request here.
func (s *Store) ExpireLease(ctx context.Context) error {
	return s.closeInterrupted(ctx, `UPDATE model_jobs SET status='failed',error='outcome_unknown',
        finished_at=clock_timestamp(),visit_session=NULL,lease_until=NULL
        WHERE id=(SELECT id FROM model_jobs WHERE status='running' AND lease_until<=clock_timestamp()
        ORDER BY id FOR UPDATE SKIP LOCKED LIMIT 1)
        RETURNING owner_id,encounter_id,revision,task`)
}

func (s *Store) closeInterrupted(ctx context.Context, query string, args ...any) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var call interruptedCall
	if err = tx.QueryRowContext(ctx, query, args...).Scan(&call.owner, &call.id, &call.revision, &call.task); err != nil {
		return err
	}
	if err = s.recoverLocked(ctx, tx, call); err != nil {
		return err
	}
	return tx.Commit()
}

// Use the same reservation lock as submission. Check for other live work in
// a separate READ COMMITTED statement after waiting for that lock.
func (s *Store) recoverLocked(ctx context.Context, tx *sql.Tx, call interruptedCall) error {
	var raw []byte
	err := tx.QueryRowContext(ctx, `SELECT payload FROM encounters
        WHERE owner_id=$1 AND id=$2 AND revision=$3 FOR UPDATE`, call.owner, call.id, call.revision).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	var reserved bool
	err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM model_jobs
        WHERE owner_id=$1 AND encounter_id=$2 AND revision=$3 AND task=$4 AND status IN ('queued','running'))`,
		call.owner, call.id, call.revision, call.task).Scan(&reserved)
	if err != nil || reserved {
		return err
	}
	e, err := s.decode(call.owner, call.id, raw)
	if err != nil {
		return err
	}
	if e.Revision != call.revision || e.PendingTask() != call.task {
		return nil
	}
	e.FailInterrupted(call.task)
	data, err := s.encode(call.owner, e)
	if err != nil {
		return err
	}
	result, err := tx.ExecContext(ctx, `UPDATE encounters SET payload=$1,revision=$2,updated_at=now()
        WHERE owner_id=$3 AND id=$4 AND revision=$5`, data, e.Revision, call.owner, call.id, call.revision)
	if err != nil {
		return err
	}
	if n, err := result.RowsAffected(); err != nil || n != 1 {
		return ErrConflict
	}
	return nil
}
