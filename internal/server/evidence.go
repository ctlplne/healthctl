package server

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/ctlplne/healthctl/internal/clinical"
	"github.com/ctlplne/healthctl/internal/evidence"
	"github.com/ctlplne/healthctl/internal/evidence/contextual"
	"github.com/ctlplne/healthctl/internal/privacy"
	"github.com/ctlplne/healthctl/internal/provider"
)

func (s *Server) evidenceRoutes(m *http.ServeMux) {
	s.route(m, "GET /api/clinic/collections", true, s.sensitive(s.reviewQueue))
	s.route(m, "GET /api/evidence", true, s.evidenceList)
	s.route(m, "GET /api/evidence/revision", true, s.evidenceRevision)
	s.route(m, "GET /api/encounters/{id}/research", true, s.evidenceRevision)
	s.route(m, "POST /api/evidence/search", true, s.evidenceSearch)
	s.route(m, "GET /api/evidence/{collection}/{version}/{passage}", true, s.evidenceGet)
	s.route(m, "POST /api/evidence/packs", true, s.sensitive(s.evidenceInstall))
	s.route(m, "GET /api/evidence/collections/{collection}/{version}/review", true, s.sensitive(s.evidenceReview))
	s.route(m, "POST /api/evidence/collections/{collection}/{version}/status", true, s.sensitive(s.evidenceChange))
	s.route(m, "GET /api/qualification", true, s.qualification)
}
func (s *Server) library() evidence.Library {
	return evidence.Library{DB: s.Store.DB, Audience: "legacy"}
}
func (s *Server) referenceLibrary(r *http.Request) evidence.Library {
	lib := s.library()
	lib.Audience = "personal"
	if callerOf(r.Context()).Role == roleClinician {
		lib.Audience = "clinic"
	}
	return lib
}

// Recheck a delayed interactive result without repeating its question or
// returning the contents of either the visit or the library. The encounter
// route also goes through the regular assignment check and access audit.
func (s *Server) evidenceRevision(w http.ResponseWriter, r *http.Request, owner int) error {
	var revision int
	if id := r.PathValue("id"); id != "" {
		if callerOf(r.Context()).Role != roleClinician {
			return errForbidden
		}
		e, err := s.Store.Get(r.Context(), owner, id)
		if err != nil {
			return err
		}
		if e.ScopeReason != "" || e.ConfirmedRevision == 0 || e.ConfirmedRevision != e.HistoryRevision {
			return problem{409, "Reopen the visit and check the confirmed history."}
		}
		revision = e.Revision
	}
	cat, err := s.referenceLibrary(r).Catalog(r.Context(), owner)
	if err != nil {
		return err
	}
	out := object{"corpusVersion": cat.Version, "checked": time.Now().UTC()}
	if revision != 0 {
		out["revision"] = revision
	}
	emit(w, 200, out)
	return nil
}

