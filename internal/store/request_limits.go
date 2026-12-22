package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// Only one row per task is locked, even with several concurrent web and
// worker processes. Commit before handing the request to the transport.
// A crash or lost reply never refunds a possibly dispatched request.
func (s *Store) ReserveModelRequest(ctx context.Context, task string) (bool, error) {
	result, err := s.DB.ExecContext(ctx, `WITH today AS MATERIALIZED (SELECT (clock_timestamp() AT TIME ZONE 'UTC')::date AS day)
 UPDATE model_request_limits SET period=today.day,
 reserved=CASE WHEN period=today.day THEN reserved+1 ELSE 1 END
 FROM today WHERE task=$1 AND period<=today.day AND NOT review_required
 AND (request_limit IS NULL OR request_limit>CASE WHEN period=today.day THEN reserved ELSE 0 END)`, task)
	if err != nil {
		return false, err
	}
	n, err := result.RowsAffected()
	return n == 1, err
}

type RequestWindow struct {
	Task      string     `json:"task"`
	Revision  int64      `json:"revision"`
	Limit     *int       `json:"limit"`
	Reserved  int64      `json:"reserved"`
	Review    bool       `json:"review"`
	Resets    time.Time  `json:"resets"`
	ChangedAt *time.Time `json:"changedAt,omitempty"`
}

func (s *Store) RequestWindows(ctx context.Context) ([]RequestWindow, error) {
	rows, err := s.DB.QueryContext(ctx, `WITH today AS (SELECT (CURRENT_TIMESTAMP AT TIME ZONE 'UTC')::date AS day)
 SELECT task,revision,request_limit,CASE WHEN period<day THEN 0 ELSE reserved END,
 review_required OR period>day,(day+1)::timestamp AT TIME ZONE 'UTC',changed_at
 FROM model_request_limits CROSS JOIN today ORDER BY task`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []RequestWindow
	for rows.Next() {
		var w RequestWindow
		if err := rows.Scan(&w.Task, &w.Revision, &w.Limit, &w.Reserved, &w.Review, &w.Resets, &w.ChangedAt); err != nil {
			return nil, err
		}
		result = append(result, w)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(result) != 4 {
		return nil, errors.New("request limits incomplete")
	}
	return result, nil
}

// SetRequestLimit never resets the counter. A stale settings tab cannot
// replace a newer decision or silently lift the post-restore review.
func (s *Store) SetRequestLimit(ctx context.Context, session []byte, recent time.Duration, task string, revision int64, limit *int) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var owner int
	if err = tx.QueryRowContext(ctx, `SELECT owner_id FROM sessions WHERE digest=$1 AND owner_id=1 AND account_id IS NULL AND visit_id IS NULL AND expires_at>clock_timestamp() AND authenticated_at>clock_timestamp()-make_interval(secs=>$2) FOR SHARE`, session, recent.Seconds()).Scan(&owner); err != nil {
		return err
	}
	var event string
	err = tx.QueryRowContext(ctx, `UPDATE model_request_limits SET request_limit=$1,revision=revision+1,review_required=false,changed_at=clock_timestamp()
 WHERE task=$2 AND revision=$3 AND period<=(clock_timestamp() AT TIME ZONE 'UTC')::date
 RETURNING 'access request_limit '||task||' '||coalesce(request_limit::text,'unset')||' revision '||revision`, limit, task, revision).Scan(&event)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrConflict
	}
	if err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO audit_events(owner_id,actor,event) VALUES(1,'owner',$1)`, event); err != nil {
		return err
	}
	return tx.Commit()
}
