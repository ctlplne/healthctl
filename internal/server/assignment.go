package server

import (
	"net/http"
	"strconv"
)

// The owner reviews both roles from one day-list snapshot. A change to
// either assignment invalidates both controls, including across replicas.
func (s *Server) assignVisit(w http.ResponseWriter, r *http.Request, owner int) error {
	var in struct {
		ClinicianID       *int
		AssignmentVersion string
	}
	if err := decode(w, r, &in); err != nil {
		return err
	}
	return s.changeAssignment(w, r, owner, roleClinician, in.ClinicianID, in.AssignmentVersion)
}

func (s *Server) assignObserver(w http.ResponseWriter, r *http.Request, owner int) error {
	var in struct {
		ObserverID        *int
		AssignmentVersion string
	}
	if err := decode(w, r, &in); err != nil {
		return err
	}
	return s.changeAssignment(w, r, owner, roleVitals, in.ObserverID, in.AssignmentVersion)
}

func (s *Server) changeAssignment(w http.ResponseWriter, r *http.Request, owner int, role string, target *int, expected string) error {
	ctx := r.Context()
	actor := callerOf(ctx)
	if (role != roleClinician && role != roleVitals) || actor.Role != roleOwner || actor.Owner != owner || (owner != 1 && owner != evaluationID) {
		return errForbidden
	}
	if target == nil || *target < 0 {
		return bad("Select an account or explicitly choose Unassigned.")
	}
	if expected == "" {
		return assignmentChanged()
	}
	id := r.PathValue("id")
	tx, err := s.Store.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// Lock the account before the visit, as for rechecks. Prevent a
	// simultaneous directory suspension from leaving a new assignment.
	if *target != 0 {
		var ok bool
		if err = tx.QueryRowContext(ctx, "SELECT true FROM clinic_accounts WHERE owner_id=$1 AND id=$2 AND role=$3 FOR SHARE", owner, *target, role).Scan(&ok); err != nil {
			return err
		}
		if s.Identity != nil && owner != evaluationID {
			if err = tx.QueryRowContext(ctx, "SELECT true FROM org_identities WHERE account=$1 AND active FOR SHARE", *target).Scan(&ok); err != nil {
				return err
			}
		}
	}
	var person, current string
	var clinician, observer int
	if err = tx.QueryRowContext(ctx, `SELECT v.patient_id,v.assignment_version::text,coalesce(v.clinician_id,0),coalesce(v.observer_id,0)
       FROM visits v JOIN patients p ON p.owner_id=v.owner_id AND p.id=v.patient_id
       WHERE v.owner_id=$1 AND v.id=$2 AND ($3=0 OR (assignable_account($3,$4) AND account_department($3)=p.department))
       FOR UPDATE OF v FOR SHARE OF p`, owner, id, *target, s.Identity != nil).Scan(&person, &current, &clinician, &observer); err != nil {
		return err
	}
	if expected != current {
		return assignmentChanged()
	}
	query, field, event, previous := "UPDATE visits SET clinician_id=NULLIF($1,0) WHERE owner_id=$2 AND id=$3 RETURNING assignment_version::text", "clinicianId", "assignment_changed", clinician
	if role == roleVitals {
		query, field, event, previous = "UPDATE visits SET observer_id=NULLIF($1,0) WHERE owner_id=$2 AND id=$3 RETURNING assignment_version::text", "observerId", "observer_assigned", observer
	}
	if *target != previous {
		if err = tx.QueryRowContext(ctx, query, *target, owner, id).Scan(&current); err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, "INSERT INTO audit_events(owner_id,actor,event,patient_id) VALUES($1,$2,$3,$4)", owner, actor.actor(), event+" "+id+" "+strconv.Itoa(*target)+" from "+strconv.Itoa(previous), person); err != nil {
			return err
		}
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	emit(w, 200, object{field: *target, "assignmentVersion": current})
	return nil
}

func assignmentChanged() error {
	return problem{409, "The assignment needs a fresh review. Reload the day list and check both roles before trying again."}
}
