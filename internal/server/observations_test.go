package server

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/ctlplne/healthctl/internal/clinical"
	"github.com/ctlplne/healthctl/internal/store"
)

func TestReadings(t *testing.T) {
	for k, units := range measurementUnits {
		for _, u := range units {
			v := store.Observation{RequestID: "synthetic", Measured: time.Now().UTC(), Kind: k, Unit: u, Context: "resting", Value: "70"}
			if k == "blood_pressure" {
				v.Value = "120/80"
			}
			if !validReading(v) {
				t.Fatal(v)
			}
			for _, s := range []string{"", "NaN", "12.", "seventy", "-2", "1e2", "0/0/0"} {
				v.Value = s
				if validReading(v) {
					t.Fatal("bad value accepted", v)
				}
			}
			v.Value = "70"
			v.Unit = "unspecified"
			if validReading(v) {
				t.Fatal("unit accepted")
			}
		}
	}
}
func TestMeasuredVisitPostgres(t *testing.T) {
	s, db, owner, desk, doctor := clinic(t)
	visit := startVisit(t, desk, "Example A")
	another := startVisit(t, desk, "Example B")
	var list struct {
		Accounts []struct {
			ID   int
			Role string
		}
	}
	check(t, owner.call("POST", "/api/clinic/accounts", object{"username": "observer-test", "role": "vitals", "displayName": "Example technician", "password": staffPassword}), 200, &list)
	observer := signIn(t, s.Handler(), "observer-test", staffPassword, "vitals")
	var id int
	for _, a := range list.Accounts {
		if a.Role == "vitals" {
			id = a.ID
		}
	}
	if id == 0 {
		t.Fatal("no observer")
	}
	path := "/api/clinic/visits/" + visit.VisitID
	measurements := path + "/measurements"
	entry := object{"value": "118/82", "kind": "blood_pressure", "measured": time.Now().UTC(), "context": "seated", "unit": "mmHg", "requestId": token(16)}
	for _, who := range []caller{owner, desk, observer} {
		check(t, who.call("POST", measurements, entry), 403, nil)
		check(t, who.call("GET", measurements, nil), 403, nil)
	}
	old := assignmentOnDay(t, owner, visit.VisitID)
	check(t, owner.call("PUT", path+"/observer", object{"observerId": id}), 409, nil)
	check(t, owner.call("PUT", path+"/observer", object{"observerId": id, "assignmentVersion": old.AssignmentVersion}), 200, nil)
	check(t, owner.call("PUT", path+"/assignment", object{"clinicianId": 0, "assignmentVersion": old.AssignmentVersion}), 409, nil)
	check(t, owner.call("PUT", path+"/observer", object{"observerId": 0, "assignmentVersion": old.AssignmentVersion}), 409, nil)
	check(t, observer.call("GET", "/api/clinic/patients", nil), 403, nil)
	check(t, observer.call("GET", "/api/clinic/accounts", nil), 403, nil)
	w := observer.call("GET", "/api/clinic/day", nil)
	check(t, w, 200, nil)
	if !strings.Contains(w.Body.String(), "Example A") || strings.Contains(w.Body.String(), "recordNumber") || strings.Contains(w.Body.String(), another.VisitID) {
		t.Fatal("wrong observer queue", w.Body)
	}
	check(t, observer.call("POST", measurements, entry), 200, nil)
	check(t, observer.call("POST", measurements, entry), 200, nil)
	entry["value"] = "117/83"
	check(t, observer.call("POST", measurements, entry), 409, nil)
	entry["requestId"] = token(16)
	entry["replaces"] = 1
	entry["revision"] = 1
	check(t, observer.call("POST", measurements, entry), 403, nil)
	check(t, doctor.call("POST", measurements, entry), 200, nil)
	var r struct{ Entries []store.Observation }
	check(t, doctor.call("GET", measurements, nil), 200, &r)
	if len(r.Entries) != 2 || r.Entries[1].Replaces != 1 || !strings.HasPrefix(r.Entries[0].Author, "vitals:") {
		t.Fatal(r)
	}
	export := measurements + "/fhir?revision="
	for _, who := range []caller{observer, owner, desk} {
		check(t, who.call("GET", export+"2", nil), 403, nil)
	}
	check(t, doctor.call("GET", export+"1", nil), 409, nil)
	result := doctor.call("GET", export+"2", nil)
	check(t, result, 200, nil)
	for _, text := range []string{"117", "83", "mm[Hg]", "8480-6", "8462-4", "corrected"} {
		if !strings.Contains(result.Body.String(), text) {
			t.Fatal("missing", text)
		}
	}
	for _, text := range []string{"\"value\":118,", "Example A", visit.VisitID, visit.Token} {
		if strings.Contains(result.Body.String(), text) {
			t.Fatal("unexpected disclosure")
		}
	}
	var raw []byte
	if err := db.DB.QueryRow("SELECT payload FROM visit_observations WHERE visit_id=$1 AND revision=1", visit.VisitID).Scan(&raw); err != nil || bytes.Contains(raw, []byte("118/82")) {
		t.Fatal("unprotected observation", err)
	}
	check(t, owner.call("PUT", path+"/observer", object{"observerId": 0, "assignmentVersion": assignmentOnDay(t, owner, visit.VisitID).AssignmentVersion}), 200, nil)
	delete(entry, "replaces")
	entry["revision"] = 2
	entry["requestId"] = token(16)
	check(t, observer.call("POST", measurements, entry), 403, nil)
	check(t, owner.call("DELETE", "/api/clinic/patients/"+visit.PatientID, nil), 200, nil)
	var count int
	if err := db.DB.QueryRow("SELECT count(*) FROM visit_observations WHERE visit_id=$1", visit.VisitID).Scan(&count); err != nil || count != 0 {
		t.Fatal("orphan observation", err)
	}
}
func TestSoloPrivilegesPostgres(t *testing.T) {
	s, _, owner, desk, doctor := clinic(t)
	other := startVisit(t, desk, "Example regular")
	check(t, doctor.call("GET", "/api/clinic/patients", nil), 403, nil)
	check(t, owner.call("POST", "/api/clinic/accounts", object{"username": "clinician-test", "role": "clinician", "registration": true, "displayName": "Example solo", "password": clinicianPassword}), 200, nil)
	solo := signIn(t, s.Handler(), "clinician-test", clinicianPassword, "clinician")
	own := startVisit(t, solo, "Example solo")
	w := solo.call("GET", "/api/clinic/day", nil)
	if w.Code != 200 || !strings.Contains(w.Body.String(), own.VisitID) || strings.Contains(w.Body.String(), other.VisitID) {
		t.Fatal("wrong solo queue", w.Code)
	}
	check(t, solo.call("POST", "/api/clinic/visits/"+other.VisitID+"/link", nil), 403, nil)
	check(t, solo.call("GET", "/api/clinic/accounts", nil), 403, nil)
	path := "/api/clinic/visits/" + own.VisitID
	var current, hidden object
	check(t, solo.call("GET", path+"/link/status", nil), 200, &current)
	if current["active"] != true || current["linkVersion"] != own.LinkVersion {
		t.Fatal("assigned registrar cannot check their invitation")
	}
	assignment := assignmentOnDay(t, owner, own.VisitID)
	check(t, owner.call("PUT", path+"/assignment", object{"assignmentVersion": assignment.AssignmentVersion, "clinicianId": 0}), 200, nil)
	check(t, solo.call("GET", path+"/link/status", nil), 200, &hidden)
	if len(hidden) != 1 || hidden["active"] != false {
		t.Fatal("unassigned registrar retained an active display")
	}
}

