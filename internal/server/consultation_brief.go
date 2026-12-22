package server

import (
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/ctlplne/healthctl/internal/clinical"
	"github.com/ctlplne/healthctl/internal/store"
)

// Both people see the same allowlisted projection. Full encounter values,
// original files, suggestions, record identifiers and credentials never enter it.
const consultationPolicy = "consultation-history/1"

type consultationInput struct {
	Action         string `json:"action"`
	Revision       int    `json:"revision"`
	Reference      string `json:"reference"`
	RegisteredName string `json:"registeredName"`
	Preview        string `json:"preview"`
	Confirm        bool   `json:"confirm"`
	Policy         string `json:"policy"`
}

type consultationLine struct {
	Label  string `json:"label"`
	Text   string `json:"text"`
	Active bool   `json:"active,omitempty"`
}

func briefFields(fields ...string) string {
	parts := make([]string, 0, len(fields))
	for _, field := range fields {
		if field = strings.TrimSpace(field); field != "" {
			parts = append(parts, field)
		}
	}
	return strings.Join(parts, " · ")
}

func consultationSummary(e *clinical.Encounter) []consultationLine {
	var out []consultationLine
	add := func(label, text string) {
		if strings.TrimSpace(text) != "" {
			out = append(out, consultationLine{Label: label, Text: text})
		}
	}
	for _, w := range e.HandoffWarnings() {
		state := "Earlier warning"
		if w.Active {
			state = "Active warning"
		} else if w.FromDiary {
			state = "Earlier diary notice recorded " + w.CreatedAt.UTC().Format(time.RFC3339)
		}
		out = append(out, consultationLine{Label: briefFields(state, w.Level, w.PolicyVersion), Text: strings.TrimSpace(w.Message + " " + w.Quote), Active: w.Active})
	}
	add("Experimental beta", clinical.PreviewNotice())
	add("Model guidance", clinical.ModelGuidance())
	confirmation := fmt.Sprintf("History revision %d confirmed by the user", e.HistoryRevision)
	for _, snapshot := range e.Summaries {
		if snapshot.HistoryRevision == e.ConfirmedRevision && !snapshot.ConfirmedAt.IsZero() {
			confirmation = fmt.Sprintf("History revision %d confirmed by the user on %s UTC", e.HistoryRevision, snapshot.ConfirmedAt.UTC().Format(time.DateOnly))
		}
	}
	add("Confirmation", confirmation)
	add("Intake", fmt.Sprintf("%s UTC · age %d", e.CreatedAt.UTC().Format(time.DateOnly), e.Age))
	add("History only", "Reported information for this consultation. Verify the original sources with the person. This selection excludes unconfirmed findings, earlier revisions, original files and generated topics.")
	add("Review status", strings.ReplaceAll(e.ReviewStatus, "_", " "))
	add("Summary language and current safety policy", "English · "+clinical.PolicyVersion)
	add("Scope", e.ScopeReason)
	add("Interview model", e.Provider.Kind+" · "+e.Provider.Model)
	add("Answered on their behalf by", e.AnsweredBy)
	add("Reason for the visit", e.Concern)
	add("Question", e.Agenda)
	for _, q := range e.RedFlagsDue {
		add("Unanswered safety question", q.Question)
	}
	for _, gap := range e.Gaps {
		add("Missing · "+strings.ReplaceAll(gap.Element, "_", " "), gap.Note)
	}
	for _, f := range e.Facts {
		if !f.Active || !f.Confirmed || f.SourceOutdated {
			continue
		}
		label := briefFields(f.Concept, f.Subject, strings.ReplaceAll(f.Status, "_", " "), strings.ReplaceAll(f.SourceType, "_", " "))
		text := "“" + f.Quote + "”"
		if f.TimeContext != "" {
			text += " · " + f.TimeContext
		}
		if f.Origin != nil {
			earlier := "Earlier history"
			if f.Origin.HistoryRevision > 0 {
				earlier += fmt.Sprintf(" revision %d", f.Origin.HistoryRevision)
			}
			text = briefFields(text, earlier, f.Origin.Date, strings.ReplaceAll(f.Origin.ReconciliationStatus, "_", " "), f.Origin.Note)
		}
		if f.SourceType == "report_entry" {
			for _, rev := range e.ReportReviews {
				if rev.Active && !rev.Withdrawn && rev.FactID == f.ID {
					row := rev.Row
					text = briefFields(text, row.Locator, row.Name, row.Value+" "+row.Units, row.ReferenceRange, row.Flag)
					if row.CollectionDate != "" {
						text += " · Collected " + row.CollectionDate
					}
					if row.IssueDate != "" {
						text += " · Issued " + row.IssueDate
					}
					text = briefFields(text, row.Note)
					if row.Uncertain {
						label += " · uncertain transcription"
					}
				}
			}
		}
		add(label, text)
	}
	for _, gap := range e.Outstanding {
		add("Unresolved", gap)
	}
	for _, conflict := range e.Contradictions {
		add("Conflicting accounts", conflict.Concept)
	}
	return out
}

