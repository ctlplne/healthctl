package server

import (
	"testing"

	"github.com/ctlplne/healthctl/internal/clinical"
)

func TestNoticeListsPostgres(t *testing.T) {
	s, _, owner, desk, doctor := clinic(t)
	const phrase = "मुझे खांसी है"
	cfg := clinical.ProviderRef{Kind: "demo", Model: "synthetic", Structured: "auto"}
	personal := intake(cfg, phrase)
	var journal clinical.Encounter
	check(t, owner.call("POST", "/api/encounters", personal), 200, &journal)
	var list struct {
		Encounters []struct{ ID, Warning string }
	}
	check(t, owner.call("GET", "/api/encounters", nil), 200, &list)
	if len(list.Encounters) != 1 || list.Encounters[0].ID != journal.ID || list.Encounters[0].Warning != "language" {
		t.Fatal("personal language limitation was missing or misclassified")
	}

	user := openVisit(t, s.Handler(), startVisit(t, desk, "Fictional April").Token, nil)
	in := agreedIntake(t, user)
	in["concern"], in["urgentNow"] = phrase, true
	var e clinical.Encounter
	check(t, user.call("POST", "/api/visit/start", in), 200, &e)
	var day struct {
		Visits []struct {
			EncounterID string
			Warnings    []clinical.Warning
		}
	}
	check(t, doctor.call("GET", "/api/clinic/day", nil), 200, &day)
	if len(day.Visits) != 1 || day.Visits[0].EncounterID != e.ID || len(day.Visits[0].Warnings) != 2 {
		t.Fatal("assigned visit did not carry both notices")
	}
	kinds := map[string]bool{}
	for _, w := range day.Visits[0].Warnings {
		if !w.Active || w.Message == "" {
			t.Fatal("changed active warning")
		}
		kinds[w.DisplayKind()] = true
	}
	if !kinds["emergency"] || !kinds["language"] {
		t.Fatal("lost emergency or language notice")
	}

	var admin struct{ Visits []map[string]any }
	check(t, desk.call("GET", "/api/clinic/day", nil), 200, &admin)
	if len(admin.Visits) != 1 {
		t.Fatal("missing front desk status")
	}
	for _, k := range []string{"warnings", "encounterId", "concern"} {
		if _, ok := admin.Visits[0][k]; ok {
			t.Error("clinical information in desk list", k)
		}
	}
	check(t, owner.call("GET", "/api/encounters", nil), 200, &list)
	if len(list.Encounters) != 1 || list.Encounters[0].ID != journal.ID {
		t.Fatal("visit appeared in journal")
	}
}
