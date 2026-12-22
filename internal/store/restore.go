package store

import (
	"context"
	"database/sql"
	"errors"
)

// MarkRestore is for pre-024 or third-party dumps which cannot be detected.
// It can only run while the installation is stopped.
func (s *Store) MarkRestore(ctx context.Context) error {
	return s.maintenance(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, "DELETE FROM installation_access")
		return err
	})
}

// CheckRestore runs BEFORE recovery, schedulers, identity and HTTP. An
// advisory transaction lock serializes simultaneous first starts. On a
// crash the marker and all revocations either both commit or both roll back.
func (s *Store) CheckRestore(ctx context.Context) (bool, error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return true, err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(781341917)"); err != nil {
		return true, err
	}
	var pending bool
	err = tx.QueryRowContext(ctx, "SELECT pending FROM installation_access WHERE singleton FOR UPDATE").Scan(&pending)
	if errors.Is(err, sql.ErrNoRows) {
		for _, query := range []string{
			"DELETE FROM sessions", "DELETE FROM org_login_attempts", "DELETE FROM brief_access", "DELETE FROM consultation_briefs", "DELETE FROM visit_answer_checks", "DELETE FROM chatgpt_vault",
			// Invalidate every pre-restore assignment form, including visits
			// whose invitations were already revoked. Never reassign here.
			"UPDATE visits SET link_digest=NULL, link_expires_at=NULL, assignment_version=gen_random_uuid()",
			"UPDATE model_jobs SET status='superseded', lease_until=NULL, visit_session=NULL, finished_at=now() WHERE status IN ('running','queued')",
			"DELETE FROM backup_status",
			"UPDATE model_request_limits SET review_required=true,revision=revision+1 WHERE request_limit IS NOT NULL",
			"INSERT INTO audit_events(owner_id,event) SELECT 1,'maintenance_started' FROM owners WHERE id=1",
			"INSERT INTO installation_access VALUES(true,true)",
		} {
			if _, err = tx.ExecContext(ctx, query); err != nil {
				return true, err
			}
		}
		pending = true
	} else if err != nil {
		return true, err
	}
	return pending, tx.Commit()
}

func (s *Store) CompleteReview(ctx context.Context) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var changed bool
	if err = tx.QueryRowContext(ctx, "UPDATE installation_access SET pending=false WHERE singleton AND pending RETURNING true").Scan(&changed); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "DELETE FROM sessions"); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO audit_events(owner_id,event) VALUES(1,'maintenance_ended')"); err != nil {
		return err
	}
	return tx.Commit()
}
