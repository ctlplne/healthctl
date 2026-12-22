package server

import (
	"io"
	"testing"
	"time"

	"github.com/ctlplne/healthctl/internal/clinical"
)

func TestDraftResponseScreens(t *testing.T) {
	s := &Server{Emergency: "Fictional emergency line 000."}
	out := s.draftResponse("I have crushing chest pain right now.", "local")
	w, ok := out["warning"].(clinical.ScreenResult)
	if !ok || w.Level != "emergency" || w.Quote == "" || w.PolicyVersion != clinical.PolicyVersion {
		t.Fatalf("dictation draft was not screened: %+v", out)
	}
	if _, found := s.draftResponse("My nose is runny.", "local")["warning"]; found {
		t.Fatal("routine draft raised a warning")
	}
}

func TestDiarySaveScreensPostgres(t *testing.T) {
	db, _, _ := testStore(t)
	s := newTestServer(db, io.Discard)
	c := caller{h: s.Handler()}
	c.signup(t)
	var saved clinical.DiaryEntry
	body := object{"id": "diary-urgent-0001", "text": "It happened again and I can't breathe.", "onset": time.Now().UTC().Add(-10 * time.Minute).Format(time.RFC3339), "approximate": false,
		"warning": object{"level": "check", "quote": "forged", "message": "forged", "policyVersion": "forged"}}
	check(t, c.call("POST", "/api/diary", body), 200, &saved)
	if saved.Warning == nil || saved.Warning.Level != "emergency" || saved.Warning.Quote == "forged" {
		t.Fatalf("diary save was not screened by the application: %+v", saved.Warning)
	}
	var entries []clinical.DiaryEntry
	check(t, c.call("GET", "/api/diary", nil), 200, &entries)
	if len(entries) != 1 || entries[0].Warning == nil {
		t.Fatal("the stored diary entry lost its warning")
	}
	body["id"], body["text"] = "diary-mixed-0001", "Mujhe bukhar hai. I have crushing chest pain."
	body["warning"] = object{"languageQuote": "forged", "rule": "forged"}
	check(t, c.call("POST", "/api/diary", body), 200, &saved)
	if saved.Warning == nil || saved.Warning.Level != "emergency" || saved.Warning.LanguageQuote != "Mujhe" || saved.Warning.Rule != "reported_warning" {
		t.Fatal("language limitation missing from mixed entry")
	}
	check(t, c.call("GET", "/api/diary", nil), 200, &entries)
	if len(entries) != 2 {
		t.Fatal("expected two entries")
	}
	seen := false
	for _, item := range entries {
		if item.ID == saved.ID && item.Warning != nil && *item.Warning == *saved.Warning {
			seen = true
		}
	}
	if !seen {
		t.Fatal("stored diary changed the compound warning")
	}
	// A retry is the same submission even when today's local contact or
	// the policy metadata differ. Preserve the earlier warning exactly.
	s.Emergency = "Fictional new reception"
	var retry clinical.DiaryEntry
	check(t, c.call("POST", "/api/diary", body), 200, &retry)
	if retry.Warning == nil || *retry.Warning != *saved.Warning || retry.Recorded != saved.Recorded {
		t.Fatal("retry changed original warning")
	}
	body["urgentNow"] = true
	check(t, c.call("POST", "/api/diary", body), 409, nil)
}
