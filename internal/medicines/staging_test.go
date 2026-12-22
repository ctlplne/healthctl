package medicines

import (
	"bytes"
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func sample(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestIndiaCodeMapping(t *testing.T) {
	m, rows := sample(t, "cdci.json"), sample(t, "cdci.csv")
	data, err := ImportCDCI(strings.NewReader(m), strings.NewReader(rows))
	if err != nil {
		t.Fatal(err)
	}
	c, err := Load(data)
	if err != nil {
		t.Fatal(err)
	}
	choices := c.Match("Example Orchid Amber")
	if len(choices) < 2 || choices[0].CompositionCount != 2 || choices[1].CompositionCount != 2 || choices[0].Code != "FICTION-001" || choices[1].SourceRow != 3 || choices[0].Ingredients[1].Name != "demo lime" {
		t.Fatal(choices)
	}
	for _, bad := range []string{"FICTION-001", "", "invalid code"} {
		if _, err := ImportCDCI(strings.NewReader(m), strings.NewReader(strings.Replace(rows, "FICTION-002", bad, 1))); err == nil {
			t.Fatal(bad)
		}
	}
	for _, bad := range []string{sample(t, "onc.json"), m + strings.Repeat(" ", 65536), m + "{}", strings.Replace(m, "development", "active", 1)} {
		if _, err := ImportCDCI(strings.NewReader(bad), strings.NewReader(rows)); err == nil {
			t.Fatal("unreviewed metadata")
		}
	}
}

func TestQuarantinedPairs(t *testing.T) {
	for _, profile := range []string{"onc", "dailymed"} {
		meta, table := sample(t, profile+".json"), sample(t, profile+".csv")
		stage := func() ([]byte, error) {
			if profile == "onc" {
				return ImportONC(strings.NewReader(meta), strings.NewReader(table))
			}
			return ImportDailyMed(strings.NewReader(meta), strings.NewReader(table), strings.NewReader(sample(t, "dailymed.xml")))
		}
		data, err := stage()
		if err != nil {
			t.Fatal(err)
		}
		again, err := stage()
		if err != nil || !bytes.Equal(again, data) {
			t.Fatal("unstable output")
		}
		var pack StagedPairs
		if json.Unmarshal(data, &pack) != nil || pack.Status != "quarantined" || pack.Metadata.Review.Status != "development" || pack.Profile != profile || len(pack.TableSHA256) != 64 {
			t.Fatal("staging metadata")
		}
		if _, err := Load(data); err == nil {
			t.Fatal("quarantine accepted as compiled dictionary")
		}
		if profile == "onc" {
			if len(pack.Pairs) != 2 || pack.Label != nil || pack.Pairs[0].Section != nil || pack.Pairs[0].Severity != "serious" || pack.Pairs[1].Severity != "check" {
				t.Fatal(pack)
			}
		} else {
			if len(pack.Pairs) != 3 || pack.Label.SetID != "fictional-set" || pack.Label.Version != 2 || len(pack.Label.SHA256) != 64 {
				t.Fatal(pack)
			}
			_, sections, err := readLabel(strings.NewReader(sample(t, "dailymed.xml")))
			if err != nil {
				t.Fatal(err)
			}
			for i, p := range pack.Pairs {
				section := p.Section
				if section == nil || section.Code != []string{"34066-1", "34070-3", "34073-7"}[i] || sections[section.ID].text[section.Start:section.End] != p.Quote {
					t.Fatal(p)
				}
			}
		}
		for i, p := range pack.Pairs {
			if p.Row != i+2 || p.Citation == "" || p.Quote == "" || p.Left != strings.ToLower(p.Left) {
				t.Fatal(p)
			}
		}
		original := table
		for _, bad := range []string{original + "broken\n", original + "\xff", strings.Replace(original, "serious", "guess", 1), strings.Replace(original, "Demo Indigo", "Demo Amber", 1), strings.Replace(original, "severity", "level", 1), strings.Split(original, "\n")[0] + "\n", original + strings.Split(original, "\n")[1] + "\n"} {
			table = bad
			if _, err := stage(); err == nil {
				t.Fatal("invalid table accepted")
			}
		}
		table = original
		meta = sample(t, "cdci.json")
		if _, err := stage(); err == nil {
			t.Fatal("wrong source region")
		}
	}
}

func TestLabelRefusesAmbiguity(t *testing.T) {
	meta, table, document := sample(t, "dailymed.json"), sample(t, "dailymed.csv"), sample(t, "dailymed.xml")
	quote := "Example amber and example indigo trigger the test box."
	for _, change := range [][2]string{
		{quote, quote + " " + quote}, {quote, "Example amber</paragraph><paragraph> and example indigo trigger the test box."},
		{quote, "invented source"}, {quote, "<linkHtml>" + quote + "</linkHtml>"},
		{"box-id", "contra-id"}, {"34066-1", "34067-9"}, {"2.16.840.1.113883.6.1", "unsupported"},
		{"urn:hl7-org:v3", "wrong namespace"}, {"versionNumber", "versionMissing"}, {"<document", "<!DOCTYPE doc><document"},
		{"</document>", ""}, {"</document>", "</document>" + document}, {"<text>", strings.Repeat("<text>", 100)},
	} {
		bad := strings.Replace(document, change[0], change[1], 1)
		if _, err := ImportDailyMed(strings.NewReader(meta), strings.NewReader(table), strings.NewReader(bad)); err == nil {
			t.Fatal(change[0])
		}
	}
	if _, err := ImportDailyMed(strings.NewReader(meta), strings.NewReader(strings.Replace(table, "box-id", "contra-id", 1)), strings.NewReader(document)); err == nil {
		t.Fatal("wrong section")
	}
	if _, err := ImportDailyMed(strings.NewReader(meta), strings.NewReader(table), nil); err == nil {
		t.Fatal("missing label")
	}
}

func TestReversePairRejected(t *testing.T) {
	rows := sample(t, "onc.csv") + "reversed,Demo INDIGO,Demo Amber,serious,Example duplicate,Duplicate example marker.\n"
	if _, err := ImportONC(strings.NewReader(sample(t, "onc.json")), strings.NewReader(rows)); err == nil {
		t.Fatal("duplicate reversed pair")
	}
}
