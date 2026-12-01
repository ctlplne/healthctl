package clinical

import (
	"strings"
	"testing"
)

func askTopic(t *testing.T, e *Encounter, id string) backgroundTopic {
	t.Helper()
	topic := backgroundByID(id)
	if topic == nil {
		t.Fatalf("no topic %s", id)
	}
	e.askBackground(*topic)
	return *topic
}

// Medicines and allergies are answered as entries with separate fields. The
// app writes them out as the answer, keeps the fields and records a finding
// for each entry itself.
func TestStructuredEntriesBecomeFindings(t *testing.T) {
	e := guided(t, "I have a headache.")
	askTopic(t, e, "medicines")
	if len(e.QuestionSource.Fields) != 5 || !e.QuestionSource.Fields[0].Required {
		t.Fatalf("medicine fields: %+v", e.QuestionSource.Fields)
	}
	before := len(e.Facts)
	apply(t, e, Command{Action: "answer", Entries: []map[string]string{
		{"name": "Fictional blue tablet", "dose": "500 mg", "how_often": "twice a day", "since": "2021", "missed": "about once a week"},
		{"name": "Vitamin D"},
	}})
	a := e.Answers[len(e.Answers)-1]
	want := "Name: Fictional blue tablet. Dose: 500 mg. How often: twice a day. Since when: 2021. Missed doses: about once a week.\nName: Vitamin D."
	if a.Text != want || len(a.Entries) != 2 || a.Disposition != "provided" {
		t.Fatalf("answer text or fields: %q %+v", a.Text, a.Entries)
	}
	got := e.Facts[before:]
	if len(got) != 2 || got[0].Concept != "Fictional blue tablet · dose: 500 mg · how often: twice a day · since when: 2021 · missed doses: about once a week" ||
		got[1].Concept != "Vitamin D" || got[0].Status != "reported_present" || got[0].Subject != "self" || !strings.Contains(a.Text, got[0].Quote) {
		t.Fatalf("entry findings: %+v", got)
	}
	if e.factCategory(got[0].FindingProposal) != "medication" {
		t.Fatal("a medicine entry must be listed with medicines")
	}
	if e.Pending != "" || e.Question != backgroundByID("allergies").question {
		t.Fatalf("the next topic must follow without a model call: %q pending=%q", e.Question, e.Pending)
	}
	if ReasonOf(validateFinding(e.inputHistory("interview"), FindingProposal{Evidence: Evidence{a.ID, "Vitamin D"}, Concept: "Vitamin D", Status: "reported_present", Subject: "self"})) != ReasonScreenAnswer {
		t.Fatal("the model added a finding to entries the app recorded")
	}
	apply(t, e, Command{Action: "answer", Entries: []map[string]string{{"substance": "Fictional antibiotic", "reaction": "an itchy rash"}}})
	f := e.Facts[len(e.Facts)-1]
	if f.Concept != "Allergy to Fictional antibiotic · what happened: an itchy rash" || e.factCategory(f.FindingProposal) != "allergy" {
		t.Fatalf("allergy entry: %+v", f)
	}
}

func TestStructuredEntriesAreChecked(t *testing.T) {
	cases := map[string]Command{
		"missing name":      {Action: "answer", Entries: []map[string]string{{"dose": "500 mg"}}},
		"unknown field":     {Action: "answer", Entries: []map[string]string{{"name": "X", "colour": "blue"}}},
		"words and fields":  {Action: "answer", Text: "I take X", Entries: []map[string]string{{"name": "X"}}},
		"field with a line": {Action: "answer", Entries: []map[string]string{{"name": "X\nY"}}},
		"too long":          {Action: "answer", Entries: []map[string]string{{"name": strings.Repeat("x", maxEntryValue+1)}}},
	}
	for name, c := range cases {
		e := guided(t, "I have a headache.")
		askTopic(t, e, "medicines")
		if err := e.Apply(c, "112"); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	e := guided(t, "I have a headache.")
	askTopic(t, e, "conditions")
	if err := e.Apply(Command{Action: "answer", Entries: []map[string]string{{"name": "X"}}}, "112"); err == nil {
		t.Error("a question without fields accepted entries")
	}
	// A structured entry is screened like typed words.
	e = guided(t, "I have a headache.")
	askTopic(t, e, "allergies")
	apply(t, e, Command{Action: "answer", Entries: []map[string]string{{"substance": "peanuts", "reaction": "my throat is closing right now"}}})
	if !e.hasWarning() {
		t.Fatal("an urgent phrase in a field must warn")
	}
}

// The periods and pregnancy topics are asked only after the user says they apply.
func TestPeriodTopicsNeedTheUserToOptIn(t *testing.T) {
	for answer, want := range map[string]bool{"Yes, they apply to me": true, "No, they do not apply to me.": false, "Skip this question": false, "Not sure": false} {
		e := guided(t, "I have a headache.")
		gate := askTopic(t, e, "periods_apply")
		if len(e.Choices) != 2 || e.Choices[0] != "Yes, they apply to me" || e.Choices[1] != gate.none {
			t.Fatalf("the opt-in question needs both answers: %v", e.Choices)
		}
		before := len(e.completeness().Sections[3].Open) + e.completeness().Sections[3].Answered
		apply(t, e, Command{Action: "answer", Text: answer})
		asked := false
		for _, topic := range e.remainingBackground() {
			asked = asked || topic.requires == "periods_apply"
		}
		if asked != want {
			t.Errorf("%q: period topics asked=%v, want %v", answer, asked, want)
		}
		after := e.completeness().Sections[3].Expected
		if want && after != before+3 || !want && after != before {
			t.Errorf("%q: the count expects %d background items, was %d", answer, after, before)
		}
	}
}
