package clinical

import (
	"strings"
	"testing"
)

func familyTopic(t *testing.T) backgroundTopic {
	t.Helper()
	for _, topic := range backgroundTopics {
		if topic.family {
			return topic
		}
	}
	t.Fatal("no family topic")
	return backgroundTopic{}
}

// An answer to the family-history question is about relatives. It must not
// warn about the user, open a checklist, or become the user's own finding.
func TestFamilyAnswersAreAboutRelatives(t *testing.T) {
	topic := familyTopic(t)
	family := Answer{ID: "a9", Kind: "reply", Active: true, Question: topic.question, Text: "Stroke and a bad cough. My mother has diabetes."}
	if sourceOf(family) != aboutFamily {
		t.Fatal("the family question must mark its answers")
	}
	if got := screenText(family.Text, sourceOf(family)); len(got) != 0 {
		t.Fatalf("a relative's stroke warned about the user: %+v", got)
	}
	if len(screenText("Stroke.", fromUser)) == 0 {
		t.Fatal("test setup: the same word must warn in the user's own answer")
	}
	if len(matchPathways([]Answer{family}, "adult")) != 0 {
		t.Fatal("a relative's cough opened the user's cough checklist")
	}
	at := strings.Index(family.Text, "Stroke")
	if !analyzeSpan(family.Text, at, at+len("Stroke"), aboutFamily).Other {
		t.Fatal("a bare condition in a family answer must read as someone else's")
	}
	// The user's own statement in that box is still theirs.
	own := "My father had a stroke. I have chest pain right now."
	at = strings.Index(own, "chest pain")
	if analyzeSpan(own, at, at+len("chest pain"), aboutFamily).Other {
		t.Fatal("a first-person statement in the family box must still be the user's")
	}
	if len(screenText(own, aboutFamily)) == 0 {
		t.Fatal("the user's own chest pain in the family box must still warn")
	}
	if topic.subject() != "family" || backgroundTopics[0].subject() != "self" {
		t.Fatal("only the family topic is about relatives")
	}
}

func TestExtendedTopicsOnlyInAFullInterview(t *testing.T) {
	full := guided(t, "I have a headache.")
	if got := len(full.remainingBackground()); got != len(openTopics()) {
		t.Fatalf("a full interview asks every open topic, got %d of %d", got, len(openTopics()))
	}
	short := guided(t, "I have a headache.")
	short.Focused = true
	for _, topic := range short.remainingBackground() {
		if topic.extended {
			t.Fatalf("a short interview must not ask %s", topic.id)
		}
	}
	if short.askNextSystem() {
		t.Fatal("a short interview must not start the review of systems")
	}
	full.askBackground(familyTopic(t))
	if !strings.HasPrefix(full.QuestionSource.Section, "Background · Family (") {
		t.Fatalf("section label missing: %q", full.QuestionSource.Section)
	}
}

func systemsAnswer(e *Encounter, id, text string) Answer {
	a := Answer{ID: id2("a", len(e.Answers)), Kind: "reply", Active: true, Question: systemsQuestion, Text: text,
		Disposition: responseDisposition(text, systemsQuestion), QuestionSource: &QuestionSource{Key: systemsPrefix + id}}
	e.Answers = append(e.Answers, a)
	return a
}

func id2(prefix string, n int) string { return id(prefix, n) }

