package contextual

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/ctlplne/healthctl/internal/clinical"
	"github.com/ctlplne/healthctl/internal/evidence"
)

// The second source competes for the same topic, for a different population.
// No trace, title or ranking from the excluded population should escape.
func TestAttachmentPopulationBeforeRanking(t *testing.T) {
	adult, other := evidence.Starter(), evidence.Starter()
	adult.Passages = adult.Passages[1:2]
	other.Passages = other.Passages[1:2]
	other.ID = "fictional-outside"
	other.Passages[0].Title = "Excluded source"
	other.Passages[0].Applicability.MinAge = 60
	other.Passages[0].Applicability.MaxAge = 75
	c := evidence.Build([]evidence.ActivePack{{Pack: adult, Hash: "one"}, {Pack: other, Hash: "two"}})
	e := &clinical.Encounter{}
	e.ID = "synthetic"
	item := clinical.Item{Name: "Nasal allergies", ClinicalTerm: "allergic rhinitis", Supporting: []string{"f1"}}
	e.Facts = []clinical.Fact{{ID: "f1", Active: true, Confirmed: true, SourceType: "patient_answer",
		FindingProposal: clinical.FindingProposal{Concept: "Sneezing", Status: "reported_present", Subject: "self"}}}
	for _, age := range []int{0, 7, 17, 18, 34, 59, 60, 75, 76} {
		e.Age = age
		s := Explain(c, e, 2, item)
		want := 0
		if age >= 18 {
			want++
		}
		if age >= 60 && age <= 75 {
			want++
		}
		if s.Trace == nil || !s.Trace.PopulationFilter || len(s.Passages) != want || s.Trace.Included != want || len(s.Trace.Rank) != want || len(s.ClaimLinks) != want || s.ItemIndex != 2 {
			t.Errorf("age %d: expected %d, got %d passages, %d claims, trace %+v", age, want, len(s.Passages), len(s.ClaimLinks), s.Trace)
		}
		if want == 0 && (s.Relation != "unavailable" || s.Outcome != "unavailable") {
			t.Errorf("age %d: expected abstention", age)
		}
		raw, err := json.Marshal(s)
		if err != nil || (want < 2 && (strings.Contains(string(raw), other.ID) || strings.Contains(string(raw), "Excluded source"))) {
			t.Errorf("age %d: excluded source in assessment", age)
		}
	}
	// The standalone scope still includes both sources.
	if len(c.Search("allergic rhinitis").Passages) != 2 {
		t.Fatal("chart filter contaminated standalone lookup")
	}
}
