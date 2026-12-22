package evidence

import (
	"encoding/json"
	"strings"
	"testing"
)

func disagreement() (Pack, Pack) {
	a, b := Starter(), Starter()
	a.Passages = a.Passages[1:2]
	b.Passages = b.Passages[1:2]
	b.ID = "competing-reference"
	b.Passages[0].Topics = []string{"alternate topic"}
	b.Passages[0].Title = "Fictional alternative"
	b.Passages[0].ConflictsWith = []string{a.ID + "/" + a.Version + "/" + a.Passages[0].ID}
	return a, b
}

func TestConflictsCannotSupplyChartSupport(t *testing.T) {
	a, b := disagreement()
	if Validate(a) != nil || Validate(b) != nil {
		t.Fatal("bad fixture")
	}
	c := Build([]ActivePack{{a, "first"}, {b, "second"}})
	facts := map[string]string{"f7": "sneezing"}
	for _, r := range []Support{
		c.ForHistory("hay fever", 34, facts),
		c.ForHistory("alternate topic", 34, facts),
		c.Explain(0, "hay fever", "allergic rhinitis", 34, facts),
	} {
		if len(r.Conflicts) == 0 || len(r.Passages) != 2 || len(r.ClaimLinks) > 0 || r.Relation != "related_reading" {
			t.Error("a conflict was lost or represented as support")
		}
	}
	hidden := Build([]ActivePack{{b, "second"}})
	r := hidden.ForHistory("alternate topic", 34, facts)
	raw, _ := json.Marshal(r)
	if len(r.ClaimLinks) != 0 || len(r.Conflicts) != 1 || strings.Contains(string(raw), a.ID+"/") {
		t.Error("unavailable counter-source supplied a reference or claim")
	}
}

func TestCitationRequiresUnalteredAttribution(t *testing.T) {
	c := Build([]ActivePack{{Starter(), "first"}})
	facts := map[string]string{"f7": "sneezing"}
	s := c.ForHistory("hay fever", 34, facts)
	if !c.ValidateLinks(s, 34, facts) {
		t.Fatal("known reference absent")
	}
	s.Passages[0].Publisher = "Fictional different source"
	if c.ValidateLinks(s, 34, facts) {
		t.Fatal("accepted wrong publisher")
	}
}

func TestConceptRerankAndQuestionSeparation(t *testing.T) {
	c := Build([]ActivePack{{Starter(), "starter"}})
	r := c.Browse("cystitis and dysuria")
	if len(r.Passages) != 1 || r.Passages[0].ID != "uti-symptoms" || r.Trace.Rank[0].Mode != "curated topic and feature" || r.Trace.Rank[0].Score != 80 {
		t.Fatalf("missing topical and feature rerank: %+v", r.Trace.Rank)
	}
	if c.Browse("dysuriaaaaa").Outcome != "unavailable" || c.Search("cystitis and dysuria").Outcome != "unavailable" || c.Search("symptoms of hay fever").Outcome != "passages" {
		t.Fatal("loose text answered a question or a direct topic failed")
	}
	r.Passages[0].Features[0].Concepts[0] = "altered copy"
	r.Passages[0].Applicability.MaxAge = 3
	if s := c.ForHistory("cystitis", 36, map[string]string{"f5": "burning with urination"}); len(s.ClaimLinks) != 1 {
		t.Fatal("caller modified cached source")
	}
}
