package server

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/ctlplne/healthctl/internal/clinical"
	"github.com/ctlplne/healthctl/internal/store"
)

func TestWorkspaceBoundariesPostgres(t *testing.T) {
	s, db, owner, desk, doctor := clinic(t)
	for _, who := range []caller{owner, desk, doctor} {
		check(t, who.call("GET", "/api/clinic/arithmetic-examples", nil), 403, nil)
	}
	link := startVisit(t, desk, "Fictional Example")
	user := openVisit(t, s.Handler(), link.Token, nil)
	var e clinical.Encounter
	check(t, user.call("POST", "/api/visit/start", agreedIntake(t, user)), 200, &e)
	path := "/api/encounters/" + e.ID
	for _, ep := range []string{"/api/encounters", "/api/timeline"} {
		w := owner.call("GET", ep, nil)
		check(t, w, 200, nil)
		if bytes.Contains(w.Body.Bytes(), []byte(e.ID)) {
			t.Fatal("clinic history entered personal view", ep)
		}
	}
	check(t, owner.call("GET", path, nil), 404, nil)
	check(t, doctor.call("GET", path, nil), 200, nil)
	check(t, owner.call("POST", "/api/clinic/accounts", object{"username": "other-doctor", "password": clinicianPassword, "role": "clinician", "displayName": "Other"}), 200, nil)
	other := signIn(t, s.Handler(), "other-doctor", clinicianPassword, "clinician")
	check(t, other.call("GET", path, nil), 404, nil)
	if bytes.Contains(other.call("GET", "/api/clinic/day", nil).Body.Bytes(), []byte(link.PatientID)) {
		t.Fatal("unassigned visit in queue")
	}
	check(t, desk.call("DELETE", "/api/clinic/visits/"+link.VisitID+"/link", nil), 200, nil)
	check(t, user.call("GET", path, nil), 401, nil)
	check(t, caller{h: s.Handler()}.call("POST", "/api/visit/open", object{"token": link.Token}), 401, nil)
	// Simulate a pre-assignment visit. It requires an explicit new assignment.
	if _, err := db.DB.Exec("UPDATE visits SET clinician_id=NULL WHERE id=$1", link.VisitID); err != nil {
		t.Fatal(err)
	}
	check(t, doctor.call("GET", path, nil), 404, nil)
}

