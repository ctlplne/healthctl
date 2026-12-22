package server

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// Read one scheduler record for the journal and operator snapshot. Calculate
// age on the clock that recorded it, without trusting the browser clock.
type backupStatus struct {
	Recorded        bool       `json:"recorded"`
	State           string     `json:"state"`
	LastAttempt     *time.Time `json:"lastAttempt,omitempty"`
	LastSuccess     *time.Time `json:"lastSuccess,omitempty"`
	LastError       string     `json:"lastError,omitempty"`
	DestinationKind string     `json:"destinationKind,omitempty"`
	AgeSeconds      *int64     `json:"ageSeconds,omitempty"`
}

func readBackupStatus(ctx context.Context, db interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}) (backupStatus, error) {
	status := backupStatus{State: "missing"}
	var now time.Time
	var failed bool
	var kind string
	err := db.QueryRowContext(ctx, `SELECT last_attempt, last_success, last_error<>'', destination_kind, now()
		FROM backup_status WHERE id=1`).Scan(&status.LastAttempt, &status.LastSuccess, &failed, &kind, &now)
	if errors.Is(err, sql.ErrNoRows) {
		return status, nil
	}
	if err != nil {
		return status, err
	}
	status.Recorded = true
	switch kind {
	case "host", "docker_volume", "desktop_manual":
		status.DestinationKind = kind
	default:
		status.DestinationKind = "other"
	}
	if failed {
		status.LastError = "dump_failed"
	}
	switch {
	case status.LastAttempt.After(now) || (status.LastSuccess != nil && status.LastSuccess.After(*status.LastAttempt)):
		status.State = "clock"
		return status, nil
	case failed:
		status.State = "failed"
	case status.LastSuccess == nil:
		return status, nil
	case now.Sub(*status.LastSuccess) > 72*time.Hour:
		status.State = "overdue"
	default:
		status.State = "current"
	}
	if status.LastSuccess != nil {
		seconds := int64(now.Sub(*status.LastSuccess) / time.Second)
		status.AgeSeconds = &seconds
	}
	return status, nil
}

func (b backupStatus) readiness() (state, detail, action string) {
	state, detail, action = "attention", "No successful backup recorded.", "Check the backup worker. Make a new copy, keep it off this device and test a separate restore."
	if b.LastSuccess != nil && b.AgeSeconds != nil {
		detail = fmt.Sprintf("Last success %s, %d hours ago.", b.LastSuccess.UTC().Format(time.RFC3339), *b.AgeSeconds/3600)
	}
	switch b.State {
	case "current":
		state = "observed"
		action = "Check off-host custody, restore the archive separately and reconcile later deletions."
	case "missing":
		state = "missing"
	case "clock":
		detail = "The backup dates are inconsistent. The age of the last copy is unknown."
		action = "Check the database clock and backup timestamps. Create and verify a fresh archive, then recheck."
	case "failed":
		detail = "Latest backup attempt failed. " + detail
	case "overdue":
		detail += " More than 72 hours have elapsed."
	}
	return state, detail, action
}
