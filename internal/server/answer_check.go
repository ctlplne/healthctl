package server

import (
	"bytes"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"net/http"
	"time"

	"github.com/ctlplne/healthctl/internal/clinical"
	"github.com/ctlplne/healthctl/internal/store"
)

type checkChange struct {
	ID, Version, Action, AnswerID string
	Approved                      bool
	Revision                      int
}

type checkState struct {
	Status    string     `json:"status"`
	Revision  int        `json:"revision,omitempty"`
	Version   string     `json:"version,omitempty"`
	AnswerID  string     `json:"answerId,omitempty"`
	UpdatedAt *time.Time `json:"updatedAt,omitempty"`
}

func (in checkChange) validate(role string) error {
	if !in.Approved || !requestID.MatchString(in.ID) || in.AnswerID == "" || len(in.AnswerID) > 128 || len(in.Version) != 64 || in.Revision < 1 {
		return bad("Check the selected answer and approve this change.")
	}
	switch in.Action {
	case "request", "withdrawn":
		if role != roleClinician {
			return errForbidden
		}
	case "unchanged", "discuss":
		if role != rolePatient {
			return errForbidden
		}
	default:
		return bad("Choose an available review action.")
	}
	return nil
}

func checkable(a clinical.Answer) bool {
	return a.Active && !a.SourceOutdated && (a.Kind == "concern" || a.Kind == "reply" || a.Kind == "background")
}

// Resolve the keyed reference only against visible, active answers from the
// locked history. Neither the source text nor the response is duplicated.
func (s *Server) readCheck(t store.AnswerReview, session string, value, receipt []byte, updated *time.Time) (checkState, error) {
	st := checkState{Status: "none", Revision: t.History.Revision, UpdatedAt: updated}
	version, err := s.Store.Digest([]any{"review-version", t.Binding, session, value, receipt})
	if err != nil {
		return st, err
	}
	st.Version = hex.EncodeToString(version)
	if len(value) == 0 {
		return st, nil
	}
	for _, a := range t.History.Answers {
		if !checkable(a) {
			continue
		}
		for _, status := range []string{"requested", "withdrawn", "unchanged", "discuss"} {
			hash, err := s.Store.Digest([]any{"review-value", t.Binding, a.ID, status, receipt})
			if err != nil {
				return st, err
			}
			if bytes.Equal(hash, value) {
				st.AnswerID, st.Status = a.ID, status
				return st, nil
			}
		}
	}
	return st, store.ErrConflict
}

func (in checkChange) transition(e *clinical.Encounter, st checkState) (string, string, error) {
	if in.Version != st.Version || in.Revision != st.Revision {
		return "", "", store.ErrConflict
	}
	if in.Action == "request" {
		if st.Status != "requested" {
			for _, a := range e.Answers {
				if checkable(a) && a.ID == in.AnswerID {
					return "requested", "answer_check_requested", nil
				}
			}
		}
	} else if st.Status == "requested" && st.AnswerID == in.AnswerID {
		if in.Action == "withdrawn" {
			return in.Action, "answer_check_withdrawn", nil
		}
		return in.Action, "answer_check_replied", nil
	}
	return "", "", store.ErrConflict
}

func (s *Server) answerCheck(w http.ResponseWriter, r *http.Request, owner int) error {
	ctx := r.Context()
	actor := callerOf(ctx)
	if actor.Role != rolePatient && actor.Role != roleClinician {
		return errForbidden
	}
	write := r.Method == http.MethodPost
	var in checkChange
	if write {
		if err := decode(w, r, &in); err != nil {
			return err
		}
		if err := in.validate(actor.Role); err != nil {
			return err
		}
	}
	tx, err := s.Store.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	id := r.PathValue("id")
	t, err := s.Store.LockAnswerReview(ctx, tx, owner, id, s.Identity != nil)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	e := t.History
	if e == nil || e.ScopeReason != "" || e.PendingTask() != "" || e.ConfirmedRevision == 0 || e.ConfirmedRevision != e.HistoryRevision {
		if write {
			return store.ErrConflict
		}
		emit(w, 200, checkState{Status: "unavailable"})
		return nil
	}
	if actor.Role == roleClinician && actor.Account != t.Clinician || actor.Role == rolePatient && actor.Visit != t.Visit {
		return sql.ErrNoRows
	}
	session := sha256.Sum256([]byte(actor.raw))
	var ref string
	err = tx.QueryRowContext(ctx, `SELECT disclosure_ref::text FROM sessions WHERE owner_id=$1 AND digest=$2
 AND COALESCE(account_id,0)=$3 AND COALESCE(visit_id,'')=$4 AND expires_at>clock_timestamp()
 AND last_seen>clock_timestamp()-make_interval(secs=>$5)
 AND (NOT $6 OR authenticated_at>clock_timestamp()-make_interval(secs=>$7)) FOR SHARE`,
		owner, session[:], actor.Account, actor.Visit, idleLimit().Seconds(), write && actor.Role == roleClinician, recentAuth.Seconds()).Scan(&ref)
	if err != nil {
		return err
	}
	var value, receipt []byte
	var updated *time.Time
	err = tx.QueryRowContext(ctx, `SELECT value_hash,receipt_hash,updated_at FROM visit_answer_checks
 WHERE visit_id=$1 AND encounter_id=$2 AND clinician_id=$3 AND revision=$4 FOR UPDATE`, t.Visit, id, t.Clinician, e.Revision).Scan(&value, &receipt, &updated)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	st, err := s.readCheck(t, ref, value, receipt, updated)
	if err != nil {
		return err
	}
	if write {
		next, err := s.Store.Digest([]any{"review-command", t.Binding, ref, actor.actor(), in})
		if err != nil {
			return err
		}
		if !bytes.Equal(next, receipt) {
			status, event, err := in.transition(e, st)
			if err != nil {
				return err
			}
			hash, err := s.Store.Digest([]any{"review-value", t.Binding, in.AnswerID, status, next})
			if err != nil {
				return err
			}
			err = tx.QueryRowContext(ctx, `INSERT INTO visit_answer_checks(visit_id,encounter_id,clinician_id,revision,value_hash,receipt_hash)
 VALUES($1,$2,$3,$4,$5,$6) ON CONFLICT(visit_id) DO UPDATE SET value_hash=$5,receipt_hash=$6,updated_at=clock_timestamp()
 WHERE visit_answer_checks.encounter_id=$2 AND visit_answer_checks.clinician_id=$3 AND visit_answer_checks.revision=$4 RETURNING updated_at`,
				t.Visit, id, t.Clinician, e.Revision, hash, next).Scan(&updated)
			if err != nil {
				return err
			}
			if _, err = tx.ExecContext(ctx, `INSERT INTO audit_events(owner_id,actor,event,encounter_id,patient_id) VALUES($1,$2,$3,$4,$5)`, owner, actor.actor(), event, id, t.Patient); err != nil {
				return err
			}
			st, err = s.readCheck(t, ref, hash, next, updated)
			if err != nil {
				return err
			}
		}
	}
	// The invitation could have expired while waiting for a lock or an audit write.
	var live bool
	if err = tx.QueryRowContext(ctx, `SELECT link_expires_at>clock_timestamp() AND EXISTS
 (SELECT 1 FROM sessions WHERE digest=$2 AND expires_at>clock_timestamp() AND last_seen>clock_timestamp()-make_interval(secs=>$3))
 FROM visits WHERE id=$1`, t.Visit, session[:], idleLimit().Seconds()).Scan(&live); err != nil {
		return err
	}
	if !live {
		return store.ErrConflict
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	emit(w, 200, st)
	return nil
}
