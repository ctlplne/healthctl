package server

import (
	"io"
	"strings"
	"testing"
	"time"

	"github.com/ctlplne/healthctl/internal/buildinfo"
	"github.com/ctlplne/healthctl/internal/clinical"
)

func TestOperationsPostgres(t *testing.T) {
	s, db, owner, desk, doctor := clinic(t)
	s.Models.ConfigureRouting("blocked", "", "", "")
	s.CertificateExpiry = time.Now().Add(48 * time.Hour)
	path := "/api/installation/operations?download=1"
	for _, actor := range []caller{desk, doctor} {
		check(t, actor.call("GET", path, nil), 403, nil)
	}
	v := startVisit(t, desk, "Fictional Patient")
	if _, err := db.DB.Exec(`INSERT INTO model_jobs(owner_id,encounter_id,task,revision,status) VALUES (1,$1,'assessment',2,'queued')`, v.VisitID); err != nil {
		t.Fatal(err)
	}
	resp := owner.call("GET", path, nil)
	var got struct {
		AppVersion string
		Checks     []readinessCheck
		Queued     int
	}
	check(t, resp, 200, &got)
	if got.AppVersion != buildinfo.AppVersion() {
		t.Fatal("missing software version in the downloaded checks")
	}
	if got.Queued != 1 || !strings.Contains(resp.Header().Get("Content-Disposition"), "attachment") {
		t.Fatal(got.Queued)
	}
	states := map[string]string{}
	for _, c := range got.Checks {
		states[c.Area] = c.State
		if c.Area == "Clinical review" && (!strings.Contains(c.Evidence, clinical.ContentFingerprint()) || !strings.Contains(c.Evidence, clinical.PolicyVersion) || !strings.Contains(c.Evidence, "0 of 30 files reviewed")) {
			t.Fatalf("missing installed review scope: %s", c.Evidence)
		}
		if c.Action == "" || c.Owner == "" || c.Evidence == "" || c.Scope == "" {
			t.Fatal(c)
		}
	}
	if states["Routing"] != "blocked" || states["Resources"] != "observed" || states["TLS"] != "attention" || states["Clinical review"] != "blocked" || states["Deployment"] != "blocked" || states["Model tasks"] != "unqualified" {
		t.Fatal(states)
	}
	for _, x := range []string{v.VisitID, v.PatientID, v.Token, "Fictional Patient", "SYN-001", "synthetic-desk"} {
		if strings.Contains(resp.Body.String(), x) {
			t.Fatal("private data in operations")
		}
	}
}

func TestRouteRevocationPostgres(t *testing.T) {
	db, _, _ := testStore(t)
	s := newTestServer(db, io.Discard)
	c := caller{h: s.Handler()}
	c.signup(t)
	demo := clinical.ProviderRef{Kind: "demo", Model: "synthetic", Structured: "auto"}
	selectProvider(t, c, demo)
	var e clinical.Encounter
	check(t, c.call("POST", "/api/encounters", intake(demo, clinical.DemoConcern)), 200, &e)
	cloud := object{"provider": object{"kind": "openai", "model": "fictional"}}
	check(t, c.call("PUT", "/api/settings", cloud), 200, nil)
	s.Models.ConfigureRouting("blocked", "", "", "")
	for _, path := range []string{"/api/settings", "/api/settings/test"} {
		method := "PUT"
		if strings.HasSuffix(path, "/test") {
			method = "POST"
		}
		reply := c.call(method, path, cloud)
		check(t, reply, 400, nil)
		if !strings.Contains(reply.Body.String(), "site has not authorized") {
			t.Fatal("missing routing guidance")
		}
	}
	check(t, c.call("GET", "/api/encounters/"+e.ID, nil), 200, nil)
	check(t, c.call("GET", "/api/encounters/"+e.ID+"/export", nil), 200, nil)
	selectProvider(t, c, demo)
}