func TestTickedSystemsBecomeFindings(t *testing.T) {
	e := guided(t, "I have a headache.")
	before := len(e.Facts)
	a := systemsAnswer(e, "chest", "Cough, Palpitations")
	if !e.recordSystems(a) || !tickedSystems(a) {
		t.Fatal("ticked symptoms were not recorded")
	}
	got := e.Facts[before:]
	if len(got) != 2 || got[0].Concept != "Cough" || got[1].Concept != "Palpitations" || got[0].Status != "reported_present" || got[0].Subject != "self" || got[0].Quote != "Cough" {
		t.Fatalf("ticked findings: %+v", got)
	}
	// A ticked symptom is listed for the doctor but opens no checklist.
	for _, p := range matchPathways(e.Answers, "adult") {
		if p.ID == "respiratory" {
			t.Fatal("a ticked cough opened the cough checklist")
		}
	}
	before = len(e.Facts)
	none := systemsAnswer(e, "urinary", systemsNone)
	if none.Disposition != "none" || !e.recordSystems(none) {
		t.Fatalf("none of these: %+v", none)
	}
	if f := e.Facts[len(e.Facts)-1]; len(e.Facts) != before+1 || f.Status != "explicitly_denied" || !strings.HasPrefix(f.Concept, "Urinary: none of ") {
		t.Fatalf("none-of-these finding: %+v", f)
	}
	for _, w := range e.Warnings {
		if w.Active && w.Evidence.AnswerID == none.ID {
			t.Fatal("a none-of-these answer raised a warning")
		}
	}
	// The user's own words in that box are an ordinary reply for the model.
	own := systemsAnswer(e, "nerves", "My hands shake in the morning")
	if tickedSystems(own) || e.recordSystems(own) {
		t.Fatal("free text must not be recorded as ticked symptoms")
	}
	// The model may not add findings to an answer the app recorded itself.
	in := e.inputHistory("interview")
	err := validateFinding(in, FindingProposal{Evidence: Evidence{a.ID, "Cough"}, Concept: "Cough", Status: "reported_present", Subject: "self"})
	if ReasonOf(err) != ReasonScreenAnswer {
		t.Fatalf("the model added a finding to a ticked answer: %v", err)
	}
}

// Ticking an urgent symptom is a report like any other: it goes through the
// urgent screen exactly as the typed words would.
func TestTickedSymptomsAreScreened(t *testing.T) {
	for _, sys := range bodySystems {
		for _, item := range sys.items {
			typed := len(screenText(item, fromUser)) > 0
			e := guided(t, "I have a headache.")
			e.QuestionSource = &QuestionSource{Key: systemsPrefix + sys.id, Multiple: true}
			e.Question, e.State, e.Pending = systemsQuestion, "interviewing", ""
			apply(t, e, Command{Action: "answer", Text: item})
			warned := false
			for _, w := range e.Warnings {
				warned = warned || w.Active
			}
			if typed != warned {
				t.Errorf("%s: typed words warn=%v but the tick warns=%v", item, typed, warned)
			}
		}
	}
}

func TestBackgroundContentChecks(t *testing.T) {
	raw, err := contentFiles.ReadFile("content/background.json")
	if err != nil {
		t.Fatal(err)
	}
	good := string(raw)
	if _, err := parseBackground(raw); err != nil {
		t.Fatalf("shipped file rejected: %v", err)
	}
	cases := map[string][2]string{
		"unknown field":                 {`"version":`, `"extra": 1, "version":`},
		"medicines not first":           {`"id": "medicines"`, `"id": "medicine"`},
		"unknown subject":               {`"subject": "family"`, `"subject": "neighbour"`},
		"topic that is not a question":  {`What allergies do you know you have?`, `Allergies.`},
		"review without reviewer":       {`"status": "development"`, `"status": "reviewed"`},
		"symptom with a comma":          {`"Night sweats"`, `"Night sweats, chills"`},
		"repeated symptom":              {`"Night sweats"`, `"Fever"`},
		"none answer listed as symptom": {`"Night sweats"`, `"None of these"`},
	}
	for name, c := range cases {
		if !strings.Contains(good, c[0]) {
			t.Fatalf("%s: test setup does not apply", name)
		}
		if _, err := parseBackground([]byte(strings.Replace(good, c[0], c[1], 1))); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	sheet := ReviewSheet()
	for _, want := range []string{"## Background questions", "## Review of systems", "full interview only", "Chest and heart"} {
		if !strings.Contains(sheet, want) {
			t.Errorf("review sheet is missing %q", want)
		}
	}
}
