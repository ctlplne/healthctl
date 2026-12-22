package clinical

import "testing"

func TestReportComparisonBoundary(t *testing.T) {
	e := Encounter{HistoryRecord: HistoryRecord{HistoryRevision: 2, ConfirmedRevision: 2, Facts: []Fact{
		{ID: "f", ReviewID: "v", Active: true, Confirmed: true, FindingProposal: FindingProposal{Subject: "self"}},
	}}, SourceRecords: SourceRecords{Documents: []SourceDocument{{ID: "d", BelongsTo: "self"}}, ReportReviews: []ReportReview{
		{ID: "v", FactID: "f", Active: true, DocumentID: "d", Row: ReportRow{Name: "Fictional count", Subject: "self", Value: "<4", ReferenceRange: "3–9", Units: "u", Flag: "L", Note: "private", Original: "private"}},
	}}}
	rows := e.ComparisonReviews()
	if len(rows) != 1 || rows[0].Row.Value != "<4" || rows[0].Row.Flag != "L" || rows[0].Row.Note != "" || rows[0].Row.Original != "" || e.ReportReviews[0].Row.Original == "" {
		t.Fatal("comparison leaked narrative or lost printed detail")
	}
	for _, change := range []func(){
		func() { e.ReportReviews[0].Withdrawn = true },
		func() { e.ReportReviews[0].Row.Uncertain = true },
		func() { e.HistoryRevision++ },
		func() { e.Documents[0].BelongsTo = "other" },
		func() { e.Facts[0].SourceOutdated = true },
		func() { e.Facts[0].Subject = "family" },
	} {
		prior, doc, fact, rev := e.ReportReviews[0], e.Documents[0], e.Facts[0], e.HistoryRevision
		change()
		if len(e.ComparisonReviews()) != 0 {
			t.Fatal("ineligible comparison")
		}
		e.ReportReviews[0], e.Documents[0], e.Facts[0], e.HistoryRevision = prior, doc, fact, rev
	}
}

func TestAliasGate(t *testing.T) {
	if !reportAliases.valid() {
		t.Fatal("invalid definition")
	}
	if reportAliases.Review.Status == contentDevelopment && len(ComparisonAliases()) != 0 {
		t.Fatal("unreviewed equivalence")
	}
	bad := reportAliases
	bad.Groups = append(bad.Groups[:0:0], bad.Groups...)
	bad.Groups[0].Aliases = []string{bad.Groups[0].Label}
	if bad.valid() {
		t.Fatal("duplicate label")
	}
	bad.Groups[0].Aliases = []string{" "}
	if bad.valid() {
		t.Fatal("empty label")
	}
}
