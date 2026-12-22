package server

import (
	"context"
	"database/sql"
	"net/http"
	"slices"
)

// Only the installation owner has a cross-department administrative view.
// Local staff cannot see directory registrations when SSO is switched off.
func (s *Server) departments(c signedIn) []string {
	if c.Owner != 1 || s.Identity == nil {
		return nil
	}
	if c.Role != roleOwner {
		return []string{c.Department}
	}
	var out []string
	for _, g := range s.Identity.cfg.Groups {
		if (g.Role == roleStaff || g.Role == roleClinician || g.Role == roleVitals) && !slices.Contains(out, g.Department) {
			out = append(out, g.Department)
		}
	}
	slices.Sort(out)
	return out
}

func (s *Server) registrationScope(c signedIn, requested string) (string, error) {
	if c.Owner != 1 || s.Identity == nil {
		if requested != "" {
			return "", errForbidden
		}
		return "", nil
	}
	available := s.departments(c)
	if requested == "" && len(available) == 1 {
		requested = available[0]
	}
	if requested == "" || !slices.Contains(available, requested) {
		return "", bad("Choose an authorized department before registering.")
	}
	return requested, nil
}

func (s *Server) scopeRegistration(w http.ResponseWriter, r *http.Request, owner int) error {
	ctx := r.Context()
	if owner != 1 || callerOf(ctx).Role != roleOwner || s.Identity == nil {
		return errForbidden
	}
	var in struct {
		Department string
		Confirm    bool
	}
	if err := decode(w, r, &in); err != nil {
		return err
	}
	if !in.Confirm || in.Department == "" {
		return bad("Review the registration, affected visits and access changes before assigning a department.")
	}
	department, err := s.registrationScope(callerOf(ctx), in.Department)
	if err != nil {
		return err
	}
	tx, err := s.Store.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	id := r.PathValue("id")
	var original string
	if err = tx.QueryRowContext(ctx, "SELECT department FROM patients WHERE owner_id=$1 AND id=$2 FOR UPDATE", owner, id).Scan(&original); err != nil {
		return err
	}
	if original != "" {
		return problem{409, "This registration already belongs to a department."}
	}
	if _, err = tx.ExecContext(ctx, `UPDATE visits SET clinician_id=NULL,observer_id=NULL,link_digest=NULL,link_expires_at=NULL,link_issuer=NULL
 WHERE owner_id=$1 AND patient_id=$2`, owner, id); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "UPDATE patients SET department=$1 WHERE owner_id=$2 AND id=$3", department, owner, id); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO audit_events(owner_id,actor,event,patient_id) VALUES($1,'owner','department_assigned',$2)", owner, id); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	emit(w, 200, object{"department": department})
	return nil
}

// A scope change also closes outstanding invitations and clears assignments.
// Hold the registration lock from authorization to issuance.
func visitScope(ctx context.Context, tx *sql.Tx, c signedIn, person, visit string) (string, error) {
	var scope string
	err := tx.QueryRowContext(ctx, `SELECT p.department FROM patients p WHERE p.owner_id=$1
 AND (($2<>'' AND p.id=$2) OR ($3<>'' AND EXISTS(SELECT 1 FROM visits v WHERE v.id=$3 AND v.owner_id=p.owner_id AND v.patient_id=p.id)))
 FOR SHARE`, c.Owner, person, visit).Scan(&scope)
	if err != nil {
		return "", err
	}
	if c.Role != roleOwner && scope != c.Department {
		return "", sql.ErrNoRows
	}
	return scope, nil
}

func (s *Server) currentDepartment(c signedIn, scope string) bool {
	if s.Identity == nil || c.Owner != 1 {
		return scope == ""
	}
	return scope != "" && slices.Contains(s.departments(c), scope)
}
