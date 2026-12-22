package server

import (
	"database/sql"
	"net/http"
	"strings"
	"time"
	"unicode"

	"github.com/ctlplne/healthctl/internal/store"
)

func (s *Server) rechecks(w http.ResponseWriter, r *http.Request, owner int) error {
	ctx := r.Context()
	c := callerOf(ctx)
	if c.Role != roleClinician || c.Account < 1 {
		return errForbidden
	}
	encounter := r.PathValue("id")
	now := time.Now().UTC()
	if r.Method == "POST" {
		var in struct {
			RequestID, Previous, Task, Due, Status, On string
			Revision, Measurements, Labs               int
			Approve, Share, AcceptHandoff              bool
			Recipient                                  int
			ExpectedRecipient                          *int
		}
		if err := decode(w, r, &in); err != nil {
			return err
		}
		if !in.Approve || !requestID.MatchString(in.RequestID) || encounter == "" {
			return bad("Review the selected visit and explicitly approve this local task change.")
		}
		offer := in.Status == "scheduled" || in.Status == "replace"
		if in.Share != (in.Recipient > 0) || in.Recipient < 0 || in.Recipient == c.Account || (!offer && in.Share) || (offer && in.AcceptHandoff) || (in.ExpectedRecipient != nil && in.Status != "replace") {
			return bad("Choose a different eligible clinician and explicitly authorize sharing this task after reassignment.")
		}
		in.Task = strings.Join(strings.Fields(in.Task), " ")
		switch in.Status {
		case "scheduled":
			due, err := time.Parse(time.DateOnly, in.Due)
			if err != nil || due.Year() < 1 || in.Task == "" || len(in.Task) > 300 || strings.IndexFunc(in.Task, unicode.IsControl) >= 0 || in.Previous != "" || in.On != "" {
				return bad("Enter a short task and a calendar date chosen by the clinician.")
			}
		case "replace":
			if in.ExpectedRecipient == nil || *in.ExpectedRecipient < 0 || *in.ExpectedRecipient == in.Recipient || !requestID.MatchString(in.Previous) || in.Task != "" || in.Due != "" || in.On != "" {
				return bad("Review the saved task and choose a different handoff or return it to private.")
			}
		case "completed", "cancelled":
			on, err := time.Parse(time.DateOnly, in.On)
			if err != nil || on.Year() < 1 || on.After(now) || !requestID.MatchString(in.Previous) || in.Task != "" || in.Due != "" {
				return bad("Select the saved task and a valid outcome date through today in UTC.")
			}
		default:
			return bad("Choose schedule, change handoff, complete or cancel.")
		}
		err := s.Store.SaveRecheck(ctx, owner, c.Account, store.Recheck{ID: in.RequestID, Encounter: encounter, Previous: in.Previous, Revision: in.Revision, Measurements: in.Measurements, Labs: in.Labs, Actor: c.actor(), Task: in.Task, Due: in.Due, Status: in.Status, On: in.On, Recipient: in.Recipient}, s.Identity != nil, in.AcceptHandoff, in.ExpectedRecipient)
		if err != nil {
			return err
		}
	}
	return s.recheckSnapshot(w, r, owner, "")
}

// Recovery is read only. Keep the request identifier out of the URL and
// never resend a signed task change to find out whether it was committed.
func (s *Server) recheckReceipt(w http.ResponseWriter, r *http.Request, owner int) error {
	c := callerOf(r.Context())
	if c.Role != roleClinician || c.Account < 1 || r.PathValue("id") == "" {
		return errForbidden
	}
	var in struct{ RequestID string }
	if err := decode(w, r, &in); err != nil {
		return err
	}
	if !requestID.MatchString(in.RequestID) {
		return bad("Choose the interrupted recheck change.")
	}
	return s.recheckSnapshot(w, r, owner, in.RequestID)
}

func (s *Server) recheckSnapshot(w http.ResponseWriter, r *http.Request, owner int, receipt string) error {
	ctx := r.Context()
	c := callerOf(ctx)
	encounter := r.PathValue("id")
	// Do not combine a previously assigned visit or recipient list with tasks
	// from a later revision. This also avoids holding a second DB connection.
	tx, err := s.Store.DB.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var active bool
	if err := tx.QueryRowContext(ctx, `SELECT true FROM clinic_accounts
	 WHERE id=$1 AND owner_id=$2 AND role='clinician' AND assignable_account(id,$3)
	 AND account_department(id)=$4`, c.Account, owner, s.Identity != nil, c.Department).Scan(&active); err != nil {
		return err
	}
	response := object{"today": time.Now().UTC().Format(time.DateOnly)}
	if encounter != "" {
		var revision, measurements, labs int
		err := tx.QueryRowContext(ctx, `SELECT e.revision,v.observation_revision,v.lab_revision FROM visits v JOIN encounters e ON e.id=v.encounter_id JOIN patients p ON p.id=v.patient_id AND p.owner_id=v.owner_id AND p.department=account_department($2)
 WHERE v.owner_id=$1 AND e.owner_id=$1 AND v.clinician_id=$2 AND e.id=$3`, owner, c.Account, encounter).Scan(&revision, &measurements, &labs)
		if err != nil {
			return err
		}
		response["revision"] = revision
		response["measurements"] = measurements
		response["labs"] = labs
		// Reveal names of eligible recipients only inside a visit this
		// clinician is already assigned. No emails or login identifiers.
		targets, err := tx.QueryContext(ctx, `SELECT a.id,a.display_name FROM clinic_accounts a
          JOIN visits v ON v.owner_id=a.owner_id AND v.clinician_id=$2 AND v.encounter_id=$3
          JOIN patients p ON p.id=v.patient_id AND p.owner_id=v.owner_id
          WHERE a.owner_id=$1 AND a.role='clinician' AND a.id<>$2 AND assignable_account(a.id,$4)
          AND account_department(a.id)=p.department AND account_department($2)=p.department ORDER BY a.display_name,a.id`, owner, c.Account, encounter, s.Identity != nil)
		if err != nil {
			return err
		}
		defer targets.Close()
		options := []object{}
		for targets.Next() {
			var id int
			var name string
			if err := targets.Scan(&id, &name); err != nil {
				return err
			}
			options = append(options, object{"id": id, "name": name})
		}
		if err := targets.Err(); err != nil {
			return err
		}
		response["recipients"] = options
		if receipt != "" {
			saved, err := s.Store.RecheckSaved(ctx, tx, c.Account, encounter, receipt)
			if err != nil {
				return err
			}
			response["saved"] = saved
		}
	}
	rows, err := s.Store.Rechecks(ctx, tx, owner, c.Account, encounter)
	if err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	response["tasks"] = rows
	emit(w, 200, response)
	return nil
}
