package server

import (
	"testing"
	"time"

	"github.com/ctlplne/healthctl/internal/clinical"
)

func TestVisitReturnPostgres(t *testing.T) {
	s, db, owner, staff, _ := clinic(t)
	v := startVisit(t, staff, "Fictional visitor")
	visitor := openVisit(t, s.Handler(), v.Token, nil)
	request := agreedIntake(t, visitor)
	var first clinical.Encounter
	check(t, visitor.call("POST", "/api/visit/start", request), 200, &first)
	for key, value := range (object{"concern": "A different concern", "age": 49, "answeredBy": "carer", "urgentNow": true, "pregnancyRelated": true, "noticeVersion": "other", "consentVersion": "changed"}) {
		t.Run(key, func(t *testing.T) {
			changed := visitIntake()
			changed["consentVersion"] = request["consentVersion"]
			changed[key] = value
			check(t, visitor.call("POST", "/api/visit/start", changed), 409, nil)
			changed["requestId"] = request["requestId"]
			check(t, visitor.call("POST", "/api/visit/start", changed), 409, nil)
		})
	}
	selectProvider(t, owner, clinical.ProviderRef{Kind: "demo", Model: "replacement", Structured: "auto"})
	t.Run("destination", func(t *testing.T) {
		var resumed struct {
			Consent     VisitConsent
			Provider    clinical.ProviderRef
			EncounterID string
		}
		check(t, visitor.call("GET", "/api/visit", nil), 200, &resumed)
		if resumed.Provider != first.Provider || resumed.EncounterID != first.ID || resumed.Consent.Version != request["consentVersion"] || len(resumed.Consent.Lines) == 0 {
			t.Error("reopened visit did not retain its original disclosure")
		}
		s.ClinicName = "Changed clinic name"
		var later struct{ Consent VisitConsent }
		check(t, visitor.call("GET", "/api/visit", nil), 200, &later)
		if later.Consent.Version != request["consentVersion"] || len(later.Consent.Lines) != 0 {
			t.Error("changed notice shown as historical consent")
		}
	})
	var resumed clinical.Encounter
	check(t, visitor.call("POST", "/api/visit/start", request), 200, &resumed)
	if resumed.ID != first.ID || resumed.Provider != first.Provider || resumed.Revision != first.Revision {
		t.Fatal("duplicate intake changed the saved history")
	}
	var starts int
	if err := db.DB.QueryRow("SELECT count(*) FROM audit_events WHERE event='visit_history_started' AND encounter_id=$1", first.ID).Scan(&starts); err != nil || starts != 1 {
		t.Fatalf("starts %d: %v", starts, err)
	}
	if _, err := db.DB.Exec("UPDATE encounters SET create_request='older-version' WHERE id=$1", first.ID); err != nil {
		t.Fatal(err)
	}
	check(t, visitor.call("POST", "/api/visit/start", request), 409, nil)
	check(t, visitor.call("GET", "/api/encounters/"+first.ID, nil), 200, nil)
}

func TestVisitPassiveSessionPostgres(t *testing.T) {
	s, db, _, staff, _ := clinic(t)
	link := startVisit(t, staff, "Fictional visitor")
	visitor := openVisit(t, s.Handler(), link.Token, nil)
	last := func() time.Time {
		var at time.Time
		if err := db.DB.QueryRow("SELECT last_seen FROM sessions WHERE visit_id=$1", link.VisitID).Scan(&at); err != nil {
			t.Fatal(err)
		}
		return at
	}
	before := last()
	var info struct {
		Authenticated    bool
		Role, ActorScope string
	}
	check(t, visitor.call("GET", "/api/session?passive=1", nil), 200, &info)
	if !info.Authenticated || info.Role != "patient" || info.ActorScope == "" || !last().Equal(before) {
		t.Fatal("passive sign-in check failed or extended the session")
	}
	check(t, visitor.call("GET", "/api/session", nil), 200, nil)
	if !last().After(before) {
		t.Fatal("ordinary session lookup no longer records activity")
	}
	check(t, visitor.call("POST", "/api/logout", object{}), 200, nil)
	check(t, visitor.call("GET", "/api/session?passive=1", nil), 200, &info)
	if info.Authenticated || info.ActorScope != "" {
		t.Fatal("signed out visit still active")
	}
	check(t, visitor.call("GET", "/api/visit", nil), 401, nil)
	again := openVisit(t, s.Handler(), link.Token, nil)
	check(t, again.call("GET", "/api/visit", nil), 200, nil)
	if _, err := db.DB.Exec("UPDATE sessions SET last_seen=now()-interval '1 day' WHERE visit_id=$1", link.VisitID); err != nil {
		t.Fatal(err)
	}
	check(t, again.call("GET", "/api/session?passive=1", nil), 200, &info)
	if info.Authenticated {
		t.Fatal("idle sign-in revived")
	}
}
