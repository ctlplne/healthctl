package server

import "net/http"

// Use the registered pattern, never an untrusted path or path prefix.
// These routes let only the installation owner compare the deletion log,
// remove stale records, profiles or accounts and confirm the review.
func reviewRoute(pattern string) bool {
	switch pattern {
	case "GET /api/session", "POST /api/setup", "POST /api/login", "POST /api/logout", "POST /api/logout-everywhere", "POST /api/reauth",
		"GET /api/settings", "GET /api/region", "GET /api/encounters", "DELETE /api/encounters/{id}",
		"GET /api/diary", "DELETE /api/diary/{id}", "GET /api/profiles", "DELETE /api/profiles/{id}", "POST /api/profiles/switch",
		"GET /api/installation/safety", "GET /api/installation/operations", "POST /api/installation/reconciled",
		"GET /api/clinic/day", "GET /api/clinic/accounts", "GET /api/clinic/roster", "DELETE /api/clinic/accounts/{id}",
		"GET /api/clinic/audit", "POST /api/clinic/audit/verify", "GET /api/clinic/patients", "DELETE /api/clinic/patients/{id}":
		return true
	}
	return false
}

func (s *Server) reconciled(w http.ResponseWriter, r *http.Request, owner int) error {
	var in struct{ Deletions, Accounts, Retention bool }
	if !s.ReviewPending.Load() || owner != 1 || callerOf(r.Context()).Role != roleOwner {
		return errForbidden
	}
	if err := decode(w, r, &in); err != nil {
		return err
	}
	if !in.Deletions || !in.Accounts || !in.Retention {
		return bad("Review deletion requests, account access and retention before reopening.")
	}
	if err := s.Store.CompleteReview(r.Context()); err != nil {
		return err
	}
	s.ReviewPending.Store(false)
	s.setCookie(w, "", -1)
	emit(w, 200, object{"ok": true})
	return nil
}