func (s *Server) consultationBrief(w http.ResponseWriter, r *http.Request, owner int) error {
	ctx, c, id := r.Context(), callerOf(r.Context()), r.PathValue("id")
	if owner != 1 || !s.ClinicMode {
		return errForbidden
	}
	var in consultationInput
	if err := decode(w, r, &in); err != nil {
		return err
	}
	if in.Policy != consultationPolicy || in.Revision < 1 || (in.Action != "preview" && !in.Confirm) {
		return bad("Review the current history and confirm this action.")
	}
	tx, err := s.Store.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	session := sha256.Sum256([]byte(c.raw))
	var actorRef string
	err = tx.QueryRowContext(ctx, `SELECT disclosure_ref::text FROM sessions WHERE digest=$1 AND owner_id=1 AND expires_at>clock_timestamp()
  AND coalesce(account_id,0)=$2 AND coalesce(visit_id,'')=$3
  AND (visit_id IS NOT NULL OR authenticated_at>clock_timestamp()-make_interval(secs=>$4)) FOR SHARE`, session[:], c.Account, c.Visit, recentAuth.Seconds()).Scan(&actorRef)
	if err != nil {
		return err
	}
	deny := func() error {
		tx.Rollback()
		if err := s.audit(ctx, c, "access consultation_history_denied", id, ""); err != nil {
			return err
		}
		return problem{409, "This handoff is unavailable. Check the registration, assignment and confirmed histories. Request a fresh reference if needed."}
	}
	if _, err = tx.ExecContext(ctx, "DELETE FROM consultation_briefs WHERE expires_at<=clock_timestamp()"); err != nil {
		return err
	}
	response := object{"ok": true}
	event := ""
	// A visit user can only issue or revoke a request for their own visit.
	// Personal actions use only the owner's selected, separate history.
	switch in.Action {
	case "withdraw":
		if c.Role == rolePatient {
			_, err = tx.ExecContext(ctx, "DELETE FROM consultation_briefs WHERE target_id=$1 AND visit_id=$2", id, c.Visit)
		} else if c.Role == roleOwner {
			_, err = tx.ExecContext(ctx, "DELETE FROM consultation_briefs WHERE source_id=$1", id)
		} else {
			return errForbidden
		}
		if err != nil {
			return err
		}
		event = "withdrawn"
	case "request", "preview", "approve", "read":
		targetID := id
		var code []byte
		personal := in.Action == "preview" || in.Action == "approve"
		if personal {
			if c.Role != roleOwner {
				return errForbidden
			}
			if len(in.Reference) != 32 || len(in.RegisteredName) > 512 {
				return deny()
			}
			h := sha256.Sum256([]byte(in.Reference))
			code = h[:]
			if err = tx.QueryRowContext(ctx, "SELECT target_id FROM consultation_briefs WHERE code_digest=$1 AND expires_at>clock_timestamp()", code).Scan(&targetID); err != nil {
				if errors.Is(err, sql.ErrNoRows) {
					return deny()
				}
				return err
			}
		} else if in.Action == "request" && c.Role != rolePatient || in.Action == "read" && c.Role != roleClinician {
			return errForbidden
		}
		target, err := s.Store.LockConsultation(ctx, tx, targetID, s.Identity != nil)
		if errors.Is(err, sql.ErrNoRows) || errors.Is(err, store.ErrConflict) {
			return deny()
		}
		if err != nil {
			return err
		}
		if !personal && target.Revision != in.Revision {
			return deny()
		}
		if in.Action == "request" {
			if target.Visit != c.Visit {
				return errForbidden
			}
			reference := token(16)
			h := sha256.Sum256([]byte(reference))
			var until time.Time
			err = tx.QueryRowContext(ctx, `INSERT INTO consultation_briefs(visit_id,target_id,target_revision,recipient,code_digest,visit_ref,expires_at)
    VALUES($1,$2,$3,$4,$5,$7,least($6::timestamptz,clock_timestamp()+interval '10 minutes'))
    ON CONFLICT(visit_id) DO UPDATE SET target_id=excluded.target_id,target_revision=excluded.target_revision,
    recipient=excluded.recipient,code_digest=excluded.code_digest,expires_at=excluded.expires_at,
    visit_ref=excluded.visit_ref,source_id=NULL,source_revision=NULL,owner_ref=NULL,approved_at=NULL,projection_digest=NULL RETURNING expires_at`, target.Visit, id, target.Revision, target.Recipient, h[:], target.Expires, actorRef).Scan(&until)
			if err != nil {
				return err
			}
			response["reference"], response["expiresAt"], response["clinician"] = reference, until, target.Clinician
			event = "requested"
			break
		}
		var sourceID string
		var revision int
		var until time.Time
		var approved []byte
		if personal {
			if strings.TrimSpace(in.RegisteredName) == "" || strings.TrimSpace(in.RegisteredName) != target.RegisteredName {
				return deny()
			}
			sourceID, revision = id, in.Revision
			err = tx.QueryRowContext(ctx, `SELECT b.expires_at FROM consultation_briefs b
    JOIN sessions v ON v.disclosure_ref=b.visit_ref AND v.visit_id=b.visit_id AND v.owner_id=1
    WHERE b.visit_id=$1 AND b.code_digest=$2 AND b.target_revision=$3 AND b.recipient=$4 AND b.expires_at>clock_timestamp()
    AND v.expires_at>clock_timestamp() AND v.last_seen>clock_timestamp()-make_interval(secs=>$5) FOR SHARE OF v`, target.Visit, code, target.Revision, target.Recipient, idleLimit().Seconds()).Scan(&until)
		} else {
			if c.Account != target.Recipient {
				return errForbidden
			}
			err = tx.QueryRowContext(ctx, `SELECT b.source_id,b.source_revision,b.expires_at,b.projection_digest FROM consultation_briefs b
    JOIN sessions s ON s.disclosure_ref=b.owner_ref AND s.owner_id=1 AND s.account_id IS NULL AND s.visit_id IS NULL AND s.expires_at>clock_timestamp()
    JOIN sessions v ON v.disclosure_ref=b.visit_ref AND v.visit_id=b.visit_id AND v.owner_id=1
    WHERE b.visit_id=$1 AND b.target_revision=$2 AND b.recipient=$3 AND b.approved_at IS NOT NULL AND b.expires_at>clock_timestamp()
    AND v.expires_at>clock_timestamp() AND least(s.last_seen,v.last_seen)>clock_timestamp()-make_interval(secs=>$4) FOR SHARE OF s,v`, target.Visit, target.Revision, c.Account, idleLimit().Seconds()).Scan(&sourceID, &revision, &until, &approved)
		}
		if errors.Is(err, sql.ErrNoRows) {
			return deny()
		}
		if err != nil {
			return err
		}
		source, err := s.Store.LockPersonalHistory(ctx, tx, sourceID, revision)
		if errors.Is(err, sql.ErrNoRows) || errors.Is(err, store.ErrConflict) {
			return deny()
		}
		if err != nil {
			return err
		}
		rows := consultationSummary(source)
		view, err := s.Store.Digest([]any{consultationPolicy, target, sourceID, revision, rows, until})
		if err != nil {
			return err
		}
		if personal {
			proof, err := s.Store.Digest([]any{consultationPolicy, actorRef, code, view})
			if err != nil {
				return err
			}
			if in.Action == "preview" {
				response["preview"], response["lines"], response["expiresAt"], response["clinician"] = hex.EncodeToString(proof), rows, until, target.Clinician
				event = "previewed"
				break
			}
			got, err := hex.DecodeString(in.Preview)
			if err != nil || !hmac.Equal(got, proof) {
				return deny()
			}
			// Never replace an earlier authorization through a second pairing.
			var grant string
			err = tx.QueryRowContext(ctx, `UPDATE consultation_briefs SET approved_at=clock_timestamp(),owner_ref=$1,source_id=$2,
    source_revision=$3,projection_digest=$4,code_digest=NULL WHERE visit_id=$5 AND code_digest=$6 AND expires_at>clock_timestamp()
    AND NOT EXISTS(SELECT 1 FROM consultation_briefs WHERE source_id=$2) RETURNING visit_id`, actorRef, sourceID, revision, view, target.Visit, code).Scan(&grant)
			if errors.Is(err, sql.ErrNoRows) {
				return deny()
			}
			if err != nil {
				return err
			}
			response["expiresAt"] = until
			event = "approved"
		} else {
			if !hmac.Equal(approved, view) {
				return deny()
			}
			var consumed string
			err = tx.QueryRowContext(ctx, `DELETE FROM consultation_briefs WHERE visit_id=$1 AND source_id=$2 AND projection_digest=$3 AND expires_at>clock_timestamp() RETURNING visit_id`, target.Visit, sourceID, view).Scan(&consumed)
			if errors.Is(err, sql.ErrNoRows) {
				return deny()
			}
			if err != nil {
				return err
			}
			response["lines"] = rows
			event = "read"
		}
	default:
		return errForbidden
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO audit_events(owner_id,actor,event,encounter_id) VALUES(1,$1,$2,$3)", c.actor(), "access consultation_history "+consultationPolicy+" "+event, id); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	emit(w, 200, response)
	return nil
}
