package server

import (
	"strings"
	"testing"

	"github.com/ctlplne/healthctl/internal/clinical"
)

func TestAnswerCheckPostgres(t *testing.T) {
	s, db, owner, desk, doctor := clinic(t)
	link := startVisit(t, desk, "Fictional Answer Review")
	user := openVisit(t, s.Handler(), link.Token, nil)
	var e clinical.Encounter
	check(t, user.call("POST", "/api/visit/start", agreedIntake(t, user)), 200, &e)
	path := "/api/encounters/" + e.ID + "/answer-check"
	type state struct {
		Status, Version, AnswerID, UpdatedAt string
		Revision                             int
	}
	read := func(c caller) state {
		t.Helper()
		var v state
		res := c.call("GET", path, nil)
		check(t, res, 200, &v)
		if strings.Contains(res.Body.String(), e.Concern) || strings.Contains(res.Body.String(), link.Token) {
			t.Fatal("check copied a source or credential")
		}
		return v
	}
	for _, c := range []caller{owner, desk} {
		for _, method := range []string{"GET", "POST"} {
			if res := c.call(method, path, object{}); res.Code != 403 && res.Code != 404 {
				t.Fatal("unexpected access to review", res.Code)
			}
		}
	}
	if read(doctor).Status != "unavailable" {
		t.Fatal("unconfirmed record available")
	}
	command(t, user, &e, object{"action": "review"})
	command(t, user, &e, object{"action": "confirm"})
	first := read(doctor)
	if first.Version == "" || first.Revision != e.Revision || first.Status != "none" {
		t.Fatal("missing confirmed history revision")
	}
	ask := func(v state) object {
		return object{"id": token(16), "revision": v.Revision, "version": v.Version, "action": "request", "answerId": e.Answers[0].ID, "approved": true}
	}
	change := func(c caller, v state, action string) state {
		t.Helper()
		var out state
		body := object{"id": token(16), "revision": v.Revision, "version": v.Version, "action": action, "answerId": v.AnswerID, "approved": true}
		check(t, c.call("POST", path, body), 200, &out)
		return out
	}
	for _, pair := range []struct {
		key   string
		value any
	}{{"approved", false}, {"note", "Unpermitted note"}, {"action", "other"}} {
		bad := ask(first)
		bad[pair.key] = pair.value
		check(t, doctor.call("POST", path, bad), 400, nil)
	}
	invalid := ask(first)
	invalid["answerId"] = "other"
	check(t, doctor.call("POST", path, invalid), 409, nil)
	check(t, user.call("POST", path, ask(first)), 403, nil)
	receipt := ask(first)
	check(t, doctor.call("POST", path, receipt), 200, nil)
	check(t, doctor.call("POST", path, receipt), 200, nil)
	check(t, doctor.call("POST", path, ask(first)), 409, nil)
	pending := read(user)
	if pending.AnswerID != e.Answers[0].ID || pending.Status != "requested" || pending.UpdatedAt == "" {
		t.Fatal("missing question")
	}
	var count int
	if err := db.DB.QueryRow("SELECT count(*) FROM audit_events WHERE encounter_id=$1 AND event='answer_check_requested'", e.ID).Scan(&count); err != nil || count != 1 {
		t.Fatalf("missing or duplicate request audit: %v %d", err, count)
	}
	check(t, doctor.call("POST", path, object{"id": token(12), "revision": pending.Revision, "version": pending.Version, "action": "unchanged", "answerId": pending.AnswerID, "approved": true}), 403, nil)
	if changed := change(user, pending, "discuss"); changed.Status != "discuss" || read(doctor).Status != "discuss" {
		t.Fatal("lost discussion request")
	}
	check(t, doctor.call("POST", path, receipt), 409, nil)
	check(t, doctor.call("POST", path, ask(read(doctor))), 200, nil)
	if change(user, read(user), "unchanged").Status != "unchanged" {
		t.Fatal("lost reply")
	}
	after, err := db.Get(t.Context(), 1, e.ID)
	if err != nil || after.Revision != e.Revision || after.ConfirmedRevision != e.ConfirmedRevision || after.Concern != e.Concern || len(after.Answers) != len(e.Answers) {
		t.Fatal("review modified history", err)
	}
	check(t, doctor.call("POST", path, ask(read(doctor))), 200, nil)
	if change(doctor, read(doctor), "withdrawn").Status != "withdrawn" || read(user).Status != "withdrawn" {
		t.Fatal("withdrawal missing")
	}
	prior := read(doctor)
	check(t, doctor.call("POST", path, ask(prior)), 200, nil)
	assignment := assignmentOnDay(t, owner, link.VisitID)
	assignPath := "/api/clinic/visits/" + link.VisitID + "/assignment"
	check(t, owner.call("PUT", assignPath, object{"clinicianId": 0, "assignmentVersion": assignment.AssignmentVersion}), 200, nil)
	check(t, doctor.call("GET", path, nil), 404, nil)
	if read(user).Status != "unavailable" {
		t.Fatal("unassigned check retained")
	}
	check(t, owner.call("PUT", assignPath, object{"clinicianId": assignment.ClinicianID, "assignmentVersion": assignmentOnDay(t, owner, link.VisitID).AssignmentVersion}), 200, nil)
	if read(user).Status != "none" {
		t.Fatal("old request reopened")
	}
	check(t, doctor.call("POST", path, ask(first)), 409, nil)
	check(t, doctor.call("POST", path, ask(read(doctor))), 200, nil)
	other := openVisit(t, s.Handler(), startVisit(t, desk, "Fictional Second").Token, nil)
	check(t, other.call("GET", path, nil), 404, nil)
	command(t, user, &e, object{"action": "correct_answer", "answerId": e.Answers[0].ID, "text": "It was my father who was sneezing."})
	if read(doctor).Status != "unavailable" {
		t.Fatal("stale review after correction")
	}
	if err = db.DB.QueryRow("SELECT count(*) FROM visit_answer_checks WHERE encounter_id=$1", e.ID).Scan(&count); err != nil || count != 0 {
		t.Fatal("expired reference retained", err)
	}
	command(t, user, &e, object{"action": "review"})
	command(t, user, &e, object{"action": "confirm"})
	fresh := ask(read(doctor))
	for _, a := range e.Answers {
		if a.Active && !a.SourceOutdated && a.Kind == "concern" {
			fresh["answerId"] = a.ID
		}
	}
	check(t, doctor.call("POST", path, fresh), 200, nil)
	check(t, desk.call("DELETE", "/api/clinic/visits/"+link.VisitID+"/link", nil), 200, nil)
	check(t, user.call("GET", path, nil), 401, nil)
	if read(doctor).Status != "unavailable" {
		t.Fatal("revoked link retained request")
	}
	if err = db.DB.QueryRow("SELECT count(*) FROM visit_answer_checks WHERE encounter_id=$1", e.ID).Scan(&count); err != nil || count != 0 {
		t.Fatal("revoked reference retained", err)
	}
}

