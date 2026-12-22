package server

import (
	"crypto/sha256"
	"database/sql"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/ctlplne/healthctl/internal/interchange"
)

func (s *Server) emergency(w http.ResponseWriter, r *http.Request, owner int) error {
	ctx := r.Context()
	c := callerOf(ctx)
	if owner != 1 || !s.ClinicMode {
		return errForbidden
	}
	if r.Method == "GET" {
		if c.Role != roleClinician && c.Role != roleOwner && c.Role != roleAuditor {
			return errForbidden
		}
		recipient := 0
		if c.Role == roleClinician {
			if c.Account <= 0 {
				return errForbidden
			}
			recipient = c.Account
		}
		rows, err := s.Store.DB.QueryContext(ctx, `SELECT g.id,g.reason,coalesce(a.display_name,'Removed account'),g.created_at,g.expires_at,g.state,g.visit_id
   FROM emergency_status g LEFT JOIN clinic_accounts a ON a.id=g.recipient
   WHERE g.reviewed_at IS NULL AND ($1=0 OR (g.recipient=$1 AND g.state='available'))
   ORDER BY g.created_at`, recipient)
		if err != nil {
			return err
		}
		defer rows.Close()
		out := []object{}
		for rows.Next() {
			var id, reason, recipient, status, visit string
			var created, expires time.Time
			if err = rows.Scan(&id, &reason, &recipient, &created, &expires, &status, &visit); err != nil {
				return err
			}
			out = append(out, object{"id": id, "reason": reason, "recipient": recipient, "created": created, "expires": expires, "status": status, "visit": visit})
		}
		if err = rows.Err(); err != nil {
			return err
		}
		emit(w, 200, object{"grants": out})
		return nil
	}
	var in struct {
		Action, Visit, Reason, ID, Decision string
		Recipient                           int
		Confirm                             bool
	}
	if err := decode(w, r, &in); err != nil {
		return err
	}
	if !in.Confirm {
		return bad("Review the request and confirm this emergency access action.")
	}
	tx, err := s.Store.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	session := sha256.Sum256([]byte(c.raw))
	var disclosure string
	if err = tx.QueryRowContext(ctx, `SELECT disclosure_ref::text FROM sessions WHERE digest=$1 AND owner_id=1 AND expires_at>now()
 AND coalesce(account_id,0)=$2 AND visit_id IS NULL AND authenticated_at>now()-make_interval(secs=>$3) FOR SHARE`, session[:], c.Account, recentAuth.Seconds()).Scan(&disclosure); err != nil {
		return err
	}
	var event, encounter string
	response := object{"ok": true}
	deny := func() error {
		tx.Rollback()
		if err := s.audit(ctx, c, "emergency_denied", "", ""); err != nil {
			return err
		}
		return sql.ErrNoRows
	}
	switch in.Action {
	case "grant":
		if c.Role != roleOwner {
			return errForbidden
		}
		if in.Reason != "urgent_cover" && in.Reason != "unavailable_clinician" {
			return bad("Choose why emergency access is needed.")
		}
		e, _, err := s.Store.EmergencySnapshot(ctx, tx, in.Visit, in.Recipient, s.Identity != nil)
		if err != nil {
			return err
		}
		encounter = e.ID
		id := token(16)
		var expires time.Time
		if err = tx.QueryRowContext(ctx, `INSERT INTO emergency_access(id,visit_id,encounter_id,revision,recipient,issuer_ref,reason)
  SELECT $1,$2,$3,$4,$5,$6,$7 WHERE NOT EXISTS
   (SELECT 1 FROM emergency_status WHERE visit_id=$2 AND recipient=$5 AND state='available') RETURNING expires_at`, id, in.Visit, e.ID, e.Revision, in.Recipient, disclosure, in.Reason).Scan(&expires); errors.Is(err, sql.ErrNoRows) {
			return problem{409, "An active emergency read already exists for this person and visit."}
		} else if err != nil {
			return err
		}
		response = object{"id": id, "expires": expires}
		event = "emergency_granted " + id + " " + strconv.Itoa(in.Recipient) + " " + in.Reason
	case "read":
		if c.Role != roleClinician || c.Account < 1 {
			return errForbidden
		}
		var visit string
		if err = tx.QueryRowContext(ctx, "SELECT visit_id FROM emergency_status WHERE id=$1 AND recipient=$2 AND state='available'", in.ID, c.Account).Scan(&visit); errors.Is(err, sql.ErrNoRows) {
			return deny()
		} else if err != nil {
			return err
		}
		e, p, err := s.Store.EmergencySnapshot(ctx, tx, visit, c.Account, s.Identity != nil)
		if err != nil {
			return err
		}
		if err = tx.QueryRowContext(ctx, `UPDATE emergency_access g SET read_at=clock_timestamp()
   WHERE id=$1 AND recipient=$2 AND encounter_id=$3 AND revision=$4 AND expires_at>clock_timestamp()
   AND revoked_at IS NULL AND issuer_ref IS NOT NULL AND read_at IS NULL AND reviewed_at IS NULL
   AND EXISTS(SELECT 1 FROM sessions i WHERE i.disclosure_ref=g.issuer_ref AND i.expires_at>clock_timestamp() AND i.last_seen>clock_timestamp()-make_interval(secs=>$5))
   RETURNING encounter_id`, in.ID, c.Account, e.ID, e.Revision, idleLimit().Seconds()).Scan(&encounter); errors.Is(err, sql.ErrNoRows) {
			return deny()
		} else if err != nil {
			return err
		}
		b := interchange.FromEncounter(e)
		facts := []object{}
		for _, f := range b.Facts {
			if f.Active && f.Confirmed && !f.SourceOutdated {
				facts = append(facts, object{"quote": f.Quote, "subject": f.Subject, "status": f.Status, "source": f.SourceType})
			}
		}
		response = object{"name": p.Name, "recordNumber": p.RecordNumber, "demo": b.Demo, "revision": b.HistoryRevision, "updated": b.UpdatedAt, "concern": b.Concern, "scope": b.ScopeReason, "warnings": b.Warnings, "facts": facts, "gaps": b.Outstanding, "notice": b.Notice}
		event = "emergency_read " + in.ID
	case "revoke":
		if c.Role != roleOwner {
			return errForbidden
		}
		if err = tx.QueryRowContext(ctx, "UPDATE emergency_access SET revoked_at=now() WHERE id=$1 AND read_at IS NULL AND revoked_at IS NULL AND reviewed_at IS NULL RETURNING encounter_id", in.ID).Scan(&encounter); err != nil {
			return err
		}
		event = "emergency_revoked " + in.ID
	case "review":
		if c.Role != roleAuditor {
			return errForbidden
		}
		if in.Decision != "accepted" && in.Decision != "escalated" {
			return bad("Choose a review outcome.")
		}
		if err = tx.QueryRowContext(ctx, `UPDATE emergency_access SET reviewed_at=now(),decision=$2 WHERE id=$1 AND reviewed_at IS NULL
   AND EXISTS(SELECT 1 FROM emergency_status WHERE id=$1 AND state<>'available') RETURNING encounter_id`, in.ID, in.Decision).Scan(&encounter); err != nil {
			return err
		}
		event = "emergency_reviewed " + in.ID + " " + in.Decision
	default:
		return bad("Unknown emergency access action.")
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO audit_events(owner_id,actor,event,encounter_id) VALUES(1,$1,$2,$3)", c.actor(), event, encounter); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	emit(w, 200, response)
	return nil
}
