package server

import (
	"bytes"
	"net/http/httptest"
	"strconv"
	"testing"

	"github.com/ctlplne/healthctl/internal/clinical"
	"github.com/ctlplne/healthctl/internal/store"
)

type recheckResponse struct {
	Tasks      []store.RecheckView
	Recipients []struct {
		ID   int
		Name string
	}
}

// json.Unmarshal can reuse elements from the previous slice, retaining
// omitted recipient and handoff fields when rows move after a replacement.
// Decode every complete snapshot independently, as the browser does.
func (r *recheckResponse) fresh() *recheckResponse {
	*r = recheckResponse{}
	return r
}

func TestRecheckSnapshotDecodesIndependently(t *testing.T) {
	var list recheckResponse
	read := func(body string) {
		t.Helper()
		w := httptest.NewRecorder()
		w.WriteString(body)
		check(t, w, 200, list.fresh())
	}
	read(`{"tasks":[{"id":"previous","recipient":7,"handoff":true}],"recipients":[{"id":7,"name":"Fictional"}]}`)
	if list.Tasks[0].Recipient != 7 || !list.Tasks[0].Handoff {
		t.Fatal("expected the original handoff")
	}
	read(`{"tasks":[{"id":"current","status":"replaced","previous":"previous","replacement":"next"}]}`)
	if len(list.Tasks) != 1 || list.Tasks[0].Recipient != 0 || list.Tasks[0].Handoff || list.Recipients != nil {
		t.Fatal("earlier recipient carried into a new response")
	}
}

