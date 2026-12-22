package clinical

import (
	"reflect"
	"testing"
)

// Check the summary against the independently callable gap walk used when
// choosing the next question. Compare order, wording and nil versus empty.
func TestMeasuredGapParity(t *testing.T) {
	for _, msg := range []string{"Unlisted example", "I have a headache.", "I am dizzy and have a cough and a headache."} {
		e := guided(t, msg)
		check := func() {
			t.Helper()
			c, gaps := e.measureCompleteness()
			if want := e.MissingElements(); !reflect.DeepEqual(gaps, want) {
				t.Fatalf("summary gaps differ from interview for %q: %v, want %v", msg, gaps, want)
			}
			if len(gaps) != section(t, c, "Details of the concern").NotAsked {
				t.Fatalf("gap count differs for %q", msg)
			}
		}
		check()
		for _, p := range e.Pathways {
			for _, el := range completeness[p.ID] {
				for _, text := range []string{"Not sure", "Yesterday"} {
					k := elementIntent[el]
					e.Answers = append(e.Answers, Answer{Kind: "reply", Active: true, Question: intentCatalog[k].question, Text: text, QuestionSource: &QuestionSource{Key: "intent:" + k, Pathway: p.ID}})
					check()
				}
			}
		}
		for i := range e.Answers {
			if e.Answers[i].Kind == "reply" {
				e.Answers[i].SourceOutdated = true
			}
		}
		check()
	}
}
