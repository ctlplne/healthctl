package clinical

import (
	"reflect"
	"slices"
	"testing"
)

func TestCarerClarificationAndCorrection(t *testing.T) {
	e := scoped(t, Intake{Age: 54, Concern: "I have a synthetic cough.", AnsweredBy: "daughter"})
	original := e.Answers[0]
	input := interviewInput(t, e)
	seen := e.ForDisplay().ForDisplay()
	if seen.AttributionCheck == nil || !slices.Equal(seen.AttributionCheck.AnswerIDs, []string{original.ID}) ||
		e.AttributionCheck != nil || len(seen.Outstanding) != len(e.Outstanding) {
		t.Fatalf("review did not isolate the concern: %+v", seen.AttributionCheck)
	}
	if !reflect.DeepEqual(interviewInput(t, &seen), input) || len(seen.Warnings) != len(e.Warnings) {
		t.Fatal("review changed the interview or warnings")
	}
	revision := e.HistoryRevision
	apply(t, e, Command{Action: "correct_answer", AnswerID: original.ID, Text: "She has a synthetic cough."})
	last := e.Answers[len(e.Answers)-1]
	if last.Supersedes != original.ID || e.Answers[0].Active || e.Answers[0].Text != original.Text ||
		last.By != original.By || e.Report().AttributionCheck != nil || e.HistoryRevision <= revision {
		t.Fatal("explicit correction must keep the earlier account and clear its check")
	}
}

func TestCarerClarificationSources(t *testing.T) {
	e := Encounter{}
	for _, text := range []string{"My mother has a cough", "She is tired", "I’m not sure", "I prefer not to answer"} {
		e.Answers = append(e.Answers, Answer{By: "friend", Kind: "reply", Text: text, Active: true})
	}
	e.Answers = append(e.Answers,
		Answer{Kind: "concern", Active: true, Text: "I am tired."},
		Answer{Kind: "reply", By: "friend", Active: true, Text: "My medicine", Entries: []map[string]string{{"name": "My medicine"}}},
		Answer{Kind: "witness", By: "friend", Active: true, Text: "I am tired."},
		Answer{Kind: "screen", By: "friend", Active: true, Text: "I am tired."},
		Answer{Kind: "reply", By: "friend", Active: true, SourceOutdated: true, Text: "I am tired."},
		Answer{Kind: "reply", By: "friend", Text: "I am tired."},
		Answer{Kind: "reply", By: "friend", ID: "a11", Active: true, Text: "My mother is here. I’m tired."},
		Answer{Kind: "background", By: "friend", ID: "a12", Active: true, Text: "My head hurts."})
	check := e.ForDisplay().AttributionCheck
	if check == nil || !slices.Equal(check.AnswerIDs, []string{"a11", "a12"}) {
		t.Fatalf("wrong source set: %+v", check)
	}
}
