package server

import (
	"io"
	"reflect"
	"strings"
	"testing"

	"github.com/ctlplne/healthctl/internal/clinical"
	"github.com/ctlplne/healthctl/internal/interchange"
	"github.com/ctlplne/healthctl/internal/store"
)

// Earlier packages treated the two environment settings as sufficient.
// Neither a new request nor a historical permission is a specialist approval.
func TestSpecialistScopePostgres(t *testing.T) {
	s, db, owner, desk, _ := clinic(t)
	s.Scope = clinical.ScopeSettings{Children: true, Pregnancy: true}
	demo := clinical.ProviderRef{Kind: "demo", Model: "synthetic", Structured: "auto"}
	checkHistory := func(label string, e *clinical.Encounter) {
		t.Helper()
		if e.State != clinical.StateUnsupported || e.ScopeReason == "" || e.Pending != "" || e.Question != "" || len(e.Pathways) != 0 || e.Completeness != nil {
			t.Errorf("%s not limited to history: state=%q pending=%q paths=%d", label, e.State, e.Pending, len(e.Pathways))
		}
	}
	for _, tc := range []struct {
		name     string
		age      int
		pregnant bool
	}{
		{"child", 8, false}, {"pregnancy", 34, true}, {"both", 16, true},
	} {
		body := intake(demo, clinical.DemoConcern)
		body["age"], body["pregnancyRelated"] = tc.age, tc.pregnant
		var e clinical.Encounter
		check(t, owner.call("POST", "/api/encounters", body), 200, &e)
		checkHistory(tc.name+" personal", &e)
		user := openVisit(t, s.Handler(), startVisit(t, desk, "Fictional "+tc.name).Token, nil)
		v := agreedIntake(t, user)
		v["age"], v["pregnancyRelated"], v["urgentNow"] = tc.age, tc.pregnant, true
		var visit clinical.Encounter
		check(t, user.call("POST", "/api/visit/start", v), 200, &visit)
		checkHistory(tc.name+" clinic", &visit)
		if len(visit.Warnings) == 0 || !visit.Warnings[0].Active {
			t.Fatal("history-only lost an emergency answer")
		}
		check(t, user.call("GET", "/api/encounters/"+visit.ID+"/export", nil), 403, nil)
	}
	// Store an encrypted pre-upgrade payload with its original settings.
	seed := func(age int, prior bool) *clinical.Encounter {
		t.Helper()
		e, err := clinical.New(token(16), clinical.Intake{Age: age, Concern: clinical.DemoConcern, NoticeVersion: clinical.NoticeVersion, Scope: s.Scope}, demo, "")
		if err != nil {
			t.Fatal(err)
		}
		if prior {
			e.State, e.Pending = clinical.StateAssessmentReady, ""
			e.ConfirmedRevision = e.HistoryRevision
			e.Assessments = []clinical.Assessment{{HistoryRevision: e.HistoryRevision, Version: 1}}
			e.Warnings = []clinical.Warning{{ID: "legacy", Message: "Earlier fictional message", Active: true}}
		}
		digest, err := db.Digest(e.ID)
		if err != nil {
			t.Fatal(err)
		}
		if _, fresh, err := db.Create(t.Context(), 1, e, token(12), digest, demo); err != nil || !fresh {
			t.Fatal("create old payload", err)
		}
		return e
	}
	prior := seed(12, true)
	var got clinical.Encounter
	path := "/api/encounters/" + prior.ID
	check(t, owner.call("GET", path, nil), 200, &got)
	checkHistory("former assessment", &got)
	if got.Scope != prior.Scope || got.Revision != prior.Revision || got.ConfirmedRevision != prior.ConfirmedRevision || !reflect.DeepEqual(got.Warnings, prior.Warnings) || len(got.Assessments) != 1 {
		t.Fatal("earlier provenance changed")
	}
	var report clinical.Report
	check(t, owner.call("GET", path+"/export", nil), 200, &report)
	if report.CurrentAssessmentVersion != 0 || len(report.OutdatedAssessmentVersions) != 1 || report.ScopeReason == "" || len(report.Warnings) != 1 || len(report.Assessments) != 1 {
		t.Error("export omitted history or still promotes earlier topics")
	}
	if b := interchange.FromEncounter(&got); b.Assessment != nil || b.ScopeReason == "" || len(b.Warnings) != 1 {
		t.Error("brief still offers an unapproved result")
	}
	pending := seed(9, false)
	if pending.Pending != "interview" {
		t.Fatal("fixture missing pending work")
	}
	restored, err := db.Get(t.Context(), 1, pending.ID)
	if err != nil {
		t.Fatal(err)
	}
	checkHistory("former request", restored)
	if _, err := restored.ModelInput("interview"); err == nil {
		t.Error("old interview dispatchable")
	}
	if _, err := db.DB.ExecContext(t.Context(), "INSERT INTO model_jobs(owner_id,encounter_id,task,revision,status) VALUES(1,$1,'interview',$2,'queued')", pending.ID, pending.Revision); err != nil {
		t.Fatal(err)
	}
	job, ok, err := s.claim(t.Context())
	if err != nil || !ok || job.encounterID != pending.ID {
		t.Fatal("expected an interrupted job", err)
	}
	s.beforeModel = func(*clinical.Encounter) { t.Fatal("restricted record dispatched") }
	if _, err := s.runJob(t.Context(), job); err != store.ErrConflict {
		t.Fatal("expected worker to skip old job", err)
	}
	s.beforeModel = nil
	if st := jobStatus(t, s, pending.ID); len(st) != 1 || st[0] != "superseded" {
		t.Fatal("unexpected job outcome", st)
	}
	adult := seed(32, false)
	command(t, owner, adult, object{"action": "correct_intake", "age": 10, "pregnancyRelated": false})
	checkHistory("adult corrected to child", adult)
	command(t, owner, adult, object{"action": "correct_intake", "age": 34, "pregnancyRelated": true})
	checkHistory("pregnancy correction", adult)
	command(t, owner, adult, object{"action": "correct_intake", "age": 34, "pregnancyRelated": false})
	if adult.ScopeReason != "" || adult.State == clinical.StateUnsupported {
		t.Error("valid adult correction did not reopen general history")
	}
	var ops struct{ Checks []readinessCheck }
	check(t, owner.call("GET", "/api/installation/operations", nil), 200, &ops)
	for _, name := range []string{"Child interviews", "Pregnancy-related interviews"} {
		seen := false
		for _, row := range ops.Checks {
			if row.Area == name && row.State == "blocked" && strings.Contains(row.Evidence, "requested") {
				seen = true
			}
		}
		if !seen {
			t.Error("missing separate operator limitation", name)
		}
	}
}

