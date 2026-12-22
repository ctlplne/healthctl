package server

import (
	"strings"
	"testing"

	"github.com/ctlplne/healthctl/internal/clinical"
	"github.com/ctlplne/healthctl/internal/store"
)

const exampleORU = `MSH|^~\&|LAB|SYNTH|HEALTHCTL|LOCAL|20260203140500+0000||ORU^R01^ORU_R01|MSG-01|T|2.5.1
PID|1||SYN-001^^^LOCAL^MR||Ivy^Fictional||19840516
OBR|1||ORDER-01|PANEL^Test panel^L|||20260203121500+0000
OBX|1|NM|EX01^Example marker^L||12.5|mg/dL|10-12|H|||F`

func TestTestLabPostgres(t *testing.T) {
	s, db, owner, staff, doctor := clinic(t)
	v := startVisit(t, staff, "Fictional Ivy")
	patient := openVisit(t, s.Handler(), v.Token, nil)
	var e clinical.Encounter
	check(t, patient.call("POST", "/api/visit/start", agreedIntake(t, patient)), 200, &e)
	command(t, patient, &e, object{"action": "review"})
	command(t, patient, &e, object{"action": "confirm"})
	base := "/api/encounters/" + e.ID
	url := base + "/test-lab"
	for _, who := range []caller{staff, patient} {
		check(t, who.call("GET", url, nil), 403, nil)
	}
	check(t, owner.call("GET", url, nil), 404, nil)
	type reply struct {
		Receipt, Status, ACK, Note string
		History                    []store.ReceivedResult
	}
	call := func(msg string, revision int, receipt, status string) reply {
		t.Helper()
		var r reply
		check(t, doctor.call("POST", url, object{"message": msg, "revision": revision, "receipt": receipt, "confirm": receipt != ""}), 200, &r)
		if r.Status != status || status == "preview" && r.Receipt == "" || status != "preview" && !strings.Contains(r.ACK, "MSA|"+status+"|") {
			t.Fatal(r)
		}
		return r
	}
	call(strings.Replace(exampleORU, "SYN-001", "SYN-002", 1), 0, "", "AR")
	preview := call(exampleORU, 0, "", "preview")
	changed := strings.Replace(exampleORU, "12.5", "13.7", 1)
	call(changed, 0, preview.Receipt, "AE")
	call(exampleORU, 0, preview.Receipt, "AA")
	if r := call(exampleORU, 0, preview.Receipt, "AA"); !strings.Contains(r.Note, "Already") {
		t.Fatal(r)
	}
	call(changed, 1, call(changed, 1, "", "preview").Receipt, "AE")
	var d visitDocument
	check(t, doctor.call("POST", base+"/drafts", object{"requestId": token(16), "kind": "history", "revision": e.Revision}), 200, &d)
	if d.LabRevision != 1 {
		t.Fatal("missing lab revision")
	}
	check(t, doctor.call("POST", base+"/drafts", object{"requestId": token(16), "kind": "history", "revision": e.Revision, "previous": d.ID, "approve": true}), 200, &d)
	update := strings.NewReplacer("MSG-01", "MSG-02", "|||F", "|||C", "140500", "140600").Replace(changed)
	call(update, 1, call(update, 1, "", "preview").Receipt, "AA")
	check(t, doctor.call("POST", base+"/document-output", object{"id": d.ID, "action": "print"}), 409, nil)
	var result reply
	check(t, doctor.call("GET", url, nil), 200, &result)
	if len(result.History) != 2 || result.History[1].Replaces != 1 || result.History[1].Result.Value != "13.7" {
		t.Fatal(result)
	}
	comparison := base + "/lab-comparison"
	for _, c := range []caller{staff, patient} {
		check(t, c.call("GET", comparison, nil), 403, nil)
	}
	check(t, owner.call("GET", comparison, nil), 404, nil)
	rows := func(want int) {
		t.Helper()
		var history struct {
			Rows []struct {
				Row          clinical.ReportRow
				Source, Code string
				Demo         bool
			}
		}
		w := doctor.call("GET", comparison, nil)
		check(t, w, 200, &history)
		if len(history.Rows) != want {
			t.Fatal(history)
		}
		for _, row := range history.Rows {
			if !row.Demo || row.Row.Value == "12.5" || row.Row.Units != "mg/dL" || row.Row.ReferenceRange != "10-12" || row.Row.Flag != "H" || row.Row.CollectionDate != "2026-02-03" {
				t.Fatal(row)
			}
		}
		for _, hidden := range []string{"Fictional Ivy", "SYN-001", "MSG-02", "ORDER-01"} {
			if strings.Contains(w.Body.String(), hidden) {
				t.Fatal("leaked field")
			}
		}
	}
	rows(1)
	var related visitLink
	check(t, staff.call("POST", "/api/clinic/visits", object{"patientId": v.PatientID}), 200, &related)
	relatedUser := openVisit(t, s.Handler(), related.Token, nil)
	var second clinical.Encounter
	check(t, relatedUser.call("POST", "/api/visit/start", agreedIntake(t, relatedUser)), 200, &second)
	// Duplicate identifiers must fail even when the demographic fields match.
	duplicate := startVisit(t, staff, "Fictional Ivy")
	call(exampleORU, 2, "", "AR")
	check(t, owner.call("DELETE", "/api/clinic/patients/"+duplicate.PatientID, nil), 200, nil)
	var registration struct{ Patient store.Patient }
	check(t, staff.call("POST", "/api/clinic/patients", object{"name": "Fictional Ivy", "recordNumber": "SYN-002", "birthYear": 1984}), 200, &registration)
	var other visitLink
	check(t, staff.call("POST", "/api/clinic/visits", object{"patientId": registration.Patient.ID}), 200, &other)
	otherUser := openVisit(t, s.Handler(), other.Token, nil)
	var third clinical.Encounter
	check(t, otherUser.call("POST", "/api/visit/start", agreedIntake(t, otherUser)), 200, &third)
	for i, entry := range []clinical.Encounter{second, third} {
		url = "/api/encounters/" + entry.ID + "/test-lab"
		suffix := []string{"03", "04"}[i]
		msg := strings.NewReplacer("MSG-01", "MSG-"+suffix, "ORDER-01", "ORDER-"+suffix, "12.5", "17.4").Replace(exampleORU)
		if i == 1 {
			msg = strings.Replace(msg, "SYN-001", "SYN-002", 1)
		}
		call(msg, 0, call(msg, 0, "", "preview").Receipt, "AA")
	}
	rows(2)
	if _, err := db.DB.Exec("UPDATE visits SET clinician_id=NULL WHERE id=$1", related.VisitID); err != nil {
		t.Fatal(err)
	}
	rows(1)
	check(t, owner.call("DELETE", "/api/clinic/patients/"+other.PatientID, nil), 200, nil)
	var payload []byte
	if err := db.DB.QueryRow("SELECT payload FROM received_results WHERE revision=2").Scan(&payload); err != nil || strings.Contains(string(payload), "Example marker") {
		t.Fatal(err)
	}
	check(t, owner.call("DELETE", "/api/clinic/patients/"+v.PatientID, nil), 200, nil)
	var n int
	if err := db.DB.QueryRow("SELECT count(*) FROM received_results").Scan(&n); err != nil || n != 0 {
		t.Fatal(n, err)
	}
}