func TestMeasurementInvalidatesApprovalPostgres(t *testing.T) {
	s, db, _, desk, doctor := clinic(t)
	visit := startVisit(t, desk, "Example measurements")
	user := openVisit(t, s.Handler(), visit.Token, nil)
	var e clinical.Encounter
	check(t, user.call("POST", "/api/visit/start", agreedIntake(t, user)), 200, &e)
	command(t, user, &e, object{"action": "review"})
	command(t, user, &e, object{"action": "confirm"})
	path := "/api/encounters/" + e.ID
	mpath := "/api/clinic/visits/" + visit.VisitID + "/measurements"
	m := object{"requestId": token(16), "measured": time.Now().UTC(), "kind": "weight", "unit": "kg", "context": "resting", "value": "60"}
	check(t, doctor.call("POST", mpath, m), 200, nil)
	var d visitDocument
	check(t, doctor.call("POST", path+"/drafts", object{"requestId": token(16), "revision": e.Revision, "kind": "history"}), 200, &d)
	if d.MeasurementRevision != 1 || d.Lines[len(d.Lines)-1].Origin != "measurement" {
		t.Fatal("missing observation")
	}
	check(t, doctor.call("POST", path+"/drafts", object{"requestId": token(16), "revision": e.Revision, "kind": "history", "previous": d.ID, "approve": true}), 200, &d)
	scope := store.DocumentScope{Revision: e.Revision, Encounter: e.ID, Actor: d.Author, Measurements: d.MeasurementRevision}
	if err := db.DB.QueryRow("SELECT owner_id,clinician_id FROM visits WHERE id=$1", visit.VisitID).Scan(&scope.Owner, &scope.Author); err != nil {
		t.Fatal(err)
	}
	check(t, doctor.call("POST", path+"/document-output", object{"id": d.ID, "action": "print"}), 200, nil)
	m["requestId"] = token(16)
	m["value"] = "61"
	m["revision"] = 1
	m["replaces"] = 1
	check(t, doctor.call("POST", mpath, m), 200, nil)
	for _, action := range []string{"print", "copy"} {
		if err := db.AuthorizeDocumentOutput(t.Context(), scope, d.ID, action); err != store.ErrConflict {
			t.Fatalf("stale measurement allowed on %s: %v", action, err)
		}
		check(t, doctor.call("POST", path+"/document-output", object{"id": d.ID, "action": action}), 409, nil)
	}
	check(t, doctor.call("POST", path+"/drafts", object{"requestId": token(16), "revision": e.Revision, "kind": "history"}), 200, &d)
	for _, line := range d.Lines {
		if line.Origin == "measurement" && (line.Ref != "2" || !strings.Contains(line.Text, "61 kg")) {
			t.Fatal("wrong measurement after correction")
		}
	}
	bmi := path + "/bmi"
	for _, who := range []caller{desk, user} {
		check(t, who.call("GET", bmi, nil), 403, nil)
	}
	height := object{"requestId": token(16), "revision": 2, "measured": time.Now().UTC(), "kind": "height", "unit": "cm", "context": "standing", "value": "170"}
	check(t, doctor.call("POST", mpath, height), 200, nil)
	body := object{"requestId": token(16), "revision": e.Revision, "height": object{"observation": 3}, "weight": object{"observation": 1}}
	check(t, doctor.call("POST", bmi, body), 400, nil)
	body["weight"] = object{"observation": 2}
	type results struct{ History []store.Calculation }
	for range 2 {
		var saved results
		check(t, doctor.call("POST", bmi, body), 200, &saved)
		if len(saved.History) != 1 || saved.History[0].Outdated || saved.History[0].Data.Inputs["weight"].Value != 61 {
			t.Fatal(saved)
		}
	}
	var created int
	if err := db.DB.QueryRow("SELECT count(*) FROM audit_events WHERE encounter_id=$1 AND event='arithmetic_exercise'", e.ID).Scan(&created); err != nil || created != 1 {
		t.Fatalf("single result produced %d creation events: %v", created, err)
	}
	var replayed int
	if err := db.DB.QueryRow("SELECT count(*) FROM audit_events WHERE encounter_id=$1 AND event='access arithmetic_replay'", e.ID).Scan(&replayed); err != nil || replayed != 1 {
		t.Fatalf("missing replay audit: %d %v", replayed, err)
	}
	height["requestId"] = token(16)
	height["revision"] = 3
	height["replaces"] = 3
	height["value"] = "168"
	check(t, doctor.call("POST", mpath, height), 200, nil)
	var stale results
	check(t, doctor.call("GET", bmi, nil), 200, &stale)
	if len(stale.History) != 1 || !stale.History[0].Outdated {
		t.Fatal(stale)
	}

}