func TestReplicaKeepsLiveLeasePostgres(t *testing.T) {
	db, _, _ := testStore(t)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	if _, err := db.DB.Exec("INSERT INTO owners(id,username,password_hash) VALUES(1,'fiction','x')"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.DB.Exec("INSERT INTO model_jobs(owner_id,encounter_id,task,revision,status,attempts,lease_until) VALUES(1,'fiction','interview',3,'running',1,now()+interval '1 minute')"); err != nil {
		t.Fatal(err)
	}
	second := newTestServer(db, io.Discard)
	second.Lifetime = ctx
	second.Handler()
	time.Sleep(100 * time.Millisecond)
	if jobs := jobStatus(t, second, "fiction"); len(jobs) != 1 || jobs[0] != "running" {
		t.Fatalf("replica disturbed lease: %v", jobs)
	}
}

func checkRehearsalFields(t *testing.T, b []byte, finished bool) {
	t.Helper()
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(b, &fields); err != nil {
		t.Fatal(err)
	}
	checkSet := func(got map[string]json.RawMessage, names []string) {
		t.Helper()
		if len(got) != len(names) {
			t.Fatalf("unexpected feedback fields, got %d want %d", len(got), len(names))
		}
		for _, name := range names {
			if _, ok := got[name]; !ok {
				t.Errorf("missing feedback field %q", name)
			}
		}
	}
	expected := []string{"format", "simulation", "model", "startedAt", "generatedAt", "visits", "started", "confirmed", "remoteCalls", "modelCostUSD", "notice"}
	if finished {
		expected = append(expected, "exercise", "limits")
		var worksheet map[string]json.RawMessage
		if err := json.Unmarshal(fields["exercise"], &worksheet); err != nil {
			t.Fatal(err)
		}
		checkSet(worksheet, []string{"revision", "department", "usualSeconds", "missing", "assisted", "startedAt", "endedAt", "elapsedSeconds"})
	}
	checkSet(fields, expected)
}

func TestEvaluationResetPostgres(t *testing.T) {
	db, _, _ := testStore(t)
	s := newTestServer(db, io.Discard)
	owner := caller{h: s.Handler()}
	owner.signup(t)
	demo := clinical.ProviderRef{Kind: "demo", Model: "synthetic", Structured: "auto"}
	selectProvider(t, owner, demo)
	var personal clinical.Encounter
	check(t, owner.call("POST", "/api/encounters", intake(demo, clinical.DemoConcern)), 200, &personal)
	w := owner.call("POST", "/api/evaluation", object{})
	var session struct {
		CSRF       string
		Evaluation bool
	}
	check(t, w, 200, &session)
	if !session.Evaluation {
		t.Fatal("missing simulation label")
	}
	admin := caller{h: owner.h, csrf: session.CSRF, cookie: w.Result().Cookies()[0]}
	for _, ep := range []string{"/api/encounters/" + personal.ID, "/api/settings", "/api/chatgpt", "/api/diary"} {
		check(t, admin.call("GET", ep, nil), http.StatusForbidden, nil)
	}
	check(t, owner.call("GET", "/api/encounters", nil), 401, nil)
	link := startVisit(t, admin, "Fictional Example")
	user := openVisit(t, admin.h, link.Token, nil)
	var e clinical.Encounter
	check(t, user.call("POST", "/api/visit/start", agreedIntake(t, user)), 200, &e)
	if !e.Demo {
		t.Fatal("rehearsal entered live provider")
	}
	const examples = "/api/clinic/arithmetic-examples"
	for _, who := range []caller{admin, user} {
		check(t, who.call("GET", examples, nil), 403, nil)
	}
	check(t, admin.call("POST", "/api/clinic/accounts", object{"username": "score-demo", "password": clinicianPassword, "role": "clinician", "displayName": "Rehearsal doctor"}), 200, nil)
	reviewer := signIn(t, admin.h, "score-demo", clinicianPassword, "clinician")
	// caller.call marshals nil into a nonempty JSON null body. Keep that
	// refusal and send the browser's actual bodyless GET separately.
	check(t, reviewer.call("GET", examples, nil), 400, nil)
	check(t, reviewer.call("GET", examples, object{"q1": 1}), 400, nil)
	fixedSheet := func(path string) *httptest.ResponseRecorder {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "http://localhost"+path, nil)
		req.AddCookie(reviewer.cookie)
		res := httptest.NewRecorder()
		reviewer.h.ServeHTTP(res, req)
		return res
	}
	check(t, fixedSheet(examples+"?revision=2"), 400, nil)
	var sheet struct {
		Simulation bool
		Examples   []clinical.ScoreExample
	}
	responseSheet := fixedSheet(examples)
	check(t, responseSheet, 200, &sheet)
	if !sheet.Simulation || len(sheet.Examples) != 7 || bytes.Contains(responseSheet.Body.Bytes(), []byte(e.ID)) || bytes.Contains(responseSheet.Body.Bytes(), []byte("Fictional Example")) {
		t.Fatal("unsafe example data")
	}
	var count int
	if err := db.DB.QueryRow("SELECT count(*) FROM calculation_history").Scan(&count); err != nil || count != 0 {
		t.Fatal("example entered calculation history", err)
	}
	check(t, admin.call("GET", "/api/evaluation", nil), 200, nil)
	// A busy installation can have just one free pool slot. Never reserve
	// one connection while waiting for a second to load the same report.
	db.DB.SetMaxOpenConns(1)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	req := httptest.NewRequestWithContext(ctx, "GET", "http://localhost/api/evaluation", nil)
	req.AddCookie(admin.cookie)
	resp := httptest.NewRecorder()
	admin.h.ServeHTTP(resp, req)
	db.DB.SetMaxOpenConns(12)
	var snapshot struct {
		Visits, Started, Confirmed int
		Simulation                 bool
	}
	check(t, resp, 200, &snapshot)
	checkRehearsalFields(t, resp.Body.Bytes(), false)
	if snapshot.Visits != 1 || snapshot.Started != 1 || snapshot.Confirmed != 0 || !snapshot.Simulation {
		t.Fatal("incorrect one-connection rehearsal snapshot")
	}
	path := "/api/evaluation"
	attempt := object{"department": "general", "usualSeconds": 120, "missing": []string{"link"}}
	check(t, user.call("PUT", path, attempt), 403, nil)
	check(t, admin.call("PUT", path, object{"department": "general", "missing": []string{"Fictional Example"}}), 400, nil)
	check(t, admin.call("PUT", path, attempt), 200, nil)
	check(t, admin.call("PUT", path, attempt), 409, nil)
	attempt["revision"] = 1
	attempt["finish"] = true
	attempt["assisted"] = true
	check(t, admin.call("PUT", path, attempt), 200, nil)
	var report struct{ Exercise exercise }
	response := admin.call("GET", path, nil)
	check(t, response, 200, &report)
	checkRehearsalFields(t, response.Body.Bytes(), true)
	if !report.Exercise.Assisted || report.Exercise.Ended == nil || report.Exercise.Revision != 2 || bytes.Contains(response.Body.Bytes(), []byte(link.PatientID)) {
		t.Fatal("unsafe or missing rehearsal worksheet")
	}
	check(t, admin.call("DELETE", "/api/evaluation", object{"confirm": "RESET"}), 200, nil)
	check(t, user.call("GET", "/api/visit", nil), 401, nil)
	check(t, fixedSheet(examples), 401, nil)
	if _, err := db.Get(t.Context(), 2, e.ID); err == nil {
		t.Fatal("reset left history")
	}
	var remaining bool
	if err := db.DB.QueryRow("SELECT EXISTS(SELECT 1 FROM rehearsal_exercise)").Scan(&remaining); err != nil || remaining {
		t.Fatal("worksheet survived reset")
	}
	if _, err := db.Get(t.Context(), 1, personal.ID); err != nil {
		t.Fatal(err)
	}
}

