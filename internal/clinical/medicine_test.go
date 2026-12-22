package clinical

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/ctlplne/healthctl/internal/medicines"
)

func TestMedicineOrigin(t *testing.T) {
	e := guided(t, "I have a headache.")
	askTopic(t, e, "medicines")
	words := "Example Orchid Amber"
	selected := medicines.Fixture.Match(words)[1]
	cmd := Command{Action: "answer", Entries: []map[string]string{{"name": words, "selection": "forged"}}}
	if e.Apply(cmd, "") == nil {
		t.Fatal("unverified selection")
	}
	cmd.Entries[0]["selection"] = selected.Choice
	apply(t, e, cmd)
	a := e.Answers[len(e.Answers)-1]
	f := e.Facts[len(e.Facts)-1]
	if a.Text != "Name: "+words+"." || a.Entries[0]["selection"] != "" || f.Quote != a.Text || f.Medicine == nil || f.Medicine.ProductID != selected.ID || !strings.Contains(f.Medicine.Description, selected.Label) {
		t.Fatal(a, f)
	}
	for _, v := range e.inputHistory("interview").Facts {
		if v.Medicine != nil {
			t.Fatal("local metadata leaked")
		}
	}
	apply(t, e, Command{Action: "correct_fact", FactID: f.ID, Text: "A different fictional product", Concept: "Other product", Status: "reported_present", Subject: "self"})
	for _, v := range e.Facts {
		if v.Active && v.Medicine != nil {
			t.Fatal("correction retained match")
		}
	}
}

func TestPrivateMedicineChecks(t *testing.T) {
	e := guided(t, "A fictional visit.")
	askTopic(t, e, "medicines")
	var entries []map[string]string
	for _, name := range []string{"Example Orchid Amber", "Example Orchid Indigo", "Example Orchid Jade", "Example Orchid Coral", "Example Orchid Amber"} {
		matches := medicines.Fixture.Match(name)
		i := 0
		if len(entries) == 4 {
			i = 1
			name += " "
		}
		entries = append(entries, map[string]string{"name": name, "selection": matches[i].Choice})
	}
	entries[4]["dose"] = "different entry"
	entries = append(entries, map[string]string{"name": "Unmatched"})
	apply(t, e, Command{Action: "answer", Entries: entries})
	apply(t, e, Command{Action: "answer", Entries: []map[string]string{{"substance": "demo family"}, {"substance": "demo lime"}}})
	e.Pending = ""
	e.State = StateHistoryReview
	apply(t, e, Command{Action: "confirm"})
	if len(e.PrivateChecks) != 1 {
		t.Fatal("missing snapshot")
	}
	checks := e.PrivateChecks[0]
	if checks.Checked != 5 || len(checks.Unchecked) != 1 || checks.Stale || checks.Truncated {
		t.Fatal(checks)
	}
	seen := map[string]bool{}
	for _, v := range checks.Findings {
		if v.Source == "" || v.Quote == "" || v.Left == v.Right || e.fact(v.Left) == nil || e.fact(v.Right) == nil {
			t.Fatal(v)
		}
		seen[v.Kind+"/"+v.Severity] = true
	}
	for _, k := range []string{"duplicate/check", "reported allergy/check", "reported class/check", "pair/serious", "pair/check"} {
		if !seen[k] {
			t.Fatal(k, checks)
		}
	}
	b, err := EncodeEncounter(e)
	if err != nil {
		t.Fatal(err)
	}
	restored, err := DecodeEncounter(b)
	if err != nil || len(restored.PrivateChecks) != 1 {
		t.Fatal(err)
	}
	raw, err := json.Marshal(restored)
	if err != nil || strings.Contains(string(raw), "privateMedicineChecks") || strings.Contains(string(raw), "Fictional pair test") {
		t.Fatal("private findings escaped")
	}
	restored.changed()
	if !restored.PrivateChecks[0].Stale {
		t.Fatal("no invalidation")
	}
}
