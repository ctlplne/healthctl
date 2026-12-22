package server

import "testing"

func TestRestoreReviewPostgres(t *testing.T) {
	s, db, owner, desk, _ := clinic(t)
	v := startVisit(t, desk, "Fictional record")
	ctx := t.Context()
	withoutLink := startVisit(t, desk, "Fictional withdrawn")
	check(t, desk.call("DELETE", "/api/clinic/visits/"+withoutLink.VisitID+"/link", nil), 200, nil)
	before := []assignmentSnapshot{assignmentOnDay(t, owner, v.VisitID), assignmentOnDay(t, owner, withoutLink.VisitID)}
	after := map[string]string{}
	if pending, err := db.CheckRestore(ctx); err != nil || pending {
		t.Fatal(err)
	}
	if _, err := db.DB.Exec(`INSERT INTO model_jobs(owner_id,encounter_id,task,revision,status) VALUES (1,$1,'assessment',2,'queued')`, v.VisitID); err != nil {
		t.Fatal(err)
	}
	if err := db.MarkRestore(ctx); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		pending, err := db.CheckRestore(ctx)
		if err != nil || !pending {
			t.Fatal("review missing", err)
		}
		s.ReviewPending.Store(pending)
		for _, prior := range before {
			current, err := db.Visit(ctx, 1, prior.VisitID)
			if err != nil || current.AssignmentVersion == "" || current.AssignmentVersion == prior.AssignmentVersion || current.Clinician != prior.ClinicianID || current.Observer != prior.ObserverID {
				t.Fatal("restore failed to invalidate the assignment form or changed existing access", err)
			}
			if last := after[prior.VisitID]; last != "" && current.AssignmentVersion != last {
				t.Fatal("restore repeated on startup")
			}
			after[prior.VisitID] = current.AssignmentVersion
		}
	}
	var cleared bool
	if err := db.DB.QueryRow(`SELECT NOT EXISTS(SELECT 1 FROM visits WHERE link_digest IS NOT NULL OR link_expires_at IS NOT NULL) AND NOT EXISTS(SELECT 1 FROM sessions) AND NOT EXISTS(SELECT 1 FROM model_jobs WHERE status<>'superseded')`).Scan(&cleared); err != nil || !cleared {
		t.Fatal(err)
	}
	check(t, owner.call("GET", "/api/clinic/accounts", nil), 401, nil)
	check(t, desk.call("POST", "/api/login", object{"username": "synthetic-desk", "password": staffPassword}), 401, nil)
	check(t, desk.call("POST", "/api/visit/open", object{"token": v.Token}), 423, nil)
	owner = signIn(t, s.Handler(), "synthetic-owner", "A synthetic owner password!", "owner")
	check(t, owner.call("POST", "/api/encounters", object{}), 423, nil)
	check(t, owner.call("POST", "/api/settings/test", object{}), 423, nil)
	check(t, owner.call("GET", "/api/clinic/audit/export", nil), 423, nil)
	check(t, owner.call("DELETE", "/api/clinic/patients/"+v.PatientID, nil), 200, nil)
	path := "/api/installation/reconciled"
	check(t, owner.call("POST", path, object{"deletions": true}), 400, nil)
	check(t, owner.call("POST", path, object{"deletions": true, "accounts": true, "retention": true}), 200, nil)
	check(t, owner.call("GET", "/api/clinic/accounts", nil), 401, nil)
	if pending, err := db.CheckRestore(ctx); err != nil || pending {
		t.Fatal(err)
	}
	signIn(t, s.Handler(), "synthetic-desk", staffPassword, "staff")
}
