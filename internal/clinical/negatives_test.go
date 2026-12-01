package clinical

import (
	"strings"
	"testing"
)

func askRelated(t *testing.T, e *Encounter) {
	t.Helper()
	for guard := 0; !relatedSource(e.QuestionSource) && guard < 80; guard++ {
		switch {
		case e.Pending == "interview":
			turn(t, e, Proposal{Action: "review"})
		case e.State == "interviewing" && e.QuestionSource != nil && strings.HasPrefix(e.QuestionSource.Key, "red_flag:"):
			apply(t, e, Command{Action: "answer", Text: "No"})
		case e.State == "interviewing":
			apply(t, e, Command{Action: "answer", Text: "Not sure"})
		default:
			t.Fatalf("no related-symptom question was asked (state %s)", e.State)
		}
	}
}

// A yes or no to a related-symptom question is the user's own answer: the app
// records it as a finding, raises no warning for it, and asks the next one
// without a model call.
func TestRelatedQuestionsRecordYesAndNo(t *testing.T) {
	e := guided(t, "I have a headache.")
	askRelated(t, e)
	first := related["headache"][0]
	if e.Question != first.question || e.QuestionSource.Section != "Related symptoms" || len(e.Choices) != 3 {
		t.Fatalf("first related question: %q %+v", e.Question, e.QuestionSource)
	}
	apply(t, e, Command{Action: "answer", Text: "Yes"})
	f := e.Facts[len(e.Facts)-1]
	if f.Concept != first.finding || f.Status != "reported_present" || f.Subject != "self" || f.SourceType != "patient_answer" {
		t.Fatalf("a yes must record the finding as reported: %+v", f)
	}
	if e.hasAnyWarning() {
		t.Fatal("a yes to a related-symptom question must not warn by itself")
	}
	second := related["headache"][1]
	if e.Pending != "" || e.Question != second.question {
		t.Fatalf("the next related question must follow without a model call: %q pending=%q", e.Question, e.Pending)
	}
	apply(t, e, Command{Action: "answer", Text: "No"})
	if f := e.Facts[len(e.Facts)-1]; f.Concept != second.finding || f.Status != "explicitly_denied" {
		t.Fatalf("a no must record a denial: %+v", f)
	}
	before := len(e.Facts)
	apply(t, e, Command{Action: "answer", Text: "Not sure"})
	if len(e.Facts) != before {
		t.Fatal("not sure must record nothing")
	}
	// The model may not add findings to a yes or no the app recorded.
	var yes Answer
	for _, a := range e.Answers {
		if relatedAnswer(a) == "yes" {
			yes = a
		}
	}
	err := validateFinding(e.inputHistory("interview"), FindingProposal{Evidence: Evidence{yes.ID, "Yes"}, Concept: "Migraine", Status: "reported_present", Subject: "self"})
	if ReasonOf(err) != ReasonScreenAnswer {
		t.Fatalf("the model added a finding to an app-recorded answer: %v", err)
	}
	c := e.completeness()
	s := section(t, c, "Related symptoms")
	if s.Expected != len(related["headache"]) || s.Answered != 2 || s.Declined != 1 {
		t.Fatalf("related symptoms count: %+v", s)
	}
}

// A full interview with two concerns must finish every app question, through
// the review of systems, before the answer limit.
func TestTwoConcernsFinishBeforeTheAnswerLimit(t *testing.T) {
	e := guided(t, "I have a cough and a headache.")
	if len(e.Pathways) != 2 {
		t.Fatalf("want two concerns, got %+v", e.Pathways)
	}
	for guard := 0; e.State != "history_review" && guard < 400; guard++ {
		switch {
		case e.Pending == "interview":
			turn(t, e, Proposal{Action: "review"})
		case e.State == "interviewing" && e.QuestionSource != nil && strings.HasPrefix(e.QuestionSource.Key, "red_flag:"):
			apply(t, e, Command{Action: "answer", Text: "No"})
		case e.State == "interviewing" && e.QuestionSource != nil && e.QuestionSource.Multiple:
			apply(t, e, Command{Action: "answer", Text: systemsNone})
		case e.State == "interviewing":
			apply(t, e, Command{Action: "answer", Text: "Not sure"})
		default:
			t.Fatalf("stuck in %s", e.State)
		}
	}
	c := e.completeness()
	if e.State != "history_review" || c.NotAsked != 0 || section(t, c, "Other symptoms").Answered != len(bodySystems) {
		t.Fatalf("the interview ended with items never asked (%d answers): %s", len(e.Answers), c.Summary)
	}
	if len(e.Answers) >= answerLimit {
		t.Fatalf("a two-concern interview used %d answers, at or over the limit of %d", len(e.Answers), answerLimit)
	}
	for _, o := range e.Outstanding {
		if o == answerLimitReason {
			t.Fatal("the answer limit ended a normal two-concern interview")
		}
	}
	// When the limit is reached the app says why.
	for len(e.Answers) < answerLimit {
		e.Answers = append(e.Answers, Answer{ID: id("a", len(e.Answers)), Kind: "reply", Active: true, Text: "filler"})
	}
	e.routeInterview()
	if e.State != "history_review" || len(e.Outstanding) != 1 || e.Outstanding[0] != answerLimitReason {
		t.Fatalf("at the limit the app must stop and say why: %s %v", e.State, e.Outstanding)
	}
}