func (s *Server) evidenceList(w http.ResponseWriter, r *http.Request, owner int) error {
	lib := s.referenceLibrary(r)
	collections, err := lib.Collections(r.Context(), owner)
	if err != nil {
		return err
	}
	cat, err := lib.Catalog(r.Context(), owner)
	if err != nil {
		return err
	}
	emit(w, 200, object{"collections": collections, "corpusVersion": cat.Version, "coverage": cat.Coverage()})
	return nil
}
func (s *Server) evidenceSearch(w http.ResponseWriter, r *http.Request, owner int) error {
	var in struct {
		Query string `json:"query"`
		Mode  string `json:"mode"`
	}
	if err := decode(w, r, &in); err != nil {
		return err
	}
	in.Query, _ = (privacy.Masker{}).Text(in.Query)
	if strings.TrimSpace(in.Query) == "" || len(in.Query) > 512 {
		return bad("Enter a topic or question of up to 512 bytes.")
	}
	cat, err := s.referenceLibrary(r).Catalog(r.Context(), owner)
	if err != nil {
		return err
	}
	if in.Mode == "browse" {
		emit(w, 200, cat.Browse(in.Query))
		return nil
	}
	if in.Mode != "" && in.Mode != "question" {
		return bad("Choose a question or passage search.")
	}
	emit(w, 200, cat.Search(in.Query))
	return nil
}
func (s *Server) evidenceGet(w http.ResponseWriter, r *http.Request, owner int) error {
	p, err := s.referenceLibrary(r).Get(r.Context(), owner, r.PathValue("collection"), r.PathValue("version"), r.PathValue("passage"))
	if err != nil {
		return err
	}
	emit(w, 200, p)
	return nil
}
func evidenceErr(err error) error {
	switch {
	case errors.Is(err, evidence.ErrInvalid):
		return bad(err.Error())
	case errors.Is(err, evidence.ErrCapacity):
		return problem{409, "The installation reached its collection-version limit."}
	case errors.Is(err, evidence.ErrConflict):
		return problem{409, "The existing version is immutable. Supply a new version identifier."}
	}
	return err
}
func (s *Server) evidenceInstall(w http.ResponseWriter, r *http.Request, owner int) error {
	var in struct {
		Pack            evidence.Pack `json:"pack"`
		RightsConfirmed bool          `json:"rightsConfirmed"`
	}
	if err := decode(w, r, &in); err != nil {
		return err
	}
	if !in.RightsConfirmed {
		return bad("Confirm local licensing or reuse rights for every passage before installing the collection.")
	}
	if err := s.library().Install(r.Context(), owner, in.Pack); err != nil {
		return evidenceErr(err)
	}
	return s.evidenceList(w, r, owner)
}

// Only rights-bearing clinic material belongs to the delegated queue.
// No personal catalog, patient data, model settings or owner notes.
func (s *Server) reviewQueue(w http.ResponseWriter, r *http.Request, owner int) error {
	if owner != 1 || callerOf(r.Context()).Role != roleLead {
		return errForbidden
	}
	lib := s.library()
	lib.Audience = "clinic-review"
	rows, err := lib.Collections(r.Context(), owner)
	if err != nil {
		return evidenceErr(err)
	}
	for i := range rows {
		if rows[i].Access == nil || rows[i].Access.Audience != "clinic" {
			return errForbidden
		}
		rows[i].Reason = ""
	}
	emit(w, 200, object{"collections": rows})
	return nil
}