// A zero-dollar estimate, missing prices and an empty period have distinct
// meanings. An incomplete subtotal cannot establish the cost of a visit.
func TestOperationsPricingPostgres(t *testing.T) {
	_, db, owner, _, _ := clinic(t)
	const path = "/api/installation/operations?download=1"
	assertPrice := func(state string, n, priced, incomplete int64, subtotal *float64) {
		t.Helper()
		var result struct {
			Pricing struct {
				State                          string
				Operations, Priced, Incomplete int64
				SubtotalUSD                    *float64
			}
			UnknownCost int64
		}
		res := owner.call("GET", path, nil)
		check(t, res, 200, &result)
		p := result.Pricing
		if p.State != state || p.Operations != n || p.Priced != priced || p.Incomplete != incomplete || result.UnknownCost != incomplete ||
			(p.SubtotalUSD == nil) != (subtotal == nil) || (subtotal != nil && *p.SubtotalUSD != *subtotal) {
			t.Fatalf("pricing %v, want %s (operations=%d, priced=%d, incomplete=%d)", p, state, n, priced, incomplete)
		}
		if strings.Contains(res.Body.String(), "fictional-private") {
			t.Fatal("pricing exposed a destination or model")
		}
	}
	add := func(price any, complete bool, hours int) {
		t.Helper()
		_, err := db.DB.Exec(`INSERT INTO model_operations(owner_id,occurred_at,provider,model,returned_model,destination_hash,status,requests,retries,input_tokens,output_tokens,usage_complete,duration_ms,estimated_usd,task)
		 VALUES (1,now()-make_interval(hours=>$1),'compatible','fictional-private','fictional-private','fictional-private','success',1,0,2,3,$2,40,$3,'interview')`, hours, complete, price)
		if err != nil {
			t.Fatal(err)
		}
	}
	zero, partial := 0.0, 0.25
	add(40.0, true, 26)
	assertPrice("empty", 0, 0, 0, nil)
	add(nil, true, 1)
	assertPrice("unavailable", 1, 0, 1, nil)
	add(0.25, false, 1)
	assertPrice("partial", 2, 1, 2, &partial)
	if _, err := db.DB.Exec("UPDATE model_operations SET occurred_at=now()-interval '27 hours' WHERE owner_id=1"); err != nil {
		t.Fatal(err)
	}
	add(0.0, true, 1)
	assertPrice("estimated", 1, 1, 0, &zero)
	add(nil, false, 1)
	assertPrice("partial", 2, 1, 1, &zero)
}

func TestJobDemandPostgres(t *testing.T) {
	s, db, owner, _, _ := clinic(t)
	path := "/api/installation/operations?download=1"
	type report struct {
		Failed, Running, Queued, ExpiredJobs, UnleasedJobs, UnknownOutcomes, FutureJobs, OldestSeconds int
		Workers                                                                                        workerLoad
		Checks                                                                                         []readinessCheck
	}
	snapshot := func(phrase string) report {
		t.Helper()
		var data report
		resp := owner.call("GET", path, nil)
		check(t, resp, 200, &data)
		for _, forbidden := range []string{"private-example", "hidden-reason"} {
			if strings.Contains(resp.Body.String(), forbidden) {
				t.Fatal("raw job metadata disclosed")
			}
		}
		for _, c := range data.Checks {
			if c.Area == "Job queue" && c.State == "attention" && strings.Contains(c.Action, phrase) {
				return data
			}
		}
		t.Fatalf("missing queue action %q", phrase)
		return data
	}
	// This test server starts with no background worker. A job that clocks
	// in after the snapshot must not turn the age into a negative duration.
	if _, err := db.DB.Exec(`INSERT INTO model_jobs(owner_id,encounter_id,task,revision,status,created_at)
	VALUES(1,'private-example','interview',1,'queued',now()+interval '1 hour')`); err != nil {
		t.Fatal(err)
	}
	r := snapshot("clock")
	if r.FutureJobs != 1 || r.OldestSeconds != 0 || r.Queued != 1 {
		t.Fatal("incorrect clock or queue state")
	}
	if _, err := db.DB.Exec(`UPDATE model_jobs SET created_at=now()-interval '1 minute'`); err != nil {
		t.Fatal(err)
	}
	r = snapshot("No background workers")
	if r.OldestSeconds < 60 || r.Workers.Capacity != 0 {
		t.Fatal("no active workers should be reported")
	}
	if _, err := db.DB.Exec(`INSERT INTO model_jobs(owner_id,encounter_id,task,revision,status,error,lease_until,finished_at) VALUES
	(1,'private-example-a','interview',1,'running','',now()-interval '2 minutes',NULL),
	(1,'private-example-b','interview',1,'running','',NULL,NULL),
	(1,'private-example-c','interview',1,'running','',now()+interval '2 minutes',NULL),
	(1,'private-example-d','interview',1,'failed','outcome_unknown',NULL,now()),
	(1,'private-example-e','interview',1,'failed','hidden-reason',NULL,now()),
	(1,'private-example-f','interview',1,'failed','outcome_unknown',NULL,now()-interval '25 hours')`); err != nil {
		t.Fatal(err)
	}
	r = snapshot("Never resubmit automatically")
	if r.FutureJobs != 0 || r.Failed != 2 || r.UnknownOutcomes != 1 || r.Running != 3 || r.ExpiredJobs != 1 || r.UnleasedJobs != 1 || r.Workers.Busy != 0 {
		t.Fatal("incorrect interruption counts")
	}
	if s.jobRunner().load() != (workerLoad{}) {
		t.Fatal("checking operations must not dispatch queued work")
	}
}