func TestRecheckPostgres(t *testing.T) {
	s, db, owner, desk, doctor := clinic(t)
	link := startVisit(t, desk, "Fictional Example")
	user := openVisit(t, s.Handler(), link.Token, nil)
	var e clinical.Encounter
	check(t, user.call("POST", "/api/visit/start", agreedIntake(t, user)), 200, &e)
	path := "/api/encounters/" + e.ID + "/rechecks"
	const queue = "/api/clinic/rechecks"
	for _, c := range []caller{desk, user, owner} {
		check(t, c.call("GET", queue, nil), 403, nil)
		for _, method := range []string{"GET", "POST"} {
			res := c.call(method, path, object{})
			if res.Code != 403 && res.Code != 404 {
				t.Fatal("recheck privilege accepted", method, res.Code)
			}
		}
	}
	payload := object{"requestId": token(16), "revision": e.Revision, "task": "Fictional violet measurement", "due": "2026-01-22", "status": "scheduled", "approve": true}
	check(t, doctor.call("POST", path, payload), 409, nil)
	command(t, user, &e, object{"action": "review"})
	command(t, user, &e, object{"action": "confirm"})
	payload["revision"], payload["approve"] = e.Revision, false
	check(t, doctor.call("POST", path, payload), 400, nil)
	payload["approve"], payload["due"] = true, "2026-02-30"
	check(t, doctor.call("POST", path, payload), 400, nil)
	payload["due"] = "2026-01-22"
	check(t, doctor.call("POST", path, payload), 200, nil)
	check(t, doctor.call("POST", path, payload), 409, nil)
	payload["requestId"] = token(16)
	check(t, doctor.call("POST", path, payload), 409, nil)
	var list recheckResponse
	check(t, doctor.call("GET", queue, nil), 200, list.fresh())
	if len(list.Tasks) != 1 || list.Tasks[0].Outdated || !list.Tasks[0].Simulation || list.Tasks[0].Task != payload["task"] {
		t.Fatal("missing recheck", list)
	}
	id := list.Tasks[0].ID
	var raw []byte
	if err := db.DB.QueryRow("SELECT payload FROM visit_documents WHERE id=$1", id).Scan(&raw); err != nil || bytes.Contains(raw, []byte("violet")) {
		t.Fatal("unencrypted")
	}
	for _, ep := range []string{"/drafts", "/brief", "/report", "/export"} {
		res := doctor.call("GET", "/api/encounters/"+e.ID+ep, nil)
		check(t, res, 200, nil)
		if bytes.Contains(res.Body.Bytes(), []byte("violet")) {
			t.Fatal("leaked", ep)
		}
	}
	done := object{"status": "completed", "previous": id, "requestId": token(16), "revision": e.Revision, "on": "2999-01-22", "approve": true}
	check(t, doctor.call("POST", path, done), 400, nil)
	done["on"] = "2026-01-24"
	check(t, doctor.call("POST", path, done), 200, list.fresh())
	if len(list.Tasks) != 1 || list.Tasks[0].Status != "completed" || list.Tasks[0].On != done["on"] {
		t.Fatal("outcome", list)
	}
	done["requestId"] = token(16)
	check(t, doctor.call("POST", path, done), 409, nil)
	check(t, doctor.call("GET", queue, nil), 200, list.fresh())
	if len(list.Tasks) != 0 {
		t.Fatal("completed in queue")
	}
	check(t, doctor.call("POST", path, payload), 200, nil)
	for _, a := range e.Answers {
		if a.Kind == "concern" && a.Active {
			command(t, user, &e, object{"action": "correct_answer", "answerId": a.ID, "text": "It was my father who was sneezing."})
			break
		}
	}
	check(t, doctor.call("GET", queue, nil), 200, list.fresh())
	if len(list.Tasks) != 1 || !list.Tasks[0].Outdated {
		t.Fatal("changed revision must be visible for review", list)
	}
	done["previous"], done["revision"] = list.Tasks[0].ID, e.Revision
	// A changed history cannot be made current through a change of recipient.
	stale := object{"revision": e.Revision, "previous": list.Tasks[0].ID, "requestId": token(16), "status": "replace", "approve": true, "expectedRecipient": 0}
	check(t, owner.call("POST", "/api/clinic/accounts", object{"username": "synthetic-backup", "password": clinicianPassword, "role": "clinician", "displayName": "Fictional clinician"}), 200, nil)
	var cover int
	if err := db.DB.QueryRow("SELECT id FROM clinic_accounts WHERE username='synthetic-backup'").Scan(&cover); err != nil {
		t.Fatal(err)
	}
	stale["share"], stale["recipient"] = true, cover
	check(t, doctor.call("POST", path, stale), 409, nil)
	check(t, doctor.call("POST", path, done), 409, nil)
	done["status"] = "cancelled"
	check(t, doctor.call("POST", path, done), 200, nil)
	check(t, doctor.call("GET", queue, nil), 200, list.fresh())
	if len(list.Tasks) != 0 {
		t.Fatal("cancelled in queue")
	}
}

