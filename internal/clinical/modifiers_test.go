package clinical

import (
	"testing"

	"github.com/ctlplne/healthctl/internal/privacy"
)

func TestQuotedTriggers(t *testing.T) {
	for _, tc := range []struct {
		answer, quote, label string
		ok                   bool
	}{
		{"Whenever I walk uphill, I get chest pain.", "I get chest pain", "exertional chest pain", true},
		{"If I climb stairs my chest feels tight.", "my chest feels tight", "exertional chest tightness", true},
		{"When I get up, I faint.", "I faint", "fainting on standing", true},
		{"Every time I lie flat I cannot breathe.", "I cannot breathe", "breathing difficulty when lying flat", true},
		{"I get dizzy when I stand up.", "I get dizzy", "dizziness on standing", true},
		{"I feel dizzy when I stand after my new medicine.", "I feel dizzy when I stand after my new medicine.", "positional dizziness", true},
		{"When I exercise I get chest pain.", "exercise", "exertional chest pain", false},
		{"I exercise and I get chest pain after eating.", "I get chest pain", "exertional chest pain", false},
		{"If I stand up I might pass out.", "I might pass out", "fainting on standing", false},
		{"Imagine if I stand up I pass out.", "I pass out", "fainting on standing", false},
		{"When I stand, he feels dizzy.", "he feels dizzy", "dizziness on standing", false},
		{"When I stand I feel dizzy.", "I feel dizzy", "exertional dizziness", false},
		{"When I stand I feel dizzy.", "I feel dizzy", "severe positional dizziness", false},
		{"If I walk uphill I get chest pain?", "I get chest pain", "exertional chest pain", false},
		{"When I exercise I get chest pain but only in the past.", "I get chest pain", "exertional chest pain", false},
		{"When I stand, I feel dizzy.", "I feel dizzy", "fainting on standing", false},
		{"When I stand, I feel dizzy.", "I feel dizzy", "dizziness caused by medicine", false},
		{"I have no chest pain when I run.", "chest pain", "exertional chest pain", false},
	} {
		t.Run(tc.label+"/"+tc.answer, func(t *testing.T) {
			a := Answer{ID: "a1", Kind: "concern", Active: true, Text: tc.answer}
			f := find(a, tc.quote, tc.label, "reported_present")
			in := Input{Task: "interview", Age: 40, Answers: []Answer{a}}
			p, rejected, err := Sanitize(in, Proposal{Action: "review", Findings: []FindingProposal{f}})
			if err != nil || (len(p.Findings) == 1) != tc.ok {
				t.Fatalf("got %+v, drops %v, error %v", p.Findings, rejected, err)
			}
			if tc.ok && (p.Findings[0].Quote != a.Text || p.Findings[0].Concept != tc.label) {
				t.Fatal("incomplete source or altered label")
			}
		})
	}
}
func TestQuotedTriggerDoesNotRecoverExcludedText(t *testing.T) {
	a := Answer{ID: "a1", Kind: "concern", Active: true, Text: "When I climb stairs I get chest pain."}
	f := find(a, "I get chest pain", "exertional chest pain", "reported_present")
	base := Input{Task: "interview", Age: 40, Answers: []Answer{a}}
	for _, in := range []Input{
		base.WithRedaction(privacy.New("climb stairs")),
		{Task: "interview", Age: 40, Answers: []Answer{a}, CorrectedEvidence: []Evidence{{AnswerID: a.ID, Quote: "climb stairs"}}},
	} {
		p, _, _ := Sanitize(in, Proposal{Action: "review", Findings: []FindingProposal{f}})
		if len(p.Findings) != 0 {
			t.Error("brought excluded evidence into a finding")
		}
	}
}
