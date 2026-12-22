package server

import (
	"encoding/json"
	"github.com/ctlplne/healthctl/internal/clinical"
	"github.com/ctlplne/healthctl/internal/evidence"
	"github.com/ctlplne/healthctl/internal/provider"
	"io"
	"strings"
	"testing"
)

func TestLibraryLifecycleAndUsagePostgres(t *testing.T) {
	db, _, _ := testStore(t)
	s := newTestServer(db, io.Discard)
	c := caller{h: s.Handler()}
	check(t, c.call("POST", "/api/evidence/search", object{"query": "migraine"}), 401, nil)
	check(t, c.call("GET", "/api/qualification", nil), 401, nil)
	c.signup(t)
	var r evidence.Result
	check(t, c.call("POST", "/api/evidence/search", object{"query": "migraine"}), 200, &r)
	if len(r.Passages) != 1 || r.Outcome != "passages" {
		t.Fatal("bundled source unavailable")
	}
	p := evidence.Starter()
	p.ID = "owner-set"
	p.Version = "v1"
	p.Passages = p.Passages[:1]
	p.Passages[0].Topics = []string{"training topic"}
	install := func(want int) {
		check(t, c.call("POST", "/api/evidence/packs", object{"pack": p, "rightsConfirmed": true}), want, nil)
	}
	check(t, c.call("POST", "/api/evidence/packs", object{"pack": p}), 400, nil)
	install(200)
	p.Passages[0].Topics = []string{"altered training topic"}
	install(409)
	p.Version = "v2"
	install(200)
	check(t, c.call("GET", "/api/evidence/owner-set/v1/cold-definition", nil), 200, &r.Passages[0])
	if r.Passages[0].Status != "retired" {
		t.Fatal("replacement did not retire v1")
	}
	activate := func(v, status string) {
		check(t, c.call("POST", "/api/evidence/collections/owner-set/"+v+"/status", object{"status": status, "reason": "Synthetic version transition"}), 200, nil)
	}
	activate("v1", "active")
	check(t, c.call("POST", "/api/evidence/search", object{"query": "training topic"}), 200, &r)
	if len(r.Passages) != 1 || r.Passages[0].Version != "v1" {
		t.Fatal("rollback did not activate immutable version")
	}
	e := &clinical.Encounter{AssessmentRecord: clinical.AssessmentRecord{Assessments: []clinical.Assessment{{Items: []clinical.Item{{Name: "Training topic"}}}}}}
	s.attachAssessmentEvidence(t.Context(), 1, e)
	if r := e.Assessments[0].Literature[0]; r.Outcome != "unavailable" || len(r.Passages) != 0 || len(r.ClaimLinks) != 0 {
		t.Fatal("unknown age must not receive adult references")
	}
	e.Age = 34
	s.attachAssessmentEvidence(t.Context(), 1, e)
	if r := e.Assessments[0].Literature[0]; len(r.Passages) != 1 || r.Passages[0].Status != "active" || r.Passages[0].Version != "v1" {
		t.Fatal("eligible active reference missing before withdrawal")
	}
	e.HistoryRevision, e.ConfirmedRevision, e.Assessments[0].HistoryRevision = 2, 2, 2
	e.Summaries = []clinical.Summary{{Age: 34, HistoryRevision: 1}}
	for _, trial := range []struct {
		age, revision int
		status        string
	}{
		{34, 2, "active"}, {9, 2, "population not verified"}, {9, 1, "active"}, {34, 0, "population not verified"}, {34, 2, "active"},
	} {
		e.Age, e.Assessments[0].HistoryRevision = trial.age, trial.revision
		s.refreshEvidence(t.Context(), 1, e)
		saved := e.Assessments[0].Literature[0].Passages[0]
		if saved.Status != trial.status || saved.Text != p.Passages[0].Text {
			t.Fatalf("snapshot after refresh: %q, wanted %q", saved.Status, trial.status)
		}
	}
	// A beta 7 file has no manifest hash. Prove every original passage
	// field against the active library without rewriting the saved object.
	e.Age, e.Assessments[0].HistoryRevision = 34, 2
	snapshot := &e.Assessments[0].Literature[0].Passages[0]
	snapshot.ManifestHash = ""
	raw, err := json.Marshal(e.Assessments)
	if err != nil {
		t.Fatal(err)
	}
	s.refreshEvidence(t.Context(), 1, e)
	again, err := json.Marshal(e.Assessments)
	if err != nil || string(again) != string(raw) {
		t.Fatal("migration changed assessments")
	}
	snapshot.Publisher = "Fictional substitution"
	s.refreshEvidence(t.Context(), 1, e)
	if snapshot.Status != "unavailable" {
		t.Fatal("a changed legacy publisher retained active status")
	}
	activate("v1", "withdrawn")
	s.refreshEvidence(t.Context(), 1, e)
	if e.Assessments[0].Literature[0].Passages[0].Status != "withdrawn" {
		t.Fatal("historical withdrawal missing")
	}
	check(t, c.call("POST", "/api/evidence/search", object{"query": "training topic"}), 200, &r)
	if r.Outcome != "unavailable" {
		t.Fatal("withdrawn source returned to new search")
	}
	m := provider.Metadata{Usage: provider.Usage{Requests: 2, Reported: 1, Retries: 1, InputTokens: 10, OutputTokens: 5, DurationMS: 123}}
	s.recordModelUsage(t.Context(), 1, provider.Config{Kind: "openai", Model: "fixture"}, m, nil, nil)
	var metrics struct {
		Usage struct{ Operations, Requests, IncompleteUsageOperations int }
	}
	check(t, c.call("GET", "/api/qualification", nil), 200, &metrics)
	if metrics.Usage.Operations != 1 || metrics.Usage.Requests != 2 || metrics.Usage.IncompleteUsageOperations != 1 {
		t.Fatal("usage uncertainty was hidden")
	}
}