func TestRollbackScopePostgres(t *testing.T) {
	ctx := t.Context()
	db, dsn, key := testStore(t)
	s := newTestServer(db, io.Discard)
	owner := caller{h: s.Handler()}
	owner.signup(t)
	demo := clinical.ProviderRef{Kind: "demo", Model: "synthetic", Structured: "auto"}
	selectProvider(t, owner, demo)
	scan := func(ok bool) {
		t.Helper()
		err := store.CheckRollbackScope(ctx, dsn, key)
		if (err == nil) != ok {
			t.Fatalf("expected clearance %v, got %v", ok, err)
		}
	}
	if store.CheckRollbackScope(ctx, dsn, make([]byte, 32)) == nil {
		t.Fatal("wrong key accepted on empty database")
	}
	scan(true)
	insert := func(scope clinical.ScopeSettings) string {
		t.Helper()
		e, err := clinical.New(token(16), clinical.Intake{Age: 32, Concern: clinical.DemoConcern, NoticeVersion: clinical.NoticeVersion, Scope: scope}, demo, "")
		if err != nil {
			t.Fatal(err)
		}
		digest, err := db.Digest(e.ID)
		if err != nil {
			t.Fatal(err)
		}
		if _, fresh, err := db.Create(ctx, 1, e, token(12), digest, demo); err != nil || !fresh {
			t.Fatal("seed", err)
		}
		return e.ID
	}
	id := insert(clinical.ScopeSettings{})
	if _, err := db.DB.Exec("DELETE FROM schema_migrations WHERE name >= 'migrations/039'"); err != nil {
		t.Fatal(err)
	}
	scan(true)
	var changed bool
	if err := db.DB.QueryRow("SELECT EXISTS(SELECT 1 FROM schema_migrations WHERE name >= 'migrations/039')").Scan(&changed); err != nil || changed {
		t.Fatal("migrated the earlier database", err)
	}
	for _, scope := range []clinical.ScopeSettings{{Children: true}, {Pregnancy: true}} {
		old := insert(scope)
		scan(false)
		if _, err := db.DB.Exec("DELETE FROM encounters WHERE id=$1", old); err != nil {
			t.Fatal(err)
		}
		scan(true)
	}
	if _, err := db.DB.Exec("UPDATE encounters SET payload=substr(payload,2) WHERE id=$1", id); err != nil {
		t.Fatal(err)
	}
	scan(false)
}
