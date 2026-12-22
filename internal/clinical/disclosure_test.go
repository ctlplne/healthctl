package clinical

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/ctlplne/healthctl/internal/privacy"
)

func TestOutboundEvidence(t *testing.T) {
	e := intake(t, "Fictional Mira has a sore throat for two days, no fever.", false)
	a := e.Answers[0]
	in, err := e.ModelInput("interview")
	if err != nil {
		t.Fatal(err)
	}
	in = in.WithRedaction(privacy.New("Fictional Mira"))
	in.ReportEntries = []ReportExtract{{Note: "ABHA 01-2345-6789-0123", Quote: "4.8 mg/dL"}}
	in.Answers = append(in.Answers, Answer{ID: "a42", Entries: []map[string]string{{"note": "fiction@example.invalid"}}})
	raw, _ := json.Marshal(in)
	masked, count, err := in.Minimize(raw)
	if err != nil || count < 4 || bytes.Contains(masked, []byte("Mira")) || bytes.Contains(masked, []byte("2345")) || bytes.Contains(masked, []byte("@")) || !bytes.Contains(masked, []byte("4.8 mg/dL")) {
		t.Fatalf("disclosure count %d error %v", count, err)
	}
	p := Proposal{Action: "review", Findings: []FindingProposal{
		find(a, "Mira has a sore throat", "Sore throat", "reported_present"),
		find(a, "⟦private⟧ has a sore throat", "Sore throat", "reported_present"),
		find(a, "sore throat for two days", "Sore throat", "reported_present"),
	}}
	clean, dropped, err := Sanitize(in, p)
	if err != nil || len(clean.Findings) != 1 || len(dropped) != 2 || dropped[0].Reason != ReasonRedacted || dropped[1].Reason != ReasonRedacted {
		t.Fatalf("wrong accepted span: %v %v", dropped, err)
	}
	if in.Answers[0].Text != a.Text {
		t.Fatal("original changed")
	}
}

func TestRegionalEvidenceBoundaries(t *testing.T) {
	text := "Record ০১২৩  ৪৫৬৭  ৮৯০১ · sore throat for two days"
	a := Answer{ID: "a1", Active: true, Text: text}
	in := Input{Answers: []Answer{a}}
	for _, q := range []string{"০১২৩", "৪৫৬৭  ৮৯০১ · sore throat", "Record ০১২৩", "Record ⟦private⟧", "৮৯০১"} {
		if !in.hidden(Evidence{AnswerID: "a1", Quote: q}) {
			t.Errorf("accepted a quotation crossing a mask: %q", q)
		}
	}
	if in.hidden(Evidence{AnswerID: "a1", Quote: "sore throat for two days"}) || in.Answers[0].Text != text {
		t.Fatal("unmasked evidence changed")
	}
}