func TestNamedRecheckPostgres(t *testing.T) {
	s, db, owner, desk, author := clinic(t)
	link := startVisit(t, desk, "Fictional Example")
	user := openVisit(t, s.Handler(), link.Token, nil)
	var e clinical.Encounter
	check(t, user.call("POST", "/api/visit/start", agreedIntake(t, user)), 200, &e)
	command(t, user, &e, object{"action": "review"})
	command(t, user, &e, object{"action": "confirm"})
	add := func(name string) caller {
		check(t, owner.call("POST", "/api/clinic/accounts", object{"username": name, "password": clinicianPassword, "role": "clinician", "displayName": name}), 200, nil)
		return signIn(t, s.Handler(), name, clinicianPassword, "clinician")
	}
	account := func(label string) int {
		var id int
		if err := db.DB.QueryRow("SELECT id FROM clinic_accounts WHERE username=$1", label).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	recipient := add("synthetic-cover")
	other := add("synthetic-third")
	cover := account("synthetic-cover")
	path := "/api/encounters/" + e.ID + "/rechecks"
	const queue = "/api/clinic/rechecks"
	var list recheckResponse
	check(t, author.call("GET", path, nil), 200, list.fresh())
	if len(list.Recipients) != 2 {
		t.Fatal("invalid list of eligible recipients")
	}
	private := object{"requestId": token(16), "status": "scheduled", "task": "Private green detail", "revision": e.Revision, "due": "2026-01-22", "approve": true}
	check(t, author.call("POST", path, private), 200, nil)
	// Recovery after an interrupted response must look up an author's own
	// immutable request, without resubmission or disclosure to a colleague.
	receipt := func(c caller, id any, saved bool) {
		t.Helper()
		var snapshot struct {
			Saved *bool
			Tasks []store.RecheckView
		}
		check(t, c.call("POST", path+"/receipt", object{"requestId": id}), 200, &snapshot)
		if snapshot.Saved == nil || *snapshot.Saved != saved || snapshot.Tasks == nil {
			t.Fatal("unexpected recheck receipt")
		}
	}
	check(t, author.call("POST", path+"/receipt", object{"requestId": "x"}), 400, nil)
	for _, denied := range []caller{desk, user, owner, recipient} {
		res := denied.call("POST", path+"/receipt", object{"requestId": private["requestId"]})
		if res.Code != 403 && res.Code != 404 {
			t.Fatal("receipt without assignment", res.Code)
		}
	}
	receipt(author, private["requestId"], true)
	receipt(author, token(16), false)
	task := object{"requestId": token(16), "status": "scheduled", "task": "Shared violet detail", "revision": e.Revision, "due": "2026-01-22", "approve": true, "recipient": cover}
	check(t, author.call("POST", path, task), 400, nil)
	task["share"] = true
	task["recipient"] = account("synthetic-desk")
	check(t, author.call("POST", path, task), 404, nil)
	task["recipient"] = cover
	check(t, author.call("POST", path, task), 200, nil)
	assign := func(id int) {
		check(t, owner.call("PUT", "/api/clinic/visits/"+link.VisitID+"/assignment", object{"clinicianId": id, "assignmentVersion": assignmentOnDay(t, owner, link.VisitID).AssignmentVersion}), 200, nil)
	}
	empty := func(c caller) {
		t.Helper()
		check(t, c.call("GET", queue, nil), 200, list.fresh())
		if len(list.Tasks) > 0 {
			t.Fatal("unassigned or unnamed person received a task")
		}
	}
	checkUnassigned := func(n string) {
		t.Helper()
		snapshot := owner.call("GET", "/api/installation/operations", nil)
		check(t, snapshot, 200, nil)
		if !bytes.Contains(snapshot.Body.Bytes(), []byte(n+" open rechecks without an eligible assigned clinician")) || bytes.Contains(snapshot.Body.Bytes(), []byte("violet")) || bytes.Contains(snapshot.Body.Bytes(), []byte(e.ID)) {
			t.Fatal("incorrect or identifying handoff notice")
		}
	}
	reviewPath := func(id int) string { return "/api/clinic/accounts/" + strconv.Itoa(id) + "/departure" }
	impact := func(id, visits, open, private, incoming int) {
		t.Helper()
		w := owner.call("GET", reviewPath(id), nil)
		var v departureImpact
		check(t, w, 200, &v)
		if v.AsOf.IsZero() || v.Visits != visits || v.Authored != open || v.WithoutRecipient != private || v.Incoming != incoming {
			t.Fatalf("unexpected departure impact %+v", v)
		}
		for _, hidden := range []string{link.VisitID, link.PatientID, e.ID, "Example", "violet", "green", "2026-01-22", "synthetic-"} {
			if bytes.Contains(w.Body.Bytes(), []byte(hidden)) {
				t.Fatal("departure disclosed clinical context")
			}
		}
	}
	original := account("synthetic-doctor")
	for _, c := range []caller{desk, user, author, recipient, other} {
		check(t, c.call("GET", reviewPath(original), nil), 403, nil)
	}
	check(t, owner.call("GET", reviewPath(account("synthetic-desk")), nil), 404, nil)
	impact(original, 1, 2, 1, 0)
	impact(cover, 0, 0, 0, 1)
	var auditCount int
	if err := db.DB.QueryRow("SELECT count(*) FROM audit_events WHERE owner_id=1 AND event=$1 AND encounter_id IS NULL AND patient_id IS NULL", "access departure_review clinician:"+strconv.Itoa(original)).Scan(&auditCount); err != nil || auditCount != 1 {
		t.Fatal("missing departure audit", err, auditCount)
	}
	change := object{"requestId": token(16), "revision": e.Revision, "approve": true, "status": "replace", "previous": task["requestId"]}
	check(t, author.call("POST", path, change), 400, nil)
	change["expectedRecipient"] = account("synthetic-third")
	check(t, author.call("POST", path, change), 409, nil)
	change["expectedRecipient"] = cover
	for _, key := range []string{"on", "due", "task"} {
		change[key] = "rejected"
		check(t, author.call("POST", path, change), 400, nil)
		delete(change, key)
	}
	// A collision on the new entry rolls back the earlier close and audit.
	change["requestId"] = private["requestId"]
	check(t, author.call("POST", path, change), 409, nil)
	impact(cover, 0, 0, 0, 1)
	check(t, author.call("GET", path, nil), 200, list.fresh())
	if len(list.Tasks) != 2 {
		t.Fatal("a failed change left a closed task")
	}
	change["requestId"] = token(16)
	check(t, author.call("POST", path, change), 200, list.fresh())
	if len(list.Tasks) != 3 {
		t.Fatal("missing replacement receipt")
	}
	closed := 0
	for _, row := range list.Tasks {
		if row.Status == "replaced" && row.Previous == task["requestId"] && row.Replacement == change["requestId"] && row.On != "" && row.Recipient == 0 {
			closed++
		}
	}
	if closed != 1 {
		t.Fatal("expected one closure")
	}
	impact(cover, 0, 0, 0, 0)
	impact(original, 1, 2, 2, 0)
	change["requestId"] = token(16)
	check(t, author.call("POST", path, change), 409, nil)
	assign(cover)
	empty(recipient)
	assign(original)
	check(t, author.call("GET", queue, nil), 200, list.fresh())
	if len(list.Tasks) != 2 {
		t.Fatal("replacement lost or duplicated an open task")
	}
	for _, row := range list.Tasks {
		if row.Task == task["task"] {
			if row.Recipient != 0 || row.Due != task["due"] || row.ID == task["requestId"] || row.Outdated {
				t.Fatal("private replacement changed task content or carried a grant")
			}
			change["previous"] = row.ID
		}
	}
	change["expectedRecipient"], change["recipient"] = 0, cover
	check(t, author.call("POST", path, change), 400, nil)
	change["share"] = true
	change["approve"] = false
	check(t, author.call("POST", path, change), 400, nil)
	change["approve"] = true
	check(t, author.call("POST", path, change), 200, nil)
	priorID := change["previous"].(string)
	receipt(author, task["requestId"], true) // even after replacement
	receipt(author, change["requestId"], true)
	task["requestId"] = change["requestId"]
	impact(cover, 0, 0, 0, 1)
	if err := db.DB.QueryRow("SELECT count(*) FROM audit_events WHERE encounter_id=$1 AND (event LIKE 'recheck_reissued %' OR event LIKE 'recheck_replaced %')", e.ID).Scan(&auditCount); err != nil || auditCount != 4 {
		t.Fatal("replacement audit drift", auditCount, err)
	}
	empty(recipient)
	checkUnassigned("0")
	assign(account("synthetic-third"))
	checkUnassigned("2")
	empty(other)
	empty(author)
	empty(recipient)
	assign(cover)
	checkUnassigned("1")
	receipt(recipient, private["requestId"], false)
	receipt(recipient, task["requestId"], false) // visible, but written by a different person
	check(t, author.call("POST", path+"/receipt", object{"requestId": task["requestId"]}), 404, nil)
	check(t, recipient.call("GET", queue, nil), 200, list.fresh())
	if len(list.Tasks) != 1 || list.Tasks[0].Task != task["task"] || !list.Tasks[0].Handoff {
		t.Fatal("named handoff failed")
	}
	if list.Tasks[0].ID != task["requestId"] || list.Tasks[0].Previous != "" || list.Tasks[0].Replacement != "" || bytes.Contains(recipient.call("GET", path, nil).Body.Bytes(), []byte(priorID)) {
		t.Fatal("handoff exposed earlier private records")
	}
	change["previous"], change["requestId"] = task["requestId"], token(16)
	change["expectedRecipient"], change["recipient"] = cover, account("synthetic-third")
	check(t, recipient.call("POST", path, change), 404, nil)
	done := object{"status": "completed", "previous": private["requestId"], "requestId": token(16), "revision": e.Revision, "on": "2026-01-23", "approve": true, "acceptHandoff": true}
	check(t, recipient.call("POST", path, done), 404, nil)
	done["previous"] = task["requestId"]
	done["acceptHandoff"] = false
	check(t, recipient.call("POST", path, done), 409, nil)
	done["acceptHandoff"] = true
	check(t, recipient.call("POST", path, done), 200, list.fresh())
	receipt(recipient, done["requestId"], true)
	receipt(recipient, done["requestId"], true)
	if len(list.Tasks) != 1 || list.Tasks[0].Status != "completed" || list.Tasks[0].AcceptedFrom == "" || list.Tasks[0].Handoff || list.Tasks[0].Recipient != 0 {
		t.Fatal("missing outcome provenance")
	}
	done["requestId"] = token(16)
	check(t, recipient.call("POST", path, done), 409, nil)
	empty(recipient)
	impact(original, 0, 1, 1, 0)
	impact(cover, 1, 0, 0, 0)
	assign(account("synthetic-doctor"))
	check(t, author.call("GET", queue, nil), 200, list.fresh())
	if len(list.Tasks) != 1 || list.Tasks[0].Task != private["task"] {
		t.Fatal("private task lost on reassignment")
	}

	checkUnassigned("0")
	task["requestId"] = token(16)
	check(t, author.call("POST", path, task), 200, nil)
	// A round trip through a different department must never restore the offer.
	assign(0)
	for _, department := range []string{"different", ""} {
		if _, err := db.DB.Exec("UPDATE patients SET department=$1 WHERE id=(SELECT patient_id FROM visits WHERE id=$2)", department, link.VisitID); err != nil {
			t.Fatal(err)
		}
	}
	assign(cover)
	empty(recipient)
	checkUnassigned("2")
	assign(account("synthetic-doctor"))
	change["previous"] = task["requestId"]
	check(t, author.call("POST", path, change), 409, nil) // recipient permission was revoked
	task["requestId"] = token(16)
	task["task"] = "New fictional blue detail"
	check(t, author.call("POST", path, task), 200, nil)
	check(t, owner.call("DELETE", "/api/clinic/accounts/"+strconv.Itoa(cover), nil), 200, nil)
	check(t, author.call("GET", queue, nil), 200, list.fresh())
	ended := 0
	for _, r := range list.Tasks {
		if r.Ended {
			ended++
		}
	}
	if ended != 2 {
		t.Fatal("revocation did not preserve private history")
	}
	check(t, recipient.call("GET", queue, nil), 401, nil)
	check(t, owner.call("GET", reviewPath(cover), nil), 404, nil)
	impact(original, 1, 3, 3, 0)
	check(t, owner.call("DELETE", "/api/clinic/accounts/"+strconv.Itoa(original), nil), 200, nil)
	check(t, author.call("GET", queue, nil), 401, nil)
	checkUnassigned("3")
	assign(account("synthetic-third"))
	empty(other)
	checkUnassigned("3")
}
