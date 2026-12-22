package medicines

import (
	"encoding/csv"
	"os"
	"slices"
	"testing"
)

func TestFrozenQueries(t *testing.T) {
	f, err := os.Open("testdata/queries.csv")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	rows, err := csv.NewReader(f).ReadAll()
	if err != nil || len(rows) != 250 {
		t.Fatal(err, len(rows))
	}
	count := 0
	for _, row := range rows {
		hits := Fixture.Match(row[0])
		if len(hits) > 5 {
			t.Fatal("too many results")
		}
		if slices.ContainsFunc(hits, func(h Candidate) bool { return h.ID == row[1] }) {
			count++
		} else {
			t.Log("miss", row[0])
		}
		if l, err := Fixture.Choose(row[0], "", "user"); err != nil || l.ProductID != "" {
			t.Fatal("automatic link", l, err)
		}
	}
	t.Logf("top five %d/%d, automatic selections 0", count, len(rows))
	if count*100 < len(rows)*95 {
		t.Fatal("insufficient coverage")
	}
}
func TestComposition(t *testing.T) {
	for _, name := range []string{"  exampleOrchid amber ", "Sample Orchid Amber", "demo lime", "Example Orchid Amber 10 mg"} {
		if len(Fixture.Match(name)) == 0 {
			t.Fatal(name)
		}
	}
	if _, err := Fixture.Choose("Example Orchid Amber", "demo000", "user"); err == nil {
		t.Fatal("unsigned product accepted")
	}
	hits := Fixture.Match("Example Orchid Amber")
	if len(hits) != 2 || hits[0].CompositionCount != 2 {
		t.Fatal(hits)
	}
	if l, err := Fixture.Choose("Example Orchid Amber", "unknown", "user"); err != nil || l.ProductID != "" || l.Status != "uncertain" {
		t.Fatal(l, err)
	}
	if _, err := Fixture.Choose("unknown thing", hits[0].Choice, "user"); err == nil {
		t.Fatal("unrelated link")
	}
	if l, err := Fixture.Choose("Example Orchid Amber", hits[0].Choice, "carer"); err != nil || l.ProductID == "" || l.SelectedBy != "carer" {
		t.Fatal(l, err)
	}
}
