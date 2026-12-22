package server

import (
	"context"
	"github.com/ctlplne/healthctl/internal/clinical"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestDepartmentPostgres(t *testing.T) {
	s, db, owner, local, _ := clinic(t)
	legacy := startVisit(t, local, "Fictional legacy")
	subject := openVisit(t, s.Handler(), legacy.Token, nil)
	s.Identity = &Identity{cfg: identitySettings{Issuer: "https://test.example", Groups: map[string]departmentRole{}}}
	app := s.Handler()
	owner.h = app
	provision := func(role, scope, name string) (caller, int) {
		t.Helper()
		s.Identity.cfg.Groups[name] = departmentRole{Role: role, Department: scope}
		key, err := s.subjectKey(name)
		if err != nil {
			t.Fatal(err)
		}
		var id int
		if err = db.DB.QueryRow("INSERT INTO clinic_accounts(owner_id,username,password_hash,role,display_name) VALUES(1,$1,$2,$3,$1) RETURNING id", name, []byte("fixture-disabled"), role).Scan(&id); err != nil {
			t.Fatal(err)
		}
		if _, err = db.DB.Exec("INSERT INTO org_identities(account,subject_key,group_key,department) VALUES($1,$2,$3,$4)", id, key, name, scope); err != nil {
			t.Fatal(err)
		}
		w := httptest.NewRecorder()
		if err = s.directorySession(context.Background(), w, httptest.NewRequest("GET", "https://test.example/", nil), name, []string{name}, time.Now(), time.Now().Add(time.Hour), "oidc_login"); err != nil {
			t.Fatal(err)
		}
		cookie := w.Result().Cookies()[0]
		return caller{h: app, cookie: cookie, csrf: csrf(cookie.Value)}, id
	}
	add := func(role, scope string) (caller, int) { return provision(role, scope, role+"-"+scope) }
	left, _ := add(roleStaff, "left")
	right, _ := add(roleStaff, "right")
	leftClinician, one := add(roleClinician, "left")
	rightClinician, two := add(roleClinician, "right")
	_, vitals := add(roleVitals, "right")
	_, leftVitals := add(roleVitals, "left")
	patientPath := "/api/clinic/patients"
	visits := "/api/clinic/visits"
	classify := patientPath + "/" + legacy.PatientID + "/department"
	grant := object{"department": "left", "confirm": true}
	check(t, left.call("PUT", classify, grant), 403, nil)
	check(t, owner.call("PUT", classify, object{"department": "left"}), 400, nil)
	check(t, owner.call("POST", patientPath, object{"name": "Unknown scope"}), 400, nil)
	check(t, left.call("POST", patientPath, object{"name": "Wrong scope", "department": "right"}), 400, nil)
	check(t, left.call("POST", visits, object{"patientId": legacy.PatientID}), 404, nil)
	check(t, owner.call("PUT", classify, grant), 200, nil)
	check(t, owner.call("PUT", classify, grant), 409, nil)
	check(t, subject.call("GET", "/api/visit", nil), 401, nil)
	v := startVisit(t, left, "Fictional left")
	check(t, right.call("POST", visits, object{"patientId": v.PatientID}), 404, nil)
	check(t, left.call("POST", visits, object{"patientId": v.PatientID, "clinicianId": two}), 403, nil)
	path := visits + "/" + v.VisitID
	check(t, right.call("GET", path+"/link/status", nil), 404, nil)
	check(t, left.call("GET", path+"/link/status", nil), 200, nil)
	for _, method := range []string{"POST", "DELETE"} {
		check(t, right.call(method, path+"/link", nil), 404, nil)
	}
	check(t, owner.call("PUT", path+"/assignment", object{"clinicianId": two, "assignmentVersion": assignmentOnDay(t, owner, v.VisitID).AssignmentVersion}), 404, nil)
	check(t, owner.call("PUT", path+"/observer", object{"observerId": vitals, "assignmentVersion": assignmentOnDay(t, owner, v.VisitID).AssignmentVersion}), 404, nil)
	check(t, owner.call("PUT", path+"/observer", object{"observerId": leftVitals, "assignmentVersion": assignmentOnDay(t, owner, v.VisitID).AssignmentVersion}), 200, nil)
	for _, q := range []struct {
		who                  caller
		url, visible, hidden string
	}{
		{left, patientPath, v.PatientID, "Wrong scope"}, {right, patientPath, "patients", legacy.PatientID},
		{left, "/api/clinic/roster", "clinician-left", "clinician-right"},
		{right, "/api/clinic/day", "visits", v.VisitID}, {left, "/api/clinic/day", v.VisitID, "Fictional right"},
		{leftClinician, "/api/clinic/day", v.VisitID, legacy.VisitID}, {rightClinician, "/api/clinic/day", "visits", v.VisitID},
	} {
		res := q.who.call("GET", q.url, nil)
		check(t, res, 200, nil)
		if text := res.Body.String(); !strings.Contains(text, q.visible) || strings.Contains(text, q.hidden) {
			t.Fatal(q.url, text)
		}
	}
	check(t, owner.call("PUT", path+"/assignment", object{"clinicianId": one, "assignmentVersion": assignmentOnDay(t, owner, v.VisitID).AssignmentVersion}), 200, nil)
	person := openVisit(t, app, v.Token, nil)
	var e clinical.Encounter
	check(t, person.call("POST", "/api/visit/start", agreedIntake(t, person)), 200, &e)
	command(t, person, &e, object{"action": "review"})
	command(t, person, &e, object{"action": "confirm"})
	taskPath := "/api/encounters/" + e.ID + "/rechecks"
	_, cover := provision(roleClinician, "left", "left-colleague")
	reply := leftClinician.call("GET", taskPath, nil)
	check(t, reply, 200, nil)
	if strings.Contains(reply.Body.String(), "clinician-right") || !strings.Contains(reply.Body.String(), "left-colleague") {
		t.Fatal("incorrect handoff scope")
	}
	task := object{"requestId": token(16), "status": "scheduled", "task": "Fictional follow-up", "due": "2026-01-22", "revision": e.Revision, "approve": true, "share": true, "recipient": two}
	check(t, leftClinician.call("POST", taskPath, task), 404, nil)
	task["recipient"] = cover
	check(t, leftClinician.call("POST", taskPath, task), 200, nil)
	for _, active := range []bool{false, true} {
		if _, err := db.DB.Exec("UPDATE org_identities SET active=$1 WHERE account=$2", active, cover); err != nil {
			t.Fatal(err)
		}
		if !active {
			task["requestId"] = token(16)
			task["task"] = "Another fictional task"
			check(t, leftClinician.call("POST", taskPath, task), 404, nil)
		}
	}
	reply = leftClinician.call("GET", taskPath, nil)
	check(t, reply, 200, nil)
	if !strings.Contains(reply.Body.String(), `"ended":true`) {
		t.Fatal("reinstatement reopened a handoff")
	}
	check(t, left.call("DELETE", path+"/link", nil), 200, nil)
	if _, err := db.DB.Exec("UPDATE visits SET clinician_id=$1 WHERE id=$2", two, v.VisitID); err == nil {
		t.Fatal("cross-department assignment accepted")
	}
	s.Identity = nil
	check(t, local.call("POST", visits, object{"patientId": v.PatientID}), 404, nil)
	res := local.call("GET", patientPath, nil)
	check(t, res, 200, nil)
	if strings.Contains(res.Body.String(), v.PatientID) {
		t.Fatal("scope lost after switching off federation")
	}
}
