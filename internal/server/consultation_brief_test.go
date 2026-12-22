package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ctlplne/healthctl/internal/clinical"
)

func switchAwayAndBack(t *testing.T, owner caller) caller {
	t.Helper()
	var created struct{ ID int }
	check(t, owner.call("POST", "/api/profiles", object{"label": "Fictional second journal", "carer": "Fictional carer", "relationship": "sibling", "authorized": true}), 200, &created)
	for _, profile := range []int{created.ID, 1} {
		w := owner.call("POST", "/api/profiles/switch", object{"id": profile})
		var session struct{ CSRF string }
		check(t, w, 200, &session)
		owner = caller{h: owner.h, cookie: w.Result().Cookies()[0], csrf: session.CSRF}
	}
	return owner
}

func TestConsultationBriefPostgres(t *testing.T) {
	mock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reply, _ := json.Marshal(clinical.Proposal{Action: "review", Reason: "Fictional review.", Choices: []string{}, Outstanding: []string{"Which earlier symptoms changed?"}, Findings: []clinical.FindingProposal{}, Items: []clinical.Item{}, UrgentEvidence: []clinical.Evidence{}})
		json.NewEncoder(w).Encode(object{"model": "fixture", "choices": []any{object{"finish_reason": "stop", "message": object{"role": "assistant", "content": string(reply)}}}})
	}))
	defer mock.Close()
	cfg := clinical.ProviderRef{Kind: "compatible", Endpoint: mock.URL + "/v1", Model: "fixture", Structured: "prompt"}
	t.Setenv("CLINICAL_ALLOWED_ENDPOINTS", cfg.Endpoint)
	s, db, owner, desk, doctor := clinic(t)
	const name = "Fictional April"
	const concern = "Fictional private earlier history"
	var source, target, demo clinical.Encounter
	check(t, owner.call("POST", "/api/encounters", intake(clinical.ProviderRef{Kind: "demo", Model: "synthetic", Structured: "auto"}, clinical.DemoConcern)), 200, &demo)
	command(t, owner, &demo, object{"action": "review"})
	command(t, owner, &demo, object{"action": "confirm"})
	selectProvider(t, owner, cfg)
	a := intake(cfg, concern)
	a["urgentNow"] = true
	check(t, owner.call("POST", "/api/encounters", a), 200, &source)
	command(t, owner, &source, object{"action": "review"})
	command(t, owner, &source, object{"action": "confirm"})
	link := startVisit(t, desk, name)
	user := openVisit(t, s.Handler(), link.Token, nil)
	check(t, user.call("POST", "/api/visit/start", agreedIntake(t, user)), 200, &target)
	if source.Pending != "" || source.FailedTask != "" || len(source.Warnings) == 0 {
		t.Fatal("invalid synthetic source")
	}
	path := func(e clinical.Encounter) string { return "/api/encounters/" + e.ID + "/consultation-brief" }
	input := func(e clinical.Encounter, action string) object {
		return object{"action": action, "revision": e.Revision, "confirm": true, "policy": consultationPolicy}
	}
	call := func(who caller, e clinical.Encounter, body object) *httptest.ResponseRecorder {
		return who.call("POST", path(e), body)
	}
	check(t, call(user, target, input(target, "request")), 409, nil)
	command(t, user, &target, object{"action": "review"})
	command(t, user, &target, object{"action": "confirm"})
	request := func() object {
		t.Helper()
		var response struct{ Reference, Clinician string }
		check(t, call(user, target, input(target, "request")), 200, &response)
		if len(response.Reference) != 32 || response.Clinician != "Dr Example" {
			t.Fatal("expected an assigned recipient and a reference")
		}
		b := input(source, "preview")
		b["registeredName"], b["reference"] = name, response.Reference
		return b
	}
	preview := func(b object) string {
		t.Helper()
		var out struct {
			Preview string
			Lines   []consultationLine
		}
		w := call(owner, source, b)
		check(t, w, 200, &out)
		if len(out.Preview) == 0 || len(out.Lines) < 4 || !out.Lines[0].Active || !bytes.Contains(w.Body.Bytes(), []byte(concern)) || bytes.Contains(w.Body.Bytes(), []byte(source.ID)) || bytes.Contains(w.Body.Bytes(), []byte(target.Concern)) || bytes.Contains(w.Body.Bytes(), []byte(name)) {
			t.Fatal("incorrect preview scope or warning")
		}
		b["action"], b["preview"] = "approve", out.Preview
		lines, _ := json.Marshal(out.Lines)
		return string(lines)
	}
	read := input(target, "read")
	b := request()
	for _, who := range []caller{user, desk, doctor} {
		w := call(who, source, b)
		if w.Code != 403 && w.Code != 404 {
			t.Fatal("personal record accessible", w.Code)
		}
	}
	check(t, call(user, target, read), 403, nil)
	check(t, call(desk, target, read), 403, nil)
	b["registeredName"] = "Fictional other"
	check(t, call(owner, source, b), 409, nil)
	b["registeredName"] = name
	b["revision"] = demo.Revision
	check(t, call(owner, demo, b), 409, nil)
	b["revision"] = source.Revision
	b["action"] = "approve"
	check(t, call(owner, source, b), 409, nil)
	b["action"] = "preview"
	want := preview(b)
	check(t, call(doctor, target, read), 409, nil)
	b["confirm"] = false
	check(t, call(owner, source, b), 400, nil)
	b["confirm"] = true
	check(t, call(owner, source, b), 200, nil)
	check(t, call(owner, source, b), 409, nil)
	replies := make(chan *httptest.ResponseRecorder, 2)
	for range 2 {
		go func() { replies <- call(doctor, target, read) }()
	}
	one, two := <-replies, <-replies
	if two.Code == 200 {
		one, two = two, one
	}
	var received struct{ Lines []consultationLine }
	check(t, one, 200, &received)
	check(t, two, 409, nil)
	got, _ := json.Marshal(received.Lines)
	if string(got) != want {
		t.Fatal("received different text from preview")
	}
	for _, who := range []caller{user, owner} {
		offer := request()
		preview(offer)
		check(t, call(owner, source, offer), 200, nil)
		e := target
		if who.cookie == owner.cookie {
			e = source
		}
		check(t, call(who, e, input(e, "withdraw")), 200, nil)
		check(t, call(doctor, target, read), 409, nil)
	}
	for _, change := range []string{"expiry", "assignment", "idle owner", "idle visit", "source"} {
		offer := request()
		preview(offer)
		check(t, call(owner, source, offer), 200, nil)
		switch change {
		case "expiry":
			if _, err := db.DB.Exec("UPDATE consultation_briefs SET expires_at=now()-interval '1 second'"); err != nil {
				t.Fatal(err)
			}
		case "assignment":
			if _, err := db.DB.Exec("UPDATE visits SET clinician_id=NULL; UPDATE visits SET clinician_id=(SELECT id FROM clinic_accounts WHERE role='clinician')"); err != nil {
				t.Fatal(err)
			}
		case "idle owner", "idle visit":
			if _, err := db.DB.Exec("UPDATE sessions SET last_seen=now()-interval '1 day' WHERE disclosure_ref IN (SELECT CASE WHEN $1 THEN owner_ref ELSE visit_ref END FROM consultation_briefs)", change == "idle owner"); err != nil {
				t.Fatal(err)
			}
			check(t, call(doctor, target, read), 409, nil)
			// Reset the synthetic clock for the next independent case.
			if _, err := db.DB.Exec("UPDATE sessions SET last_seen=now()"); err != nil {
				t.Fatal(err)
			}
			continue
		case "source":
			command(t, owner, &source, object{"action": "add_outcome", "source": "patient_reported", "date": "2026-11-11", "text": "A separate visit outcome."})
		}
		check(t, call(doctor, target, read), 409, nil)
	}
	var events string
	if err := db.DB.QueryRow("SELECT string_agg(event,' ') FROM audit_events").Scan(&events); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(events, "consultation-history/1 read") || strings.Contains(events, name) || strings.Contains(events, concern) || strings.Contains(events, b["reference"].(string)) {
		t.Fatal("missing or identifying audit event")
	}
	w := owner.call("GET", "/api/encounters/"+source.ID, nil)
	check(t, w, 200, nil)
	if bytes.Contains(w.Body.Bytes(), []byte(target.ID)) {
		t.Fatal("clinic record in personal source")
	}
	w = doctor.call("GET", "/api/encounters/"+target.ID, nil)
	check(t, w, 200, nil)
	if bytes.Contains(w.Body.Bytes(), []byte(concern)) {
		t.Fatal("personal content merged into clinic encounter")
	}

	offer := request()
	preview(offer)
	check(t, call(owner, source, offer), 200, nil)
	owner = switchAwayAndBack(t, owner)
	if code := call(doctor, target, read).Code; code != 409 {
		t.Fatal("permission remained usable after a profile switch", code)
	}
	offer = request()
	preview(offer)
	owner = switchAwayAndBack(t, owner)
	if code := call(owner, source, offer).Code; code != 409 {
		t.Fatal("preview remained usable after a profile switch", code)
	}
	offer = request()
	preview(offer)
	check(t, call(owner, source, offer), 200, nil)
	check(t, owner.call("POST", "/api/logout", nil), 200, nil)
	check(t, call(doctor, target, read), 409, nil)
	var n int
	if err := db.DB.QueryRow("SELECT count(*) FROM consultation_briefs").Scan(&n); err != nil || n != 0 {
		t.Fatal("sign-out must remove the permission", err)
	}
	request()
	check(t, user.call("POST", "/api/logout", nil), 200, nil)
	if err := db.DB.QueryRow("SELECT count(*) FROM consultation_briefs").Scan(&n); err != nil || n != 0 {
		t.Fatal("visit sign-out must remove the reference", err)
	}
}

func TestConsultationSummary(t *testing.T) {
	e := &clinical.Encounter{}
	e.ReviewStatus = "not_clinician_reviewed"
	e.RedFlagsDue = []clinical.RedFlagQuestion{{Question: "Unanswered fictional question?"}}
	e.Gaps = []clinical.Gap{{Element: "fictional", Note: "Check this missing element."}}
	e.Facts = []clinical.Fact{{Active: true, Confirmed: true, SourceOutdated: true, FindingProposal: clinical.FindingProposal{Concept: "obsolete"}}, {Active: true, FindingProposal: clinical.FindingProposal{Concept: "unconfirmed detail"}}}
	raw, err := json.Marshal(consultationSummary(e))
	if err != nil || !bytes.Contains(raw, []byte("Unanswered fictional question?")) || !bytes.Contains(raw, []byte("Check this missing element.")) || !bytes.Contains(raw, []byte("not clinician reviewed")) || bytes.Contains(raw, []byte("obsolete")) || bytes.Contains(raw, []byte("unconfirmed detail")) {
		t.Fatal("missing safety detail or unapproved content")
	}
}
