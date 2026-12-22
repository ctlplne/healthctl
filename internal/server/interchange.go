package server

import (
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/ctlplne/healthctl/internal/interchange"
	"github.com/ctlplne/healthctl/internal/store"
)

func (s *Server) interchangeRoutes(m *http.ServeMux) {
	s.route(m, "GET /api/encounters/{id}/brief", true, s.brief)
	s.route(m, "GET /api/encounters/{id}/fhir", true, s.sensitive(s.fhir))
	s.route(m, "GET /api/encounters/{id}/abdm", true, s.sensitive(s.abdm))
	s.route(m, "GET /api/encounters/{id}/abdm-health", true, s.sensitive(s.abdm))
	s.route(m, "GET /api/encounters/{id}/access", true, s.access)
	s.route(m, "POST /api/encounters/{id}/access", true, s.sensitive(s.access))
	s.route(m, "DELETE /api/encounters/{id}/access", true, s.access)
	s.route(m, "GET /api/integration/brief", false, s.sharedBrief)
}

// Legacy API consumers may omit the revision. The browser supplies the
// exact displayed revision, including after a password confirmation.
func checkReviewedRevision(r *http.Request, revision int) error {
	if values, supplied := r.URL.Query()["revision"]; supplied && (len(values) != 1 || values[0] != strconv.Itoa(revision)) {
		return problem{409, "The record changed. Reopen the report to review it before downloading."}
	}
	return nil
}

func (s *Server) brief(w http.ResponseWriter, r *http.Request, owner int) error {
	e, err := s.Store.Get(r.Context(), owner, r.PathValue("id"))
	if err != nil {
		return err
	}
	if err := checkReviewedRevision(r, e.Revision); err != nil {
		return err
	}
	s.refreshEvidence(r.Context(), owner, e)
	b := interchange.FromEncounter(e)
	// Only the signed-in brief carries the directory. Shared credentials,
	// document exports and model requests never include it.
	if role := callerOf(r.Context()).Role; role == roleOwner || role == roleClinician {
		b.Guidance = e.IndianGuidance()
	}
	emit(w, 200, b)
	return nil
}
func (s *Server) fhir(w http.ResponseWriter, r *http.Request, owner int) error {
	e, err := s.Store.Get(r.Context(), owner, r.PathValue("id"))
	if err != nil {
		return err
	}
	if err := checkReviewedRevision(r, e.Revision); err != nil {
		return err
	}
	s.refreshEvidence(r.Context(), owner, e)
	w.Header().Set("Content-Type", "application/fhir+json")
	w.Header().Set("Content-Disposition", `attachment; filename="healthctl-r4.json"`)
	return json.NewEncoder(w).Encode(interchange.FHIR(interchange.FromEncounter(e)))
}