func TestAnswerCheckRecoveryPostgres(t *testing.T) {
	s, db, _, desk, doctor := clinic(t)
	link := startVisit(t, desk, "Synthetic concurrency")
	visitor := openVisit(t, s.Handler(), link.Token, nil)
	var e clinical.Encounter
	check(t, visitor.call("POST", "/api/visit/start", agreedIntake(t, visitor)), 200, &e)
	command(t, visitor, &e, object{"action": "review"})
	command(t, visitor, &e, object{"action": "confirm"})
	path := "/api/encounters/" + e.ID + "/answer-check"
	read := func(who caller) checkState {
		t.Helper()
		var st checkState
		check(t, who.call("GET", path, nil), 200, &st)
		return st
	}
	body := func(st checkState, action string) object {
		return object{"id": token(16), "revision": st.Revision, "version": st.Version, "action": action, "approved": true, "answerId": e.Answers[0].ID}
	}
	before := read(doctor)
	proposed := body(before, "request")
	other := signIn(t, s.Handler(), "synthetic-doctor", clinicianPassword, "clinician")
	check(t, other.call("POST", path, proposed), 409, nil)
	run := func(sql string, args ...any) {
		t.Helper()
		if _, err := db.DB.Exec(sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	// A failed audit must roll the request back as well.
	run("ALTER TABLE audit_events ADD CONSTRAINT block_review CHECK (event<>'answer_check_requested')")
	check(t, doctor.call("POST", path, proposed), 500, nil)
	if read(doctor) != before {
		t.Fatal("unaudited request survived")
	}
	run("ALTER TABLE audit_events DROP CONSTRAINT block_review")
	check(t, doctor.call("POST", path, proposed), 200, nil)
	pending := read(visitor)
	results := make(chan int, 2)
	for _, action := range []string{"unchanged", "discuss"} {
		reply := body(pending, action)
		go func() { results <- visitor.call("POST", path, reply).Code }()
	}
	a, b := <-results, <-results
	if !(a == 200 && b == 409 || b == 200 && a == 409) {
		t.Fatalf("competing replies got %d and %d", a, b)
	}
	var n int
	if err := db.DB.QueryRow("SELECT count(*) FROM audit_events WHERE encounter_id=$1 AND event='answer_check_replied'", e.ID).Scan(&n); err != nil || n != 1 {
		t.Fatal("expected one reply", err, n)
	}
	run("UPDATE visits SET link_expires_at=now()-interval '1 minute' WHERE id=$1", link.VisitID)
	if read(doctor).Status != "unavailable" {
		t.Fatal("expired visit still reachable")
	}
	check(t, doctor.call("POST", path, proposed), 409, nil)
	run("UPDATE visits SET link_expires_at=now()+interval '1 minute' WHERE id=$1", link.VisitID)
	if read(doctor).Status != "none" {
		t.Fatal("restored expiry reopened the response")
	}
	check(t, doctor.call("POST", path, proposed), 409, nil)
	check(t, doctor.call("POST", path, body(read(doctor), "request")), 200, nil)
	if err := db.MarkRestore(t.Context()); err != nil {
		t.Fatal(err)
	}
	if review, err := db.CheckRestore(t.Context()); err != nil || !review {
		t.Fatal("expected access review", err)
	}
	if err := db.DB.QueryRow("SELECT count(*) FROM visit_answer_checks").Scan(&n); err != nil || n != 0 {
		t.Fatal("restored request retained", err, n)
	}
	check(t, visitor.call("GET", path, nil), 401, nil)
}
