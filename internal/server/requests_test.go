package server

import (
	"strings"
	"testing"
)

func TestServiceRequestsPostgres(t *testing.T) {
	s, db, owner, desk, doctor := clinic(t)
	link := startVisit(t, desk, "Synthetic Person")
	user := openVisit(t, s.Handler(), link.Token, nil)
	other := openVisit(t, s.Handler(), startVisit(t, desk, "Second Synthetic").Token, nil)
	const queue = "/api/installation/requests"
	const submit = "/api/visit/request"
	request := object{"category": "deletion", "receipt": token(12)}
	for _, actor := range []caller{desk, doctor, user, other} {
		check(t, actor.call("GET", queue, nil), 403, nil)
		check(t, actor.call("POST", queue+"/new", request), 403, nil)
	}
	check(t, doctor.call("POST", submit, request), 403, nil)
	check(t, owner.call("POST", submit, request), 403, nil)
	check(t, owner.call("PUT", queue, object{"mailbox": "Name <private@example.test>"}), 400, nil)
	contact := object{"mailbox": "office@example.test", "revision": 0}
	check(t, owner.call("PUT", queue, contact), 200, nil)
	check(t, owner.call("PUT", queue, contact), 409, nil)
	var info struct{ PrivacyContact string }
	check(t, user.call("GET", "/api/visit", nil), 200, &info)
	if info.PrivacyContact != "office@example.test" {
		t.Fatal("contact unavailable")
	}
	check(t, user.call("POST", submit, object{"category": "deletion", "receipt": token(12), "text": "private"}), 400, nil)
	var a, b, c struct{ Receipt, State string }
	check(t, user.call("POST", submit, request), 200, &a)
	check(t, user.call("POST", submit, object{"category": "deletion", "receipt": token(12)}), 200, &b)
	check(t, other.call("POST", submit, request), 200, &c)
	if a.State != "received" || a.Receipt == "" || a != b || a == c {
		t.Fatal("scope or deduplication")
	}
	var register struct{ Requests []serviceRequest }
	response := owner.call("GET", queue, nil)
	check(t, response, 200, &register)
	if len(register.Requests) != 2 {
		t.Fatal(register.Requests)
	}
	for _, value := range []string{"Synthetic Person", link.VisitID, link.Token, link.PatientID, "SYN-001"} {
		if strings.Contains(response.Body.String(), value) {
			t.Fatal("record in request register")
		}
	}
	move := func(id string, rev int, next string, code int) {
		check(t, owner.call("POST", queue, object{"receipt": id, "revision": rev, "next": next, "confirm": true}), code, nil)
	}
	move(a.Receipt, 1, "completed", 400)
	move(a.Receipt, 1, "verified", 200)
	move(a.Receipt, 1, "verified", 409)
	move(a.Receipt, 2, "reviewed", 200)
	move(a.Receipt, 3, "completed", 200)
	check(t, user.call("POST", submit, request), 200, &b)
	if b.State != "completed" || b.Receipt != a.Receipt {
		t.Fatal("duplicate after closure")
	}
	check(t, user.call("GET", "/api/visit", nil), 200, nil)
	check(t, owner.call("POST", queue+"/new", object{"category": "incident", "receipt": token(12)}), 200, &a)
	move(a.Receipt, 1, "verified", 400)
	move(a.Receipt, 1, "contained", 200)
	move(a.Receipt, 2, "reviewed", 200)
	move(a.Receipt, 3, "closed", 200)
	if _, err := db.DB.Exec("UPDATE service_requests SET updated_at=now()-interval '31 days' WHERE state IN ('completed','closed')"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SweepRetention(t.Context()); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := db.DB.QueryRow("SELECT count(*) FROM service_requests").Scan(&count); err != nil || count != 1 {
		t.Fatal("closed ticket retention", count, err)
	}
	check(t, owner.call("GET", queue, nil), 200, &register)
	if len(register.Requests) != 1 || register.Requests[0].Receipt != c.Receipt {
		t.Fatal("retention failure")
	}
}
