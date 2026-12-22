package server

import (
	"strings"
	"testing"

	"github.com/ctlplne/healthctl/internal/clinical"
)

func TestEmergencyPostgres(t *testing.T) {
	s, db, owner, desk, doctor := clinic(t)
	v := startVisit(t, desk, "Fictional emergency")
	user := openVisit(t, s.Handler(), v.Token, nil)
	var e clinical.Encounter
	check(t, user.call("POST", "/api/visit/start", agreedIntake(t, user)), 200, &e)
	add := func(role string) (caller, int) {
		name := "synthetic-cover-" + role
		check(t, owner.call("POST", "/api/clinic/accounts", object{"role": role, "username": name, "password": staffPassword, "displayName": "Cover " + role}), 200, nil)
		var id int
		if err := db.DB.QueryRow("SELECT id FROM clinic_accounts WHERE username=$1", name).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return signIn(t, owner.h, name, staffPassword, role), id
	}
	cover, recipient := add(roleClinician)
	auditor, other := add(roleAuditor)
	const path = "/api/clinic/emergency"
	payload := object{"action": "grant", "confirm": true, "visit": v.VisitID, "recipient": recipient, "reason": "urgent_cover"}
	for _, c := range []caller{user, desk, doctor, cover, auditor} {
		check(t, c.call("POST", path, payload), 403, nil)
	}
	check(t, owner.call("POST", path, payload), 409, nil)
	command(t, user, &e, object{"action": "review"})
	command(t, user, &e, object{"action": "confirm"})
	payload["recipient"] = other
	check(t, owner.call("POST", path, payload), 404, nil)
	payload["recipient"] = recipient
	grant := func() string {
		t.Helper()
		var g struct{ ID string }
		check(t, owner.call("POST", path, payload), 200, &g)
		if g.ID == "" {
			t.Fatal("no grant")
		}
		return g.ID
	}
	id := grant()
	check(t, owner.call("POST", path, payload), 409, nil)
	action := func(c caller, op, id string, want int) string {
		t.Helper()
		r := c.call("POST", path, object{"id": id, "action": op, "confirm": true, "decision": "accepted"})
		check(t, r, want, nil)
		return r.Body.String()
	}
	for _, c := range []caller{owner, auditor} {
		action(c, "read", id, 403)
	}
	action(doctor, "read", id, 404)
	action(auditor, "review", id, 404)
	for _, c := range []caller{owner, cover, auditor, doctor} {
		r := c.call("GET", path, nil)
		check(t, r, 200, nil)
		if strings.Contains(r.Body.String(), "Fictional emergency") || strings.Contains(r.Body.String(), id) == (c.cookie.Value == doctor.cookie.Value) {
			t.Fatal("grant visibility", r.Body.String())
		}
	}
	visit := "/api/encounters/" + e.ID
	for _, ep := range []string{"", "/brief", "/report", "/export", "/drafts"} {
		check(t, cover.call("GET", visit+ep, nil), 404, nil)
	}
	body := action(cover, "read", id, 200)
	if !strings.Contains(body, "Fictional emergency") || !strings.Contains(body, e.Concern) || strings.Contains(body, "assessment") || strings.Contains(body, "documents") {
		t.Fatal("unexpected disclosure", body)
	}
	action(cover, "read", id, 404)
	action(owner, "review", id, 403)
	action(auditor, "review", id, 200)
	action(auditor, "review", id, 404)
	check(t, cover.call("GET", visit, nil), 404, nil)
	id = grant()
	action(owner, "revoke", id, 200)
	action(cover, "read", id, 404)
	id = grant()
	if _, err := db.DB.Exec("UPDATE emergency_access SET expires_at=now() WHERE id=$1", id); err != nil {
		t.Fatal(err)
	}
	action(cover, "read", id, 404)
	id = grant()
	owner = switchAwayAndBack(t, owner)
	if code := cover.call("POST", path, object{"id": id, "action": "read", "confirm": true}).Code; code != 404 {
		t.Fatal("cover access remained usable after profile switch", code)
	}
	id = grant()
	check(t, owner.call("POST", "/api/logout", nil), 200, nil)
	action(cover, "read", id, 404)
	owner.login(t)
	id = grant()
	// Two replicas competing for the same grant must return one summary.
	second := newTestServer(db, s.Logger.Writer())
	second.ClinicMode = true
	parallel := cover
	parallel.h = second.Handler()
	results := make(chan int, 2)
	for _, reader := range []caller{parallel, cover} {
		go func(c caller, key string) {
			results <- c.call("POST", path, object{"id": key, "action": "read", "confirm": true}).Code
		}(reader, id)
	}
	status := map[int]int{}
	for range 2 {
		status[<-results]++
	}
	if status[200] != 1 || status[404] != 1 {
		t.Fatal(status)
	}
	id = grant()
	for _, a := range e.Answers {
		if a.Kind == "concern" && a.Active {
			command(t, user, &e, object{"action": "correct_answer", "answerId": a.ID, "text": "This was my father's complaint."})
			break
		}
	}
	action(cover, "read", id, 404)
	var n int
	if err := db.DB.QueryRow("SELECT count(*) FROM audit_chain WHERE category='emergency_read'").Scan(&n); err != nil || n != 2 {
		t.Fatal(n, err)
	}
}