func TestConsultationPostgres(t *testing.T) {
	s, db, owner, desk, doctor := clinic(t)
	link := startVisit(t, desk, "Fictional Example")
	user := openVisit(t, s.Handler(), link.Token, nil)
	var e clinical.Encounter
	check(t, user.call("POST", "/api/visit/start", agreedIntake(t, user)), 200, &e)
	path := "/api/encounters/" + e.ID
	for _, who := range []caller{user, desk, owner} {
		if w := who.call("GET", path+"/medicine-checks", nil); w.Code != 403 && w.Code != 404 {
			t.Fatal("private checks visible", w.Code)
		}
		if w := who.call("GET", path+"/research", nil); w.Code != 403 && w.Code != 404 {
			t.Fatal("unauthorized lookup revision", w.Code)
		}
		for _, ep := range []string{"/drafts", "/research"} {
			w := who.call("POST", path+ep, object{})
			if w.Code != 403 && w.Code != 404 {
				t.Fatal("unauthorized consultation", w.Code)
			}
		}
	}
	check(t, doctor.call("POST", path+"/drafts", object{"revision": e.Revision}), 409, nil)
	command(t, user, &e, object{"action": "review"})
	command(t, user, &e, object{"action": "confirm"})
	var checks struct{ Checks []clinical.MedicineChecks }
	check(t, doctor.call("GET", path+"/medicine-checks", nil), 200, &checks)
	if len(checks.Checks) != 1 || checks.Checks[0].Stale {
		t.Fatal("missing saved check after confirmation")
	}
	var scopeVersion struct {
		Revision               int
		CorpusVersion, Checked string
	}
	stamp := doctor.call("GET", path+"/research", nil)
	check(t, stamp, 200, &scopeVersion)
	if scopeVersion.Revision != e.Revision || scopeVersion.Checked == "" || scopeVersion.CorpusVersion == "" || bytes.Contains(stamp.Body.Bytes(), []byte(e.ID)) || bytes.Contains(stamp.Body.Bytes(), []byte(e.Concern)) {
		t.Fatal("invalid scoped search checkpoint")
	}
	req := object{"query": "hay fever", "revision": e.Revision}
	w := doctor.call("POST", path+"/research", req)
	check(t, w, 200, nil)
	if !bytes.Contains(w.Body.Bytes(), []byte("hay-fever-symptoms")) {
		t.Fatal("no applicable citation")
	}
	var scoped struct {
		Evidence struct {
			Comparison []struct {
				Quote    string
				Reported []string
			}
			ClaimLinks []struct {
				Quote   string
				FactIDs []string
			}
		}
	}
	check(t, doctor.call("POST", path+"/research", object{"query": "Can hay fever cause sneezing?", "revision": e.Revision}), 200, &scoped)
	rows, claims := scoped.Evidence.Comparison, scoped.Evidence.ClaimLinks
	if len(rows) != 1 || rows[0].Quote != "Sneezing" || len(rows[0].Reported) != 1 ||
		len(claims) != 1 || claims[0].Quote != "Sneezing" || len(claims[0].FactIDs) != 1 || claims[0].FactIDs[0] != rows[0].Reported[0] {
		t.Fatalf("focused research returned %d comparisons and %d links", len(rows), len(claims))
	}
	check(t, doctor.call("POST", "/api/evidence/search", req), 400, nil)
	w = doctor.call("POST", "/api/evidence/search", object{"query": "hay fever"})
	check(t, w, 200, nil)
	if bytes.Contains(w.Body.Bytes(), []byte(e.ID)) || bytes.Contains(w.Body.Bytes(), []byte(e.Concern)) {
		t.Fatal("standalone evidence contained a chart")
	}
	if bytes.Contains(w.Body.Bytes(), []byte(`"comparison"`)) || bytes.Contains(w.Body.Bytes(), []byte(`"claimLinks"`)) {
		t.Fatal("chart comparison visible in standalone results")
	}
	var draft visitDocument
	payload := object{"kind": "referral", "note": "Fictional referral", "requestId": token(16), "revision": e.Revision}
	check(t, doctor.call("POST", path+"/drafts", payload), 200, &draft)
	if len(draft.Lines) < 4 || !draft.Simulation || draft.Approved {
		t.Fatal("missing origins or wrong status")
	}
	// Capture the exact source revisions that were current at the initial
	// read. The final authorization must validate them again before output.
	scope := store.DocumentScope{Revision: e.Revision, Encounter: e.ID, Actor: draft.Author}
	if err := db.DB.QueryRow("SELECT owner_id,clinician_id FROM visits WHERE id=$1", link.VisitID).Scan(&scope.Owner, &scope.Author); err != nil {
		t.Fatal(err)
	}
	if err := db.AuthorizeDocumentOutput(t.Context(), scope, draft.ID, "print"); err != store.ErrConflict {
		t.Fatalf("unapproved version: %v", err)
	}
	var duplicate visitDocument
	check(t, doctor.call("POST", path+"/drafts", payload), 200, &duplicate)
	if duplicate.ID != draft.ID || !duplicate.Created.Equal(draft.Created) {
		t.Fatal("retry created a second draft")
	}
	payload["note"] = "Different wording"
	check(t, doctor.call("POST", path+"/drafts", payload), 409, nil)
	payload["note"] = "Fictional referral"
	var raw []byte
	if err := db.DB.QueryRow("SELECT payload FROM visit_documents WHERE id=$1", draft.ID).Scan(&raw); err != nil || bytes.Contains(raw, []byte("Fictional referral")) {
		t.Fatal("document unprotected", err)
	}
	payload["approve"], payload["previous"], payload["requestId"] = true, draft.ID, token(16)
	check(t, doctor.call("POST", path+"/drafts", payload), 200, &draft)
	check(t, doctor.call("POST", path+"/drafts", payload), 200, &duplicate)
	if !duplicate.Approved || duplicate.ID != draft.ID || !duplicate.Created.Equal(draft.Created) {
		t.Fatal("approval retry issued another version")
	}
	var approvals, reads int
	if err := db.DB.QueryRow("SELECT count(*) FILTER(WHERE event=$2), count(*) FILTER(WHERE event=$3) FROM audit_events WHERE encounter_id=$1", e.ID, "document_approved "+draft.ID, "access document_replay "+draft.ID).Scan(&approvals, &reads); err != nil || approvals != 1 || reads != 1 {
		t.Fatalf("unexpected document events %d / %d: %v", approvals, reads, err)
	}
	check(t, doctor.call("POST", path+"/document-output", object{"id": draft.ID, "action": "copy"}), 200, nil)
	check(t, user.call("POST", path+"/document-output", object{"id": draft.ID, "action": "copy"}), 403, nil)
	if !draft.Approved {
		t.Fatal("document approval missing")
	}
	for _, a := range e.Answers {
		if a.Kind == "concern" && a.Active {
			command(t, user, &e, object{"action": "correct_answer", "answerId": a.ID, "text": "It was my father who was sneezing."})
			break
		}
	}
	var out struct{ Documents []visitDocument }
	check(t, doctor.call("GET", path+"/drafts", nil), 200, &out)
	if len(out.Documents) != 2 || !out.Documents[0].Outdated || !out.Documents[1].Outdated {
		t.Fatal("correction did not invalidate drafts")
	}
	for _, action := range []string{"print", "copy"} {
		if err := db.AuthorizeDocumentOutput(t.Context(), scope, draft.ID, action); err != store.ErrConflict {
			t.Fatalf("outdated %s: %v", action, err)
		}
	}
	var authorized int
	if err := db.DB.QueryRow(`SELECT count(*) FROM audit_events WHERE encounter_id=$1 AND event IN ($2,$3)`, e.ID, "document_print_authorized "+draft.ID, "document_copy_authorized "+draft.ID).Scan(&authorized); err != nil || authorized != 1 {
		t.Fatalf("got %d output events: %v", authorized, err)
	}
	check(t, doctor.call("POST", path+"/document-output", object{"id": draft.ID, "action": "print"}), 409, nil)
	check(t, doctor.call("POST", path+"/research", req), 409, nil)
	check(t, doctor.call("GET", path+"/research", nil), 409, nil)
	check(t, doctor.call("POST", path+"/drafts", payload), 409, nil)
}

func TestClinicMinimizationPostgres(t *testing.T) {
	s, _, _, desk, doctor := clinic(t)
	link := startVisit(t, desk, "Fictional Mira")
	user := openVisit(t, s.Handler(), link.Token, nil)
	text := "Fictional Mira had 5.4 mg/dL · ABCDF5432P"
	var preview struct {
		Text  string
		Count int
	}
	check(t, user.call("POST", "/api/disclosure/preview", object{"text": text}), 200, &preview)
	if preview.Text != "⟦private⟧ had 5.4 mg/dL · ⟦private⟧" || preview.Count != 2 {
		t.Fatal("preview not minimized")
	}
	for _, c := range []caller{desk, doctor} {
		check(t, c.call("POST", "/api/disclosure/preview", object{"text": text}), 403, nil)
	}
	var e clinical.Encounter
	check(t, user.call("POST", "/api/visit/start", agreedIntake(t, user)), 200, &e)
	mask, err := s.encounterMask(t.Context(), 1, e.ID)
	if err != nil {
		t.Fatal(err)
	}
	safe, _ := mask.Text(text)
	if safe != preview.Text {
		t.Fatal("preview drift")
	}
}