func TestScopedLibraryPostgres(t *testing.T) {
	s, _, owner, desk, doctor := clinic(t)
	p := evidence.Starter()
	p.ID = "local-training"
	p.Version = "one"
	p.Passages = p.Passages[:1]
	p.Passages[0].Topics = []string{"fictional cohort"}
	p.Passages[0].ConflictsWith = []string{"hidden-collection/version/hidden-id"}
	p.Access = &evidence.Access{Kind: "institutional", Audience: "clinic", Jurisdiction: "IN", Attribution: "Synthetic operator examples", Index: true, Display: true, Until: "2099-03-01"}
	hashes := map[string]string{}
	importPack := func() {
		raw, _ := json.Marshal(p)
		hashes[p.Version] = evidence.Hash(raw)
		t.Helper()
		check(t, owner.call("POST", "/api/evidence/packs", object{"pack": p, "rightsConfirmed": true}), 200, nil)
	}
	change := func(version, status string, want int) {
		t.Helper()
		check(t, owner.call("POST", "/api/evidence/collections/"+p.ID+"/"+version+"/status", object{"status": status, "reviewedHash": hashes[version], "reason": "Synthetic operator reviewed attribution and active license"}), want, nil)
	}
	query := object{"query": "fictional cohort"}
	search := func(c caller, want string) {
		t.Helper()
		var r evidence.Result
		check(t, c.call("POST", "/api/evidence/search", query), 200, &r)
		if want == "" {
			if len(r.Passages) > 0 {
				t.Fatal("disallowed source", r.Passages[0].ID)
			}
		} else if len(r.Passages) != 1 || r.Passages[0].Version != want || r.Passages[0].License == nil || r.Passages[0].ManifestHash == "" {
			t.Fatal("missing managed citation", want)
		}
	}
	version := func(c caller) string {
		t.Helper()
		var reply map[string]string
		check(t, c.call("GET", "/api/evidence/revision", nil), 200, &reply)
		if len(reply) != 2 || reply["corpusVersion"] == "" || reply["checked"] == "" {
			t.Fatalf("unexpected revision fields")
		}
		return reply["corpusVersion"]
	}
	check(t, desk.call("GET", "/api/evidence/revision", nil), 403, nil)
	initial, personal := version(doctor), version(owner)
	importPack()
	search(doctor, "")
	check(t, owner.call("POST", "/api/evidence/collections/local-training/one/status", object{"status": "active", "reason": "Missing reviewed hash"}), 409, nil)
	check(t, owner.call("GET", "/api/evidence/collections/local-training/one/review", nil), 200, nil)
	check(t, doctor.call("GET", "/api/evidence/collections/local-training/one/review", nil), 403, nil)
	change("one", "active", 200)
	if version(doctor) == initial || version(owner) != personal {
		t.Fatal("unexpected audience for activated collection")
	}
	search(doctor, "one")
	search(owner, "")
	checkBrowse := func(c caller, active bool) {
		t.Helper()
		var result evidence.Result
		check(t, c.call("POST", "/api/evidence/search", object{"mode": "browse", "query": "fictional cohort"}), 200, &result)
		if !active {
			if len(result.Passages) != 0 || len(result.Trace.Rank) != 0 || len(result.Conflicts) != 0 {
				t.Fatal("ineligible collection was indexed")
			}
			return
		}
		if len(result.Passages) != 1 || len(result.Trace.Rank) != 1 || len(result.Conflicts) != 1 || len(result.Passages[0].ConflictsWith) > 0 {
			t.Fatal("authorized conflict was lost or excluded reference exposed")
		}
	}
	checkBrowse(doctor, true)
	checkBrowse(owner, false)
	check(t, desk.call("POST", "/api/evidence/search", query), 403, nil)
	path := "/api/evidence/" + p.ID + "/one/" + p.Passages[0].ID
	check(t, owner.call("GET", path, nil), 404, nil)
	var opened evidence.Passage
	check(t, doctor.call("GET", path, nil), 200, &opened)
	if len(opened.ConflictsWith) > 0 {
		t.Fatal("opened passage identified a restricted counter-source")
	}
	p.Version = "two"
	p.Access.Supersedes = "one"
	importPack()
	search(doctor, "one")
	change("two", "active", 200)
	search(doctor, "two")
	change("one", "active", 200)
	search(doctor, "one")
	change("one", "withdrawn", 200)
	if version(doctor) != initial || version(owner) != personal {
		t.Fatal("withdrawal did not invalidate the clinic revision")
	}
	checkBrowse(doctor, false)
	change("one", "active", 400)
	check(t, doctor.call("GET", path, nil), 404, nil)
	search(doctor, "")
	p.Version = "expired"
	p.Access.Until = "2001-01-01"
	p.Access.Supersedes = ""
	importPack()
	change("expired", "active", 400)
	p.Version = "stale"
	p.Access.Until = "2099-01-01"
	p.Access.ReviewUntil = "2001-03-01"
	importPack()
	change("stale", "active", 400)
	// Simulate the first startup after an offline review deadline. Even if
	// the saved lifecycle was active, retrieval and direct reads must stop.
	if _, err := s.Store.DB.ExecContext(t.Context(), "UPDATE evidence_versions SET status='active' WHERE collection='local-training' AND version='stale'"); err != nil {
		t.Fatal(err)
	}
	search(doctor, "")
	checkBrowse(doctor, false)
	check(t, doctor.call("GET", "/api/evidence/local-training/stale/"+p.Passages[0].ID, nil), 404, nil)
	var inventory struct{ Collections []evidence.Collection }
	check(t, owner.call("GET", "/api/evidence", nil), 200, &inventory)
	blocked := false
	for _, item := range inventory.Collections {
		if item.ID == p.ID && item.Version == "stale" && item.Status == "active" {
			blocked = item.ReviewBlocked
		}
	}
	if !blocked {
		t.Fatal("review deadline hidden from collection manager")
	}
	snapshot := owner.call("GET", "/api/installation/operations", nil)
	check(t, snapshot, 200, nil)
	if !strings.Contains(snapshot.Body.String(), "1 overdue for review") || strings.Contains(snapshot.Body.String(), p.ID) {
		t.Fatal("incorrect or identifying review alert")
	}
	change("stale", "withdrawn", 200)
	p.Access.ReviewUntil = ""
	p.Version = "restricted"
	p.Access.Until = "2099-01-01"
	p.Access.Index = false
	importPack()
	change("restricted", "active", 400)
	search(doctor, "")
}
