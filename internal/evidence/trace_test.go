package evidence

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestCitationsAndApplicability(t *testing.T) {
	p := Starter()
	c := Build([]ActivePack{{p, "test"}})
	facts := map[string]string{"f7": "Sneezing"}
	found := c.ForHistory("allergic rhinitis", 34, facts)
	if !c.ValidateLinks(found, 34, facts) || !found.Trace.PopulationFilter {
		t.Fatal("missing applicable origin")
	}
	if c.ValidateLinks(found, 10, facts) || c.ValidateLinks(found, 34, map[string]string{"f7": "fictional unmatched"}) {
		t.Fatal("wrong record or population")
	}
	found.ClaimLinks[0].Quote = "Unsupported words"
	if c.ValidateLinks(found, 34, facts) {
		t.Fatal("mismatched quotation")
	}
	child := c.ForHistory("allergic rhinitis", 7, facts)
	if len(child.Trace.Rank) != 0 || len(child.Passages) != 0 || child.Outcome != "unavailable" {
		t.Fatal("wrong population ranked")
	}
	a, b := c.Browse("sneezing"), c.Browse("sneezing")
	if !reflect.DeepEqual(a, b) || len(a.Trace.Rank) == 0 || a.Trace.Rank[0].Score < 30 || len(c.Coverage()) != len(p.Passages) {
		t.Fatal("missing or inconsistent trace")
	}
}

func TestLegacyPassageMustMatchActiveEdition(t *testing.T) {
	pack := Starter()
	cat := Build([]ActivePack{{Pack: pack, Hash: "active-manifest"}})
	for _, current := range cat.byRef {
		current.ManifestHash = ""
		b, err := json.Marshal(current)
		if err != nil {
			t.Fatal(err)
		}
		var saved Passage
		if err := json.Unmarshal(b, &saved); err != nil {
			t.Fatal(err)
		}
		if cat.LegacyManifest(saved) != "active-manifest" {
			t.Errorf("cannot verify serialized starter passage %s", current.ID)
		}
	}
	old := cat.Search("hay fever").Passages[0]
	old.ManifestHash = ""
	if cat.LegacyManifest(old) != "active-manifest" || old.ManifestHash != "" {
		t.Fatal("unchanged legacy edition cannot be verified")
	}
	for _, change := range []func(*Passage){
		func(p *Passage) { p.Title += " changed" },
		func(p *Passage) { p.Text += " changed" },
		func(p *Passage) { p.ReviewRecord = "changed" },
		func(p *Passage) { p.Version = "new" },
		func(p *Passage) { p.ManifestHash = "different" },
		func(p *Passage) { p.Status = "withdrawn" },
		func(p *Passage) { p.Applicability = nil },
		func(p *Passage) { p.License = &Access{} },
	} {
		p := old
		change(&p)
		if cat.LegacyManifest(p) != "" {
			t.Fatal("unverified snapshot accepted")
		}
	}
	if (Catalog{}).LegacyManifest(old) != "" {
		t.Fatal("missing catalog accepted")
	}
}
