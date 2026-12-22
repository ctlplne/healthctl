package server

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/ctlplne/healthctl/internal/store"
)

func (s *Server) auditIntegrity(w http.ResponseWriter, r *http.Request, owner int) error {
	c, ctx := callerOf(r.Context()), r.Context()
	if owner != 1 || (c.Role != roleOwner && c.Role != roleAuditor) {
		return errForbidden
	}
	var prior string
	var after int64
	event := "audit_verified"
	if r.Method == "GET" {
		event = "audit_export"
		if q := r.URL.Query().Get("after"); q != "" {
			n, err := strconv.ParseInt(q, 10, 64)
			if err != nil || n < 0 {
				return bad("Use the last exported event index.")
			}
			after = n
		}
	} else {
		var in struct{ Checkpoint string }
		if err := decode(w, r, &in); err != nil {
			return err
		}
		prior = in.Checkpoint
	}
	if err := s.audit(ctx, c, event, "", ""); err != nil {
		return err
	}
	result, err := s.Store.VerifyAudit(ctx, after, prior)
	if errors.Is(err, store.ErrAudit) {
		return problem{409, "Audit verification failed. Check the checkpoint and installation. Preserve a backup and notify the deployment owner before resuming exports."}
	}
	if err != nil {
		return err
	}
	if r.Method != "GET" {
		result.Events = nil
		result.More = false
		emit(w, 200, result)
		return nil
	}
	w.Header().Set("Content-Type", "application/x-ndjson")
	w.Header().Set("Content-Disposition", `attachment; filename="healthctl-audit.ndjson"`)
	enc := json.NewEncoder(w)
	for _, v := range result.Events {
		if err = enc.Encode(v); err != nil {
			return err
		}
	}
	result.Events = nil
	return enc.Encode(result)
}
