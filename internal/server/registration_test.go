package server

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRegistrationReceiptPostgres(t *testing.T) {
	s, db, owner, desk, doctor := clinic(t)
	const endpoint = "/api/clinic/visits"
	details := object{"name": "Fictional Maple", "recordNumber": "EXAMPLE-632", "birthYear": 1984}
	in := object{"registration": details, "day": "2026-12-21"}
	check(t, desk.call("POST", endpoint, in), 400, nil)
	in["requestId"] = token(16)
	check(t, doctor.call("POST", endpoint, in), 403, nil)
	count := func(table string, want int) {
		t.Helper()
		var n int
		if err := db.DB.QueryRow("SELECT count(*) FROM " + table).Scan(&n); err != nil || n != want {
			t.Fatalf("%s count %d, expected %d: %v", table, n, want, err)
		}
	}
	// A failed link audit must roll back the registration, receipt and visit.
	if _, err := db.DB.Exec("ALTER TABLE audit_events ADD CONSTRAINT stop_issue CHECK (event NOT LIKE 'visit_link_issued %')"); err != nil {
		t.Fatal(err)
	}
	check(t, desk.call("POST", endpoint, in), 500, nil)
	count("patients", 0)
	count("visits", 0)
	count("visit_receipts", 0)
	count("audit_events WHERE event='patient_created'", 0)
	if _, err := db.DB.Exec("ALTER TABLE audit_events DROP CONSTRAINT stop_issue"); err != nil {
		t.Fatal(err)
	}
	responses := make(chan *httptest.ResponseRecorder, 2)
	for range 2 {
		go func() { responses <- desk.call("POST", endpoint, in) }()
	}
	var link visitLink
	var saved string
	for range 2 {
		w := <-responses
		var reply struct {
			VisitID, PatientID, Token, LinkVersion string
			AlreadyCreated                         bool
		}
		check(t, w, 200, &reply)
		if reply.AlreadyCreated {
			saved = reply.VisitID
			for _, key := range []string{"token", "url", "qr", "expiresAt", "linkVersion", "Maple", "632"} {
				if strings.Contains(w.Body.String(), key) {
					t.Fatal("receipt leaked link or name", key)
				}
			}
		} else {
			link = visitLink{reply.VisitID, reply.PatientID, reply.Token, reply.LinkVersion}
		}
	}
	if saved == "" || saved != link.VisitID || link.PatientID == "" || len(link.Token) != 64 {
		t.Fatal("missing unique receipt and link")
	}
	count("patients", 1)
	count("visits", 1)
	const search = "/api/clinic/registrations/search"
	var result struct{ Patients []struct{ ID string } }
	check(t, doctor.call("POST", search, object{"query": "Maple"}), 403, nil)
	check(t, desk.call("POST", search, object{"query": "EXAMPLE-632"}), 200, &result)
	if len(result.Patients) != 1 || result.Patients[0].ID != link.PatientID {
		t.Fatal("registration lookup lost record")
	}
	check(t, desk.call("POST", search, object{"query": "missing"}), 200, &result)
	if len(result.Patients) != 0 {
		t.Fatal("registration lookup ignored filter")
	}
	count("audit_events WHERE event LIKE '%Maple%' OR event LIKE '%EXAMPLE-632%'", 0)
	count("audit_events WHERE event='patient_created'", 1)
	count("audit_events WHERE event LIKE 'visit_link_issued %'", 1)
	count("audit_events WHERE event LIKE 'access visit_receipt %'", 1)
	check(t, owner.call("POST", endpoint, in), 409, nil)
	details["name"] = "Someone else"
	check(t, desk.call("POST", endpoint, in), 409, nil)
	details["name"] = "Fictional Maple"
	in["day"] = "2026-12-22"
	check(t, desk.call("POST", endpoint, in), 409, nil)
	in["day"] = "2026-12-21"
	in["patientId"] = link.PatientID
	check(t, desk.call("POST", endpoint, in), 400, nil)
	delete(in, "patientId")
	visitor := openVisit(t, s.Handler(), link.Token, nil)
	check(t, desk.call("POST", endpoint, in), 200, nil)
	check(t, visitor.call("GET", "/api/visit", nil), 200, nil)
	check(t, desk.call("DELETE", endpoint+"/"+link.VisitID+"/link", nil), 200, nil)
	check(t, desk.call("POST", endpoint, in), 200, nil)
	count("visits WHERE link_digest IS NOT NULL", 0)
	existing := object{"patientId": link.PatientID, "requestId": token(16), "day": "2026-12-22"}
	check(t, desk.call("POST", endpoint, existing), 200, nil)
	var receipt struct{ AlreadyCreated bool }
	check(t, desk.call("POST", endpoint, existing), 200, &receipt)
	if !receipt.AlreadyCreated {
		t.Fatal("existing registration was submitted twice")
	}
	count("patients", 1)
	count("visits", 2)
	count("visit_receipts", 2)
	if _, err := db.DeletePatient(t.Context(), 1, link.PatientID, "owner", "patient_deleted"); err != nil {
		t.Fatal(err)
	}
	check(t, desk.call("POST", endpoint, in), 409, nil)
	count("patients", 0)
	count("visits", 0)
	count("visit_receipts WHERE visit_id IS NULL", 2)
}
