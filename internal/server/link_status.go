package server

import (
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
)

const linkStatusRoute = "GET /api/clinic/visits/{id}/link/status"

// Derive an opaque comparison value from the stored digest. Neither the
// one-time display text nor the persisted lookup key goes to the status API.
func visitLinkVersion(digest []byte) string {
	return fmt.Sprintf("%x", sha256.Sum256(append([]byte("visit-display-v1:"), digest...)))
}

// Only the issuing account may check its display. Recheck department,
// registration and assignment in case they changed since issuance.
func (s *Server) visitLinkStatus(w http.ResponseWriter, r *http.Request, owner int) error {
	ctx, c := r.Context(), callerOf(r.Context())
	id := r.PathValue("id")
	tx, err := s.Store.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = s.lockRegistrar(ctx, tx, c); err != nil {
		return err
	}
	scope, err := visitScope(ctx, tx, c, "", id)
	if err != nil {
		return err
	}
	if !s.currentDepartment(c, scope) {
		return sql.ErrNoRows
	}
	var digest []byte
	var remaining int64
	err = tx.QueryRowContext(ctx, `SELECT link_digest,
 floor(extract(epoch FROM (link_expires_at-clock_timestamp()))*1000)::bigint
 FROM visits WHERE owner_id=$1 AND id=$2 AND link_digest IS NOT NULL
 AND link_expires_at>clock_timestamp() AND COALESCE(link_issuer,0)=$3
 AND (NOT $4 OR clinician_id=$3) FOR SHARE`,
		owner, id, c.Account, c.Role == roleClinician).Scan(&digest, &remaining)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	status := object{"active": false}
	if err == nil && remaining > 0 && len(digest) == sha256.Size {
		status = object{"active": true, "linkVersion": visitLinkVersion(digest), "remainingMs": remaining}
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	emit(w, 200, status)
	return nil
}