func (s *Server) evidenceChange(w http.ResponseWriter, r *http.Request, owner int) error {
	var in struct {
		ReviewedHash string `json:"reviewedHash"`
		Status       string `json:"status"`
		Reason       string `json:"reason"`
	}
	if err := decode(w, r, &in); err != nil {
		return err
	}
	ctx := r.Context()
	id, version := r.PathValue("collection"), r.PathValue("version")
	c := callerOf(ctx)
	var guard func(*sql.Tx) error
	if c.Role == roleLead {
		if owner != 1 {
			return errForbidden
		}
		guard = func(tx *sql.Tx) error {
			if err := holdGrant(ctx, tx, c); err != nil {
				return err
			}
			// A clinic activation must never retire an active personal or legacy version.
			var ok bool
			err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM evidence_versions v
 WHERE owner_id=1 AND collection=$1 AND version=$2 AND content_hash=$3
 AND manifest->'access'->>'audience'='clinic' AND
 (($4='withdrawn' AND status='active') OR ($4='active' AND status='quarantined' AND NOT EXISTS(
 SELECT 1 FROM evidence_versions WHERE owner_id=1 AND collection=$1 AND status='active'
 AND (manifest->'access'->>'audience') IS DISTINCT FROM 'clinic'))))`, id, version, in.ReviewedHash, in.Status).Scan(&ok)
			if err != nil {
				return err
			}
			if !ok {
				return problem{409, "Review the current clinic version and its rights again. Ask the owner to resolve a change of audience or a rollback."}
			}
			event := "collection_activated"
			if in.Status == "withdrawn" {
				event = "collection_withdrawn"
			}
			_, err = tx.ExecContext(ctx, "INSERT INTO audit_events(owner_id,actor,event) VALUES(1,$1,$2)", c.actor(), event+" "+in.ReviewedHash)
			return err
		}
	}
	if err := s.library().ChangeGuarded(ctx, owner, id, version, in.Status, in.Reason, in.ReviewedHash, guard); err != nil {
		return evidenceErr(err)
	}
	if c.Role == roleLead {
		return s.reviewQueue(w, r, owner)
	}
	return s.evidenceList(w, r, owner)
}
func (s *Server) attachAssessmentEvidence(ctx context.Context, owner int, e *clinical.Encounter) {
	if len(e.Assessments) == 0 {
		return
	}
	a := &e.Assessments[len(e.Assessments)-1]
	a.Literature = []evidence.Support{}
	lib := s.library()
	if e.ID != "" {
		if visit, _, err := s.Store.VisitForEncounter(ctx, owner, e.ID); err != nil || visit != "" {
			lib.Audience = "bundled"
		}
	}
	cat, err := lib.Catalog(ctx, owner)
	if err == nil {
		a.CorpusVersion = cat.Version
	}
	for i, item := range a.Items {
		result := evidence.Result{Outcome: "unavailable", Reason: "The local reference library was unavailable at the time of assessment.", Passages: []evidence.Passage{}, Conflicts: []string{}}
		support := evidence.Support{ItemIndex: i, Relation: "unavailable", Result: result, ClaimLinks: []evidence.ClaimLink{}}
		if err == nil {
			support = contextual.Explain(cat, e, i, item)
		}
		a.Literature = append(a.Literature, support)
	}
}

// Use the age at confirmation. A later intake correction must never
// rewrite a prior assessment or promote a formerly ineligible quotation.
func citationAge(e *clinical.Encounter, revision int) int {
	if revision < 1 {
		return 0
	}
	for _, summary := range e.Summaries {
		if summary.HistoryRevision == revision {
			return summary.Age
		}
	}
	if revision == e.HistoryRevision && revision == e.ConfirmedRevision {
		return e.Age
	}
	return 0
}

// The collection lifecycle and historical revision are separate.
func citationStatus(c evidence.Collection, p evidence.Passage, age int) string {
	switch {
	case c.Status == "retired" || c.Status == "withdrawn":
		return c.Status
	case c.Status != "active" || c.ReviewBlocked || !c.Usable || c.Access != nil || p.License != nil ||
		c.ContentHash == "" || c.ContentHash != p.ManifestHash:
		return "unavailable"
	case !p.EligibleForHistory(age):
		return "population not verified"
	default:
		return "active"
	}
}

func (s *Server) refreshEvidence(ctx context.Context, owner int, e *clinical.Encounter) {
	needed := false
	for _, a := range e.Assessments {
		if len(a.Literature) > 0 {
			needed = true
			break
		}
	}
	if !needed {
		return
	}
	all, err := s.library().Collections(ctx, owner)
	status := map[string]evidence.Collection{}
	if err == nil {
		for _, c := range all {
			status[c.ID+"/"+c.Version] = c
		}
	}
	var legacy evidence.Catalog
	var checkedLegacy bool
	for ai := range e.Assessments {
		age := citationAge(e, e.Assessments[ai].HistoryRevision)
		for i := range e.Assessments[ai].Literature {
			for j := range e.Assessments[ai].Literature[i].Passages {
				p := &e.Assessments[ai].Literature[i].Passages[j]
				c := status[p.Collection+"/"+p.Version]
				checked := *p
				if checked.ManifestHash == "" && c.Usable && c.Status == "active" && c.Access == nil {
					if !checkedLegacy {
						// A failed read leaves an empty index and fails closed.
						legacy, _ = s.library().Catalog(ctx, owner)
						checkedLegacy = true
					}
					checked.ManifestHash = legacy.LegacyManifest(checked)
				}
				p.Status = citationStatus(c, checked, age)
			}
		}
	}
}
func (s *Server) recordModelUsage(parent context.Context, owner int, cfg provider.Config, m provider.Metadata, callErr error, rejected []clinical.Rejection) {
	s.recordEncounterUsage(parent, owner, "", cfg, m, callErr, rejected)
}

// recordEncounterUsage records one model call, linked to its encounter.
func (s *Server) recordEncounterUsage(parent context.Context, owner int, encounterID string, cfg provider.Config, m provider.Metadata, callErr error, rejected []clinical.Rejection, mode ...string) {
	task := "unknown"
	if len(mode) == 1 {
		task = mode[0]
	}
	s.recordOperation(parent, owner, encounterID, cfg, m, callErr, rejected, task, "encounter")
}

func (s *Server) recordOperation(parent context.Context, owner int, encounterID string, cfg provider.Config, m provider.Metadata, callErr error, rejected []clinical.Rejection, task, purpose string) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(parent), 3*time.Second)
	defer cancel()
	status := "returned"
	if callErr != nil {
		status = "failed"
	}
	// Log the provider's filtered support identifiers only. The error type
	// discards the remote body, message, credentials and unknown parameters.
	var planErr *provider.ChatGPTError
	if s.Logger != nil && errors.As(callErr, &planErr) {
		s.Logger.Printf("event=chatgpt_request_failed http=%d shape=%s code=%s param=%s request_id=%s", planErr.HTTPStatus, planErr.BodyShape, planErr.Code, planErr.Param, planErr.RequestID)
	}
	validator, policy := clinical.ValidatorVersion, clinical.PolicyVersion
	if task == "transcription" || task == "probe" {
		// Neither operation checks clinical claims.
		validator, policy = "", ""
	}
	u := m.Usage
	counts, _ := json.Marshal(clinical.RejectionCounts(rejected))
	_, err := s.Store.DB.ExecContext(ctx, `INSERT INTO model_operations(owner_id,provider,model,returned_model,destination_hash,status,requests,retries,input_tokens,output_tokens,usage_complete,duration_ms,estimated_usd,validator_version,rejected_items,failure_reason,encounter_id,redaction_version,redaction_count,task,repairs,prompt_version,schema_version,policy_version,purpose)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,NULLIF($17,''),$18,$19,$20,$21,$22,$23,$24,$25)`, owner, cfg.Kind, cfg.Model, m.ReturnedModel, evidence.Hash([]byte(cfg.Destination())), status, u.Requests, u.Retries, u.InputTokens, u.OutputTokens, u.Requests > 0 && u.Requests == u.Reported, u.DurationMS, u.EstimatedUSD, validator, counts, m.FailureReason, encounterID, m.Settings["redactionVersion"], m.Settings["redactionCount"], task, u.Repairs, m.PromptVersion, m.SchemaVersion, policy, purpose)
	if err != nil && s.Logger != nil {
		s.Logger.Print("event=usage_record_unavailable")
	}
}
func (s *Server) qualification(w http.ResponseWriter, r *http.Request, owner int) error {
	ctx := r.Context()
	db := s.Store.DB
	var raw []byte
	var cfg provider.Config
	if err := db.QueryRowContext(ctx, "SELECT provider FROM owners WHERE id=$1", owner).Scan(&raw); err != nil {
		return err
	}
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return err
	}
	configs := []object{}
	for _, kind := range []string{"compatible", "openai", "anthropic", "chatgpt"} {
		configs = append(configs, object{"provider": kind, "model": "", "status": "protocol_fixtures", "detail": "Wire-contract regression fixtures exercised this adapter. Live model quality has not been established."})
	}
	rows, err := db.QueryContext(ctx, `SELECT provider,model,destination_hash,count(*) FILTER (WHERE status='returned'),count(*) FILTER (WHERE status='failed'),max(occurred_at) FROM model_operations WHERE purpose='encounter' AND owner_id=$1 GROUP BY provider,model,destination_hash ORDER BY max(occurred_at) DESC`, owner)
	if err != nil {
		return err
	}
	for rows.Next() {
		var kind, model, hash string
		var ok, failed int
		var date time.Time
		if err = rows.Scan(&kind, &model, &hash, &ok, &failed, &date); err != nil {
			rows.Close()
			return err
		}
		status, detail := "observed_failure", "The configured endpoint has returned no valid proposal in the recorded operations."
		if ok > 0 {
			status = "observed_response"
			detail = "This destination returned a validated proposal. The response may come from a local or test server; this is not clinical qualification."
		}
		configs = append(configs, object{"provider": kind, "model": model, "destinationId": hash[:12], "status": status, "detail": detail, "successes": ok, "failures": failed, "lastObserved": date})
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	var operations, failed, requests, retries, inputs, outputs, incomplete, unpriced int64
	var cost, p50, p95 sql.NullFloat64
	err = db.QueryRowContext(ctx, `SELECT count(*),count(*) FILTER(WHERE status='failed'),COALESCE(sum(requests),0),COALESCE(sum(retries),0),COALESCE(sum(input_tokens),0),COALESCE(sum(output_tokens),0),count(*) FILTER(WHERE NOT usage_complete),count(*) FILTER(WHERE estimated_usd IS NULL),sum(estimated_usd),percentile_cont(0.5) WITHIN GROUP (ORDER BY duration_ms),percentile_cont(0.95) WITHIN GROUP (ORDER BY duration_ms) FROM model_operations WHERE purpose='encounter' AND owner_id=$1`, owner).Scan(&operations, &failed, &requests, &retries, &inputs, &outputs, &incomplete, &unpriced, &cost, &p50, &p95)
	if err != nil {
		return err
	}
	value := func(n sql.NullFloat64) any {
		if !n.Valid {
			return nil
		}
		return n.Float64
	}
	validation, err := s.validationSummary(ctx, owner)
	if err != nil {
		return err
	}
	rate := provider.ReadRate(cfg)
	emit(w, 200, object{"configurations": configs, "budget": provider.Budgets(), "rates": object{"inputUSDPerMillion": rate.Input, "outputUSDPerMillion": rate.Output}, "usage": object{"operations": operations, "failures": failed, "requests": requests, "retries": retries, "inputTokens": inputs, "outputTokens": outputs, "incompleteUsageOperations": incomplete, "unpricedOperations": unpriced, "pricedSubtotalUSD": value(cost), "p50LatencyMs": value(p50), "p95LatencyMs": value(p95)}, "validation": validation})
	return nil
}

// validationSummary counts dropped items and failed calls by reason code. The
// codes are fixed application strings, so they reveal nothing about a history.
func (s *Server) validationSummary(ctx context.Context, owner int) (object, error) {
	dropped := object{}
	rows, err := s.Store.DB.QueryContext(ctx, `SELECT key, sum(value::int) FROM model_operations, jsonb_each_text(rejected_items) WHERE purpose='encounter' AND owner_id=$1 GROUP BY key ORDER BY key`, owner)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var code string
		var n int64
		if err := rows.Scan(&code, &n); err != nil {
			return nil, err
		}
		dropped[code] = n
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	failures := object{}
	rows2, err := s.Store.DB.QueryContext(ctx, `SELECT failure_reason, count(*) FROM model_operations WHERE purpose='encounter' AND owner_id=$1 AND status='failed' AND failure_reason<>'' GROUP BY failure_reason ORDER BY failure_reason`, owner)
	if err != nil {
		return nil, err
	}
	defer rows2.Close()
	for rows2.Next() {
		var code string
		var n int64
		if err := rows2.Scan(&code, &n); err != nil {
			return nil, err
		}
		failures[code] = n
	}
	return object{"validatorVersion": clinical.ValidatorVersion, "droppedItems": dropped, "failedCalls": failures}, rows2.Err()
}

func (s *Server) evidenceReview(w http.ResponseWriter, r *http.Request, owner int) error {
	p, err := s.library().Review(r.Context(), owner, r.PathValue("collection"), r.PathValue("version"))
	if err != nil {
		return evidenceErr(err)
	}
	if callerOf(r.Context()).Role == roleLead && (owner != 1 || p.Access == nil || p.Access.Audience != "clinic") {
		return sql.ErrNoRows
	}
	emit(w, 200, p)
	return nil
}
