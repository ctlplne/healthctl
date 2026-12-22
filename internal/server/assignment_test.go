package server

import (
	"strings"
	"testing"
)

type assignmentSnapshot struct {
	VisitID, AssignmentVersion string
	ClinicianID, ObserverID    int
}

func assignmentOnDay(t *testing.T, owner caller, visit string) assignmentSnapshot {
	t.Helper()
	var day struct{ Visits []assignmentSnapshot }
	check(t, owner.call("GET", "/api/clinic/day", nil), 200, &day)
	for _, v := range day.Visits {
		if v.VisitID == visit && v.AssignmentVersion != "" {
			return v
		}
	}
	t.Fatal("no current assignment version for visit")
	return assignmentSnapshot{}
}

func TestAssignmentRevisionPostgres(t *testing.T) {
	_, db, owner, desk, doctor := clinic(t)
	v := startVisit(t, desk, "Fictional first")
	other := startVisit(t, desk, "Fictional second")
	path := "/api/clinic/visits/" + v.VisitID + "/assignment"
	// Before this change a stale tab could silently clear an assignment.
	check(t, owner.call("PUT", path, object{"clinicianId": 0}), 409, nil)
	original := assignmentOnDay(t, owner, v.VisitID)
	second := assignmentOnDay(t, owner, other.VisitID)
	if original.ClinicianID == 0 || original.AssignmentVersion == second.AssignmentVersion {
		t.Fatal("each visit needs its own assignment version")
	}
	for _, c := range []caller{doctor, desk} {
		res := c.call("GET", "/api/clinic/day", nil)
		check(t, res, 200, nil)
		if strings.Contains(res.Body.String(), "assignmentVersion") {
			t.Fatal("assignment version visible to non-owner")
		}
		check(t, c.call("PUT", path, object{"clinicianId": 0, "assignmentVersion": original.AssignmentVersion}), 403, nil)
	}
	check(t, owner.call("PUT", path, object{"clinicianId": 0, "assignmentVersion": second.AssignmentVersion}), 409, nil)
	check(t, owner.call("PUT", path, object{"assignmentVersion": original.AssignmentVersion}), 400, nil)
	clear := object{"clinicianId": 0, "assignmentVersion": original.AssignmentVersion}
	replies := make(chan int, 2)
	for range 2 {
		go func() { replies <- owner.call("PUT", path, clear).Code }()
	}
	a, b := <-replies, <-replies
	if a > b {
		a, b = b, a
	}
	if a != 200 || b != 409 {
		t.Fatalf("competing changes returned %d, %d", a, b)
	}
	vacant := assignmentOnDay(t, owner, v.VisitID)
	if vacant.ClinicianID != 0 || vacant.AssignmentVersion == original.AssignmentVersion {
		t.Fatal("stale assignment after removal")
	}
	check(t, owner.call("PUT", path, object{"clinicianId": original.ClinicianID, "assignmentVersion": vacant.AssignmentVersion}), 200, nil)
	check(t, owner.call("PUT", path, clear), 409, nil)
	restored := assignmentOnDay(t, owner, v.VisitID)
	if restored.ClinicianID != original.ClinicianID || restored.AssignmentVersion == original.AssignmentVersion || restored.AssignmentVersion == vacant.AssignmentVersion {
		t.Fatal("stale request won after reassignment back")
	}
	if second != assignmentOnDay(t, owner, other.VisitID) {
		t.Fatal("unrelated assignment changed")
	}
	var events int
	if err := db.DB.QueryRow("SELECT count(*) FROM audit_events WHERE owner_id=1 AND event LIKE 'assignment_changed %' AND patient_id=$1", v.PatientID).Scan(&events); err != nil || events != 2 {
		t.Fatal("assignment audit drift", events, err)
	}
	if _, err := db.DB.Exec("UPDATE visits SET clinician_id=NULL WHERE id=$1", v.VisitID); err != nil {
		t.Fatal(err)
	}
	check(t, owner.call("PUT", path, object{"clinicianId": original.ClinicianID, "assignmentVersion": restored.AssignmentVersion}), 409, nil)
}