func TestObservationRotationPostgres(t *testing.T) {
	db, dsn, _ := isolatedStore(t, true)
	ctx := t.Context()
	if _, err := db.DB.Exec("INSERT INTO owners(id,username,password_hash) VALUES(1,'synthetic-owner','x')"); err != nil {
		t.Fatal(err)
	}
	if err := db.SavePatient(ctx, 1, store.Patient{ID: "fictional", Name: "Example"}); err != nil {
		t.Fatal(err)
	}
	var account int
	if err := db.DB.QueryRow("INSERT INTO clinic_accounts(owner_id,username,password_hash,role,display_name) VALUES(1,'fictional','x','clinician','Fixture') RETURNING id").Scan(&account); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"example-A", "example-B"} {
		if _, err := db.DB.Exec("INSERT INTO visits(id,owner_id,patient_id,visit_day,clinician_id) VALUES($1,1,'fictional',CURRENT_DATE,$2)", id, account); err != nil {
			t.Fatal(err)
		}
		for n := range 2 {
			if _, err := db.RecordMeasurement(ctx, 1, account, id, true, store.Observation{RequestID: token(16), Revision: n, Value: "123", Unit: "cm", Kind: "height", Author: "clinician:1", Measured: time.Now().UTC()}); err != nil {
				t.Fatal(err)
			}
		}
	}
	key := bytes.Repeat([]byte{0x34}, 32)
	if err := db.Rotate(ctx, key); err != nil {
		t.Fatal(err)
	}
	next, err := store.Open(ctx, dsn, key)
	if err != nil {
		t.Fatal(err)
	}
	defer next.DB.Close()
	for _, id := range []string{"example-A", "example-B"} {
		if readings, err := next.Measurements(ctx, 1, account, id); err != nil || len(readings) != 2 || readings[1].Value != "123" {
			t.Fatal(err, readings)
		}
	}
}
