package server

import (
	"encoding/json"
	"github.com/ctlplne/healthctl/internal/evidence"
	"strconv"
	"strings"
	"testing"
)

func TestDelegationPostgres(t *testing.T) {
	s, db, owner, desk, doctor := clinic(t)
	const accounts = "/api/clinic/accounts"
	const audit = "/api/clinic/audit"
	const ops = "/api/installation/operations"
	const queue = "/api/clinic/collections"
	create := func(c caller, role string, want int) {
		t.Helper()
		check(t, c.call("POST", accounts, object{"role": role, "username": "synthetic-" + role, "password": staffPassword, "displayName": "Synthetic " + role}), want, nil)
	}
	add := func(role string) caller {
		t.Helper()
		create(owner, role, 200)
		return signIn(t, owner.h, "synthetic-"+role, staffPassword, role)
	}
	op, review, lead := add(roleOperator), add(roleAuditor), add(roleLead)
	id := func(name string) string {
		t.Helper()
		var i int
		if err := db.DB.QueryRow("SELECT id FROM clinic_accounts WHERE username=$1", "synthetic-"+name).Scan(&i); err != nil {
			t.Fatal(err)
		}
		return accounts + "/" + strconv.Itoa(i)
	}
	v := startVisit(t, desk, "Synthetic restricted visit")
	for _, c := range []caller{op, review, lead} {
		for _, path := range []string{"/api/settings", "/api/encounters", "/api/clinic/day", "/api/clinic/patients", "/api/clinic/visits/" + v.VisitID + "/measurements", "/api/evidence", "/api/diary", "/api/clinic/roster"} {
			check(t, c.call("GET", path, nil), 403, nil)
		}
		check(t, c.call("POST", "/api/evidence/packs", object{}), 403, nil)
	}
	for _, c := range []caller{desk, doctor, review, lead} {
		check(t, c.call("GET", ops, nil), 403, nil)
		check(t, c.call("GET", accounts, nil), 403, nil)
	}
	for _, c := range []caller{desk, doctor, op, lead} {
		check(t, c.call("GET", audit+"/export", nil), 403, nil)
		check(t, c.call("GET", audit, nil), 403, nil)
	}
	for _, c := range []caller{desk, doctor, op, review} {
		check(t, c.call("GET", queue, nil), 403, nil)
	}
	check(t, op.call("GET", ops, nil), 200, nil)
	for _, role := range []string{roleOperator, roleAuditor, roleClinician, roleLead} {
		create(op, role, 403)
	}
	for _, name := range []string{"doctor", roleOperator, roleLead, roleAuditor} {
		check(t, op.call("DELETE", id(name), nil), 404, nil)
	}
	create(op, roleVitals, 200)
	create(op, roleStaff, 200)
	var list struct{ Accounts []struct{ Role string } }
	check(t, op.call("GET", accounts, nil), 200, &list)
	if len(list.Accounts) != 3 {
		t.Fatal("wrong roster scope", list)
	}
	for _, a := range list.Accounts {
		if a.Role != roleStaff && a.Role != roleVitals {
			t.Fatal("protected role", a)
		}
	}
	patient := openVisit(t, owner.h, v.Token, nil)
	replaced := startVisit(t, desk, "Synthetic second visit")
	var fresh visitLink
	check(t, owner.call("POST", "/api/clinic/visits/"+replaced.VisitID+"/link", nil), 200, &fresh)
	check(t, op.call("DELETE", id("desk"), nil), 200, nil)
	check(t, patient.call("GET", "/api/visit", nil), 401, nil)
	anon := caller{h: owner.h}
	check(t, anon.call("POST", "/api/visit/open", object{"token": v.Token}), 401, nil)
	openVisit(t, owner.h, fresh.Token, nil)
	check(t, desk.call("GET", "/api/clinic/day", nil), 401, nil)
	check(t, doctor.call("GET", "/api/clinic/day", nil), 200, nil)
	var hash string
	stage := func(id, scope, version, prior string) string {
		t.Helper()
		p := evidence.Starter()
		p.ID, p.Version = id, version
		p.Passages = p.Passages[:1]
		p.Access = &evidence.Access{Kind: "licensed", Audience: scope, Jurisdiction: "IN", Attribution: "Synthetic test", Index: true, Display: true, Until: "2099-03-01", Supersedes: prior}
		raw, _ := json.Marshal(p)
		hash = evidence.Hash(raw)
		check(t, owner.call("POST", "/api/evidence/packs", object{"pack": p, "rightsConfirmed": true}), 200, nil)
		return "/api/evidence/collections/" + id + "/" + version
	}
	change := func(c caller, path, status, reviewed string, want int) {
		t.Helper()
		check(t, c.call("POST", path+"/status", object{"status": status, "reason": "Fictional review", "reviewedHash": reviewed}), want, nil)
	}
	private := stage("home-test", "personal", "one", "")
	check(t, lead.call("GET", private+"/review", nil), 404, nil)
	change(lead, private, "active", hash, 409)
	change(owner, private, "active", hash, 200)
	mixed := stage("home-test", "clinic", "two", "one")
	change(lead, mixed, "active", hash, 409)
	site := stage("clinic-test", "clinic", "one", "")
	var q struct{ Collections []evidence.Collection }
	check(t, lead.call("GET", queue, nil), 200, &q)
	if len(q.Collections) != 2 {
		t.Fatal("expected two clinic packs", len(q.Collections))
	}
	for _, row := range q.Collections {
		if row.Access == nil || row.Access.Audience != "clinic" || row.Reason != "" {
			t.Fatal("leaked personal data")
		}
	}
	check(t, lead.call("GET", site+"/review", nil), 200, nil)
	change(lead, site, "active", "different", 409)
	change(lead, site, "active", hash, 200)
	change(lead, site, "withdrawn", hash, 200)
	change(lead, site, "active", hash, 409)
	check(t, review.call("GET", audit, nil), 200, nil)
	check(t, review.call("POST", audit+"/verify", object{}), 200, nil)
	export := review.call("GET", audit+"/export", nil)
	check(t, export, 200, nil)
	for _, term := range []string{"collection_activated", "collection_withdrawn", roleOperator, roleAuditor, roleLead} {
		if !strings.Contains(export.Body.String(), term) {
			t.Fatalf("missing %s", term)
		}
	}
	if strings.Contains(export.Body.String(), "Synthetic restricted visit") {
		t.Fatal("visit leaked into export")
	}
	s.ReviewPending.Store(true)
	check(t, op.call("GET", ops, nil), 403, nil)
	s.ReviewPending.Store(false)
	for name, c := range map[string]caller{roleAuditor: review, roleOperator: op, roleLead: lead} {
		check(t, owner.call("DELETE", id(name), nil), 200, nil)
		check(t, c.call("GET", ops, nil), 401, nil)
	}
}
