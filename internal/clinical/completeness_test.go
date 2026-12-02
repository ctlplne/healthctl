package clinical

import (
	"strings"
	"testing"
)

func section(t *testing.T, c *Completeness, name string) CompletenessSection {
	t.Helper()
	for _, s := range c.Sections {
		if s.Name == name {
			return s
		}
	}
	t.Fatalf("no %q section in %+v", name, c.Sections)
	return CompletenessSection{}
}

func TestCompletenessCountsEveryExpectedItem(t *testing.T) {
	e := guided(t, "I have a headache.")
	c := e.Completeness
	if c == nil || !c.Full || c.NoChecklist || c.Version != CompletenessVersion {
		t.Fatalf("a full headache interview must be counted: %+v", c)
	}
	details, safety := section(t, c, "Details of the concern"), section(t, c, "Safety questions")
	if details.Expected != len(completeness["headache"]) || safety.Expected != len(redFlags["headache"]) {
		t.Fatalf("expected items must match the checklist: %+v %+v", details, safety)
	}
	if got := section(t, c, "Background").Expected; got != len(openTopics()) {
		t.Fatalf("background expects %d topics, want %d", got, len(openTopics()))
	}
	if got := section(t, c, "Other symptoms").Expected; got != len(bodySystems) {
		t.Fatalf("other symptoms expects %d systems, want %d", got, len(bodySystems))
	}
	sum := 0
	for _, s := range c.Sections {
		if s.Answered+s.Declined+s.NotAsked != s.Expected || len(s.Open) != s.Declined+s.NotAsked {
			t.Fatalf("section does not add up: %+v", s)
		}
		sum += s.Expected
	}
	if c.Expected != sum || c.Answered+c.Declined+c.NotAsked != c.Expected {
		t.Fatalf("totals do not add up: %+v", c)
	}
	if !strings.Contains(c.Summary, "does not measure how good the history is") || !strings.Contains(c.Summary, "not been clinically reviewed") {
		t.Fatalf("the summary must say what the count is not: %q", c.Summary)
	}
}

// A "not sure" or a skip is counted as asked and not answered, never as covered.
func TestCompletenessSeparatesDeclinedFromAnswered(t *testing.T) {
	e := guided(t, "I have a headache.")
	before := *e.completeness()
	add := func(key, pathway, question, text string) {
		e.Answers = append(e.Answers, Answer{ID: id("a", len(e.Answers)), Kind: "reply", Active: true, Question: question, Text: text,
			Disposition: responseDisposition(text, question), QuestionSource: &QuestionSource{Key: key, Pathway: pathway}})
	}
	add("intent:onset", "headache", "When did this start?", "Yesterday")
	add("intent:course", "headache", "How has this changed since it started?", "Not sure")
	add("red_flag:headache:sudden", "headache", redFlags["headache"][0].question, "No")
	add("red_flag:headache:neck", "headache", redFlags["headache"][1].question, "Not sure")
	add("background", "", backgroundTopics[0].question, backgroundTopics[0].none)
	add("background", "", backgroundTopics[1].question, "Skip this question")
	add(systemsPrefix+"chest", "", systemsQuestion, "Cough")
	add(systemsPrefix+"urinary", "", systemsQuestion, systemsNone)
	add(systemsPrefix+"nerves", "", systemsQuestion, "Not sure")
	c := e.completeness()
	check := func(name string, answered, declined int) {
		s, b := section(t, c, name), section(t, &before, name)
		if s.Answered-b.Answered != answered || s.Declined-b.Declined != declined {
			t.Errorf("%s: answered +%d declined +%d, want +%d +%d", name, s.Answered-b.Answered, s.Declined-b.Declined, answered, declined)
		}
	}
	check("Details of the concern", 1, 1)
	check("Safety questions", 1, 1)
	check("Background", 1, 1)
	check("Other symptoms", 2, 1)
	open := strings.Join(section(t, c, "Safety questions").Open, "\n")
	if !strings.Contains(open, "Asked, not answered: "+redFlags["headache"][1].question) {
		t.Fatalf("a declined safety question must be listed: %q", open)
	}
}

func TestCompletenessSaysWhenThereIsNoChecklistOrAShortVisit(t *testing.T) {
	e := guided(t, "I keep getting hiccups.")
	c := e.Completeness
	if c == nil || !c.NoChecklist || section(t, c, "Details of the concern").Expected != 0 || !strings.Contains(c.Summary, "no checklist for this kind of concern") {
		t.Fatalf("a concern without a checklist must say so: %+v", c)
	}
	short := guided(t, "I have a headache.")
	short.Focused = true
	sc := short.completeness()
	if sc.Full || len(sc.Sections) != 4 || !strings.Contains(sc.Summary, "not a full interview") {
		t.Fatalf("a short visit must leave out the wider sections and say so: %+v", sc)
	}
	for _, s := range sc.Sections {
		if s.Name == "Background" && s.Expected != 4 {
			t.Fatalf("a short visit expects the four core topics, got %d", s.Expected)
		}
	}
	out := guided(t, "I have a headache.")
	out.ScopeReason = "outside scope"
	if out.completeness() != nil {
		t.Fatal("an out-of-scope encounter has no count")
	}
}

// The app, not the model, decides when its own checklist is finished. A model
// that says it has too little to go on must not end the interview while the
// app still has questions of its own to ask.
func TestInsufficientDoesNotSkipTheAppsQuestions(t *testing.T) {
	for _, action := range []string{"review", "insufficient"} {
		e := guided(t, "I have had a cough since Monday and it is getting worse.")
		apply(t, e, Command{Action: "answer", Text: "It is hard to climb stairs."})
		asked := 0
		for e.State == "interviewing" && asked < 100 {
			if e.PendingTask() == "interview" {
				p := Proposal{Action: action}
				if action == "insufficient" {
					p.Outstanding = []string{"More detail is needed."}
				}
				turn(t, e, p)
				continue
			}
			if e.Question == "" {
				t.Fatalf("%s: interviewing with no question and no pending task", action)
			}
			apply(t, e, Command{Action: "answer", Text: "I am not sure."})
			asked++
		}
		c := e.ForDisplay().Completeness
		if e.State != "history_review" || c == nil || c.NotAsked != 0 || asked < 20 {
			t.Fatalf("%s: the interview ended in %s after %d app questions with %+v", action, e.State, asked, c)
		}
	}
}
