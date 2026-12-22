package server

import (
	"fmt"
	"strings"
	"testing"

	"github.com/ctlplne/healthctl/internal/store"
)

func TestAuditIntegrityPostgres(t *testing.T) {
	s, db, owner, desk, doctor := clinic(t)
	path := "/api/clinic/audit/"
	for _, actor := range []caller{desk, doctor} {
		check(t, actor.call("GET", path+"export", nil), 403, nil)
		check(t, actor.call("POST", path+"verify", object{}), 403, nil)
	}
	var initial store.AuditResult
	check(t, owner.call("POST", path+"verify", object{}), 200, &initial)
	if initial.Count < 1 || initial.Checkpoint == "" || len(initial.Events) != 0 {
		t.Fatal(initial)
	}
	v := startVisit(t, desk, "Fictional Patient")
	exported := owner.call("GET", fmt.Sprintf("%sexport?after=%d", path, initial.Count), nil)
	check(t, exported, 200, nil)
	raw := exported.Body.String()
	for _, x := range []string{v.VisitID, v.PatientID, v.Token, "Fictional Patient", "SYN-001", "synthetic-desk", "provider_selected", "encounterId"} {
		if strings.Contains(raw, x) {
			t.Fatal("non-minimal export")
		}
	}
	if !strings.Contains(raw, "patient_created") || !strings.Contains(raw, "checkpoint") || exported.Header().Get("Content-Type") != "application/x-ndjson" {
		t.Fatal(raw)
	}
	check(t, owner.call("POST", path+"verify", object{"checkpoint": initial.Checkpoint + "0"}), 409, nil)
	check(t, owner.call("POST", path+"verify", object{"checkpoint": initial.Checkpoint}), 200, nil)
	if _, err := db.DB.Exec("UPDATE audit_events SET event='edited' WHERE owner_id=1"); err == nil {
		t.Fatal("history editable")
	}
	if _, err := db.DB.Exec("DELETE FROM audit_events WHERE owner_id=1 AND event='patient_created'"); err == nil {
		t.Fatal("unrelated audit deletion")
	}
	user := openVisit(t, s.Handler(), v.Token, nil)
	check(t, user.call("POST", "/api/visit/start", agreedIntake(t, user)), 200, nil)
	check(t, owner.call("DELETE", "/api/clinic/patients/"+v.PatientID, nil), 200, nil)
	var removed int
	if err := db.DB.QueryRow("SELECT count(*) FROM audit_chain WHERE removed").Scan(&removed); err != nil || removed < 1 {
		t.Fatal("missing deletion record", err)
	}
	check(t, owner.call("POST", path+"verify", object{"checkpoint": initial.Checkpoint}), 200, nil)
	if _, err := db.DB.Exec("UPDATE audit_chain SET digest=repeat('0',64) WHERE position=1"); err != nil {
		t.Fatal(err)
	}
	check(t, owner.call("GET", path+"export", nil), 409, nil)
	check(t, owner.call("POST", path+"verify", object{}), 409, nil)
}
