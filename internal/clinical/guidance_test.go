package clinical

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/ctlplne/healthctl/internal/evidence"
)

func TestGuidanceBoundary(t *testing.T) {
	wanted := map[string]string{"blood_pressure_followup": "bp", "diabetes_followup": "diabetes", "fever": "amr", "child_fever": "child-sepsis", "respiratory": "tb", "urinary": "urinary kidney"}
	for _, path := range content {
		e := Encounter{InterviewState: InterviewState{Pathways: []Pathway{{ID: path.ID}, {ID: path.ID}}}}
		e.Concern = "PRIVATE-QUESTION"
		ids := []string{}
		if doc := e.IndianGuidance(); doc != nil {
			raw, _ := json.Marshal(doc)
			if bytes.Contains(raw, []byte(e.Concern)) {
				t.Fatal("raw data")
			}
			for _, l := range doc.Links {
				ids = append(ids, l.ID)
			}
		}
		if strings.Join(ids, " ") != wanted[path.ID] {
			t.Fatal(path.ID, ids)
		}
		delete(wanted, path.ID)
	}
	if len(wanted) > 0 {
		t.Fatal("unknown pathways", wanted)
	}
	if evidence.Validate(guidance.Pack) == nil {
		t.Fatal("directory accepted as passage pack")
	}
	raw, _ := json.Marshal(guidance.Pack)
	bad := bytes.Replace(raw, []byte(`"kind":"link"`), []byte(`"kind":"link","text":"invented"`), 1)
	dec := json.NewDecoder(bytes.NewReader(bad))
	dec.DisallowUnknownFields()
	var next evidence.Pack
	if dec.Decode(&next) == nil {
		t.Fatal("quotation entered directory")
	}
	for _, change := range []func(*evidence.GuidanceLink){
		func(l *evidence.GuidanceLink) { l.Kind = "passage" },
		func(l *evidence.GuidanceLink) { l.URL = "http://www.icmr.gov.in/books" },
		func(l *evidence.GuidanceLink) { l.URL = "https://www.icmr.gov.in.other.example/books" },
		func(l *evidence.GuidanceLink) { l.URL += "?symptoms=example" },
		func(l *evidence.GuidanceLink) { l.Checklists = []string{"missing"} },
		func(l *evidence.GuidanceLink) { l.Verified = "yesterday" },
	} {
		var p evidence.Pack
		if err := json.Unmarshal(raw, &p); err != nil {
			t.Fatal(err)
		}
		change(&p.Links[0])
		if evidence.ValidateDirectory(p, func(id string) bool { return pathwayByID(id) != nil }) == nil {
			t.Fatal("invalid link accepted", p.Links[0])
		}
	}
}
