package interchange

import (
	"testing"

	"github.com/ctlplne/healthctl/internal/clinical"
)

func TestResearchHistoryRejectsPastOrReportedMeasurements(t *testing.T) {
	f := clinical.Fact{ID: "f1", SourceType: "patient_answer", Active: true, Confirmed: true,
		FindingProposal: clinical.FindingProposal{Concept: "Sneezing", Subject: "self", Status: "reported_present"}}
	for _, tc := range []struct {
		name string
		edit func(*clinical.Fact)
	}{
		{"measurement", func(x *clinical.Fact) { x.SourceType = "report_entry" }},
		{"past", func(x *clinical.Fact) { x.TimeContext = "last year" }},
		{"resolved", func(x *clinical.Fact) { x.TimeContext = "resolved" }},
		{"outdated", func(x *clinical.Fact) { x.SourceOutdated = true }},
		{"denied", func(x *clinical.Fact) { x.Status = "explicitly_denied" }},
		{"family", func(x *clinical.Fact) { x.Subject = "family" }},
		{"unconfirmed", func(x *clinical.Fact) { x.Confirmed = false }},
		{"inactive", func(x *clinical.Fact) { x.Active = false }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			other := f
			other.ID = "f2"
			tc.edit(&other)
			got := (Brief{Confirmed: true, Facts: []clinical.Fact{f, other}}).FactsForSearch()
			if len(got) != 1 || got["f1"] != "Sneezing" {
				t.Fatal("ineligible finding reached evidence matching")
			}
		})
	}
	if got := (Brief{Facts: []clinical.Fact{f}}).FactsForSearch(); len(got) > 0 {
		t.Fatal("unconfirmed history supplied a match")
	}
}

func TestResearchComparisonRestrictsDenialsAndUncertainty(t *testing.T) {
	f := clinical.Fact{ID: "f1", Active: true, Confirmed: true, SourceType: "patient_answer", FindingProposal: clinical.FindingProposal{Concept: "Fictional feature", Subject: "self"}}
	f.Quote, f.AnswerID, f.StartByte, f.EndByte = "example", "a1", 3, 10
	answers := []clinical.Answer{{ID: "a1", Text: "é example", Active: true}}
	for _, status := range []string{"explicitly_denied", "uncertain", "unknown", "declined", "not_asked"} {
		f.Status = status
		b := Brief{Confirmed: true, Facts: []clinical.Fact{f}, Contradictions: []clinical.Contradiction{{FactIDs: []string{"f1", "unavailable"}}}}
		r := b.ComparisonInputs(answers)
		if len(r.Reported) > 0 || r.Disputed["unavailable"] || (r.Denied["f1"] != "") != (status == "explicitly_denied") || (r.Uncertain["f1"] != "") != (status == "uncertain") {
			t.Errorf("wrong group %s: %v", status, r)
		}
		for _, invalid := range [][]clinical.Answer{nil, {answers[0], answers[0]}, {{ID: "a1", Text: "é example", Active: true, By: "Carer"}}, {{ID: "a1", Text: "é example", Active: true, SourceOutdated: true}}, {{ID: "a1", Text: "é example"}}, {{ID: "a1", Text: "é changed", Active: true}}} {
			got := b.ComparisonInputs(invalid)
			if len(got.Denied)+len(got.Uncertain)+len(got.Disputed) > 0 {
				t.Fatal("mismatched answer was eligible")
			}
		}
		for _, edit := range []func(*Brief){
			func(b *Brief) { b.Confirmed = false },
			func(b *Brief) { b.Facts[0].StartByte = -1 },
			func(b *Brief) { b.Facts[0].EndByte = 100 },
			func(b *Brief) { b.Facts[0].StartByte = 4 },
			func(b *Brief) { b.Facts = append(b.Facts, f) },
			func(b *Brief) { b.ScopeReason = "history only" },
			func(b *Brief) { b.Facts[0].Subject = "family" },
			func(b *Brief) { b.Facts[0].TimeContext = "resolved" },
			func(b *Brief) { b.Facts[0].Active = false },
			func(b *Brief) { b.Facts[0].Confirmed = false },
			func(b *Brief) { b.Facts[0].SourceOutdated = true },
			func(b *Brief) { b.Facts[0].SourceType = "report_entry" },
		} {
			n := b
			n.Facts = []clinical.Fact{f}
			edit(&n)
			blocked := n.ComparisonInputs(answers)
			if len(blocked.Reported)+len(blocked.Uncertain)+len(blocked.Denied)+len(blocked.Disputed) != 0 {
				t.Errorf("ineligible %s leaked", status)
			}
		}
	}
}
