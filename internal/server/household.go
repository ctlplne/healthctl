package server

import (
	"crypto/sha256"
	"fmt"
	"math"
	"net/http"
	"strconv"
	"strings"
	"unicode"

	"github.com/ctlplne/healthctl/internal/store"
)

func (s *Server) profileRoutes(m *http.ServeMux) {
	s.route(m, "GET /api/profiles", true, s.profiles)
	s.route(m, "POST /api/profiles", true, s.sensitive(s.profiles))
	s.route(m, "POST /api/profiles/switch", true, s.sensitive(s.switchProfile))
	s.route(m, "DELETE /api/profiles/{id}", true, s.sensitive(s.deleteProfile))
}
func (s *Server) profiles(w http.ResponseWriter, r *http.Request, owner int) error {
	if r.Method == "GET" {
		id := owner
		if owner == 1 {
			id = 0
		}
		profiles, err := s.Store.Households(r.Context(), id)
		if err != nil {
			return err
		}
		emit(w, 200, object{"profiles": profiles})
		return nil
	}
	if owner != 1 {
		return errForbidden
	}
	var in struct {
		Label, Carer, Relationship string
		Authorized                 bool
	}
	if err := decode(w, r, &in); err != nil {
		return err
	}
	p := store.Household{Label: strings.TrimSpace(in.Label), Carer: strings.TrimSpace(in.Carer), Relationship: strings.TrimSpace(in.Relationship)}
	if !in.Authorized {
		return bad("Confirm your authority to manage this person's history.")
	}
	for _, v := range []string{p.Label, p.Carer, p.Relationship} {
		if v == "" || len(v) > 80 || strings.IndexFunc(v, unicode.IsControl) >= 0 {
			return bad("Provide a short profile name, carer and relationship.")
		}
	}
	if len(p.Reporter()) > 80 {
		return bad("Shorten the carer and relationship to 77 bytes in total.")
	}
	id, err := s.Store.CreateHousehold(r.Context(), p)
	if err != nil {
		return err
	}
	emit(w, 200, object{"id": id})
	return nil
}
func (s *Server) switchProfile(w http.ResponseWriter, r *http.Request, owner int) error {
	var in struct{ ID int }
	if err := decode(w, r, &in); err != nil {
		return err
	}
	if owner == 2 || in.ID < 1 || in.ID == 2 || in.ID > math.MaxInt16 || (owner > 2 && in.ID != 1) {
		return errForbidden
	}
	ctx := r.Context()
	tx, err := s.Store.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var id int
	if err = tx.QueryRowContext(ctx, "SELECT id FROM owners WHERE id=$1 FOR SHARE", in.ID).Scan(&id); err != nil {
		return err
	}
	old := sha256.Sum256([]byte(callerOf(ctx).raw))
	raw := token(32)
	next := sha256.Sum256([]byte(raw))
	// Rotate the cookie without extending the initial password window.
	result, err := tx.ExecContext(ctx, `UPDATE sessions SET digest=$1,owner_id=$2 WHERE digest=$3 AND owner_id=$4 AND account_id IS NULL AND visit_id IS NULL AND expires_at>now()`, next[:], id, old[:], owner)
	if err != nil {
		return err
	}
	if n, _ := result.RowsAffected(); n != 1 {
		return errForbidden
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO audit_events(owner_id,event) VALUES(1,$1)", fmt.Sprintf("profile_switch %d %d", owner, id)); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	s.setCookie(w, raw, int(SessionLife.Seconds()))
	s.emitSession(w, false, id, raw)
	return nil
}
func (s *Server) deleteProfile(w http.ResponseWriter, r *http.Request, owner int) error {
	if owner != 1 {
		return errForbidden
	}
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id < 3 || id > math.MaxInt16 {
		return errForbidden
	}
	var in struct{ Confirm string }
	if err = decode(w, r, &in); err != nil {
		return err
	}
	if in.Confirm != "DELETE" {
		return bad("Type DELETE to erase this profile.")
	}
	ctx := r.Context()
	tx, err := s.Store.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = tx.QueryRowContext(ctx, "SELECT id FROM owners WHERE id=$1 AND profile_payload IS NOT NULL FOR UPDATE", id).Scan(&id); err != nil {
		return err
	}
	rows, err := tx.QueryContext(ctx, "DELETE FROM encounters WHERE owner_id=$1 RETURNING id", id)
	if err != nil {
		return err
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var v string
		if err = rows.Scan(&v); err != nil {
			return err
		}
		ids = append(ids, v)
	}
	if err = rows.Err(); err != nil {
		return err
	}
	for _, q := range []string{"DELETE FROM audit_events WHERE owner_id=$1", "DELETE FROM owners WHERE id=$1"} {
		if _, err = tx.ExecContext(ctx, q, id); err != nil {
			return err
		}
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO audit_events(owner_id,event) VALUES(1,$1)", fmt.Sprintf("profile_deleted %d", id)); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	for _, v := range ids {
		s.supersede(ctx, v, math.MaxInt32)
	}
	emit(w, 200, object{"deleted": true})
	return nil
}

// The person switching profiles keeps their own account. No plan grant
// gets copied into a profile and its default provider starts empty.
func planOwner(owner int) int {
	if owner >= 3 {
		return 1
	}
	return owner
}