// abdm exports a visit's history as an ABDM outpatient consultation record.
// It needs the patient record a visit has, so it exists only for histories
// taken in clinic mode.
func (s *Server) abdm(w http.ResponseWriter, r *http.Request, owner int) error {
	ctx, id := r.Context(), r.PathValue("id")
	e, err := s.Store.Get(ctx, owner, id)
	if err != nil {
		return err
	}
	if r.Pattern != "GET /api/encounters/{id}/abdm-health" {
		if err := checkReviewedRevision(r, e.Revision); err != nil {
			return err
		}
	}
	visit, patient, err := s.Store.VisitForEncounter(ctx, owner, id)
	if err != nil {
		return err
	}
	if visit == "" {
		return problem{409, "An ABDM record requires a clinic registration and visit history."}
	}
	p, err := s.Store.Patient(ctx, owner, patient)
	if err != nil {
		return err
	}
	v, err := s.Store.Visit(ctx, owner, visit)
	if err != nil {
		return err
	}
	s.refreshEvidence(ctx, owner, e)
	who := interchange.ABDMSubject{PatientID: p.ID, Name: p.Name, RecordNumber: p.RecordNumber, ABHA: p.ABHA, BirthYear: p.BirthYear, Clinic: s.ClinicName, VisitDay: v.Day}
	brief := interchange.FromEncounter(e)
	if r.Pattern == "GET /api/encounters/{id}/abdm-health" {
		if callerOf(ctx).Role != roleClinician {
			return errForbidden
		}
		if checkReviewedRevision(r, e.Revision) != nil || r.URL.Query().Get("revision") == "" || !brief.Confirmed || brief.HistoryRevision == 0 {
			return store.ErrConflict
		}
		doc, err := interchange.HealthDocument(brief, who)
		if err != nil {
			return bad("The PDF cannot preserve this text or length. Use the full JSON download for this visit.")
		}
		w.Header().Set("Content-Type", "application/fhir+json")
		w.Header().Set("Content-Disposition", `attachment; filename="healthctl-abdm-history.json"`)
		return json.NewEncoder(w).Encode(doc)
	}
	w.Header().Set("Content-Type", "application/fhir+json")
	w.Header().Set("Content-Disposition", `attachment; filename="healthctl-abdm-opconsult.json"`)
	return json.NewEncoder(w).Encode(interchange.ABDM(brief, who))
}
func (s *Server) access(w http.ResponseWriter, r *http.Request, owner int) error {
	ctx, id := r.Context(), r.PathValue("id")
	e, err := s.Store.Get(ctx, owner, id)
	if err != nil {
		return err
	}
	switch r.Method {
	case http.MethodGet:
		var expiry time.Time
		err := s.Store.DB.QueryRowContext(ctx, "SELECT expires_at FROM brief_access WHERE encounter_id=$1 AND history_revision=$2 AND expires_at>now()", id, e.Revision).Scan(&expiry)
		if errors.Is(err, sql.ErrNoRows) {
			emit(w, 200, object{"active": false})
			return nil
		}
		if err != nil {
			return err
		}
		emit(w, 200, object{"active": true, "expiresAt": expiry, "revision": e.Revision})
	case http.MethodDelete:
		if _, err = s.Store.DB.ExecContext(ctx, "DELETE FROM brief_access WHERE encounter_id=$1", id); err != nil {
			return err
		}
		emit(w, 200, object{"revoked": true})
	default:
		if err := checkReviewedRevision(r, e.Revision); err != nil {
			return err
		}
		if e.ConfirmedRevision != e.HistoryRevision {
			return bad("Confirm the current history before granting brief access.")
		}
		raw := token(32)
		digest := sha256.Sum256([]byte(raw))
		expiry := time.Now().UTC().Add(24 * time.Hour)
		res, err := s.Store.DB.ExecContext(ctx, `INSERT INTO brief_access(encounter_id,digest,history_revision,expires_at)
          SELECT id,$2,revision,$3 FROM encounters WHERE id=$1 AND owner_id=$4 AND revision=$5
          ON CONFLICT(encounter_id) DO UPDATE SET digest=excluded.digest,history_revision=excluded.history_revision,expires_at=excluded.expires_at`, id, digest[:], expiry, owner, e.Revision)
		if err != nil {
			return err
		}
		n, err := res.RowsAffected()
		if err != nil {
			return err
		}
		if n != 1 {
			return problem{409, "The encounter changed. Review the current brief and try again."}
		}
		emit(w, 200, object{"token": raw, "expiresAt": expiry, "revision": e.Revision})
	}
	return nil
}
func (s *Server) sharedBrief(w http.ResponseWriter, r *http.Request, _ int) error {
	raw, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	denied := problem{401, "A current, unexpired brief access token is required."}
	if !ok || len(raw) != 64 {
		return denied
	}
	digest := sha256.Sum256([]byte(raw))
	var owner, revision int
	var id string
	err := s.Store.DB.QueryRowContext(r.Context(), `SELECT e.owner_id,e.id,a.history_revision FROM brief_access a JOIN encounters e ON e.id=a.encounter_id WHERE a.digest=$1 AND a.expires_at>now() AND a.history_revision=e.revision`, digest[:]).Scan(&owner, &id, &revision)
	if errors.Is(err, sql.ErrNoRows) {
		return denied
	}
	if err != nil {
		return err
	}
	e, err := s.Store.Get(r.Context(), owner, id)
	if err != nil {
		return err
	}
	if e.Revision != revision || e.ConfirmedRevision != e.HistoryRevision {
		return denied
	}
	s.refreshEvidence(r.Context(), owner, e)
	emit(w, 200, interchange.FromEncounter(e))
	return nil
}
