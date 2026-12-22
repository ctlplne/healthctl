package interchange

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/ctlplne/healthctl/internal/clinical"
)

func TestCarerQuestionSurvivesExport(t *testing.T) {
	fixed, who := syntheticABDM("daughter")
	e, err := clinical.New("synthetic", clinical.Intake{Concern: "I feel tired today.", Age: 52, AnsweredBy: "daughter", NoticeVersion: clinical.NoticeVersion}, clinical.ProviderRef{Kind: "compatible"}, "")
	if err != nil {
		t.Fatal(err)
	}
	e.UpdatedAt = fixed.UpdatedAt
	e.Outstanding = []string{"Another question?"}
	h := HistoryWithOrigins(e.Report())
	if h.AttributionCheck == nil {
		t.Fatal("missing question")
	}
	raw, err := json.Marshal(h)
	if err != nil {
		t.Fatal(err)
	}
	h, err = ReadHistory(raw)
	if err != nil {
		t.Fatal(err)
	}
	found := 0
	for _, o := range h.Origins {
		if o.Pointer == "/attributionCheck/message" {
			found++
			if !o.Current || !slices.Equal(o.DependsOn, []string{e.Answers[0].ID}) || o.Kind != "application_question" {
				t.Fatalf("missing answer origin: %+v", o)
			}
		}
	}
	b := FromEncounter(e)
	if found == 0 || !slices.Equal(b.Outstanding, []string{h.AttributionCheck.Message, "Another question?"}) || len(e.Outstanding) != 1 {
		t.Fatal("incorrect questions or sources")
	}
	consult := ABDM(b, who)
	var titles []string
	for _, section := range consult["entry"].([]resource)[0]["resource"].(resource)["section"].([]resource) {
		if section["code"] == nil {
			titles = append(titles, section["title"].(string))
		}
	}
	if !slices.Equal(titles, []string{"Who answered", "Open questions", "History completeness (counted by the app, not a quality measure)", "How to read this record"}) {
		t.Fatalf("unexpected free-text sections: %v", titles)
	}
	if dir := os.Getenv("HEALTHCTL_FIXTURE_DIR"); dir != "" {
		data, err := json.Marshal(consult)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "abdm-carer.json"), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, doc := range []resource{ABDM(b, who), FHIR(b)} {
		raw, err = json.Marshal(doc)
		if err != nil || !strings.Contains(string(raw), e.Concern) || !strings.Contains(string(raw), "Who does the carer mean") || strings.Contains(string(raw), `"resourceType":"Condition"`) {
			t.Errorf("ambiguous concern must stay in narrative with a question: %v", err)
		}
	}
}

func TestExternalIdentifierDisplaysOnlyInsideCoding(t *testing.T) {
	b, who := syntheticABDM("")
	who.ABHA = ""
	for code, display := range map[string]string{"MR": "Medical record number", "PI": "Patient internal identifier"} {
		who.RecordNumber = ""
		if code == "MR" {
			who.RecordNumber = "fictional"
		}
		entry := abdmPatient(b, who, "local")
		kind := entry["identifier"].([]resource)[0]["type"].(resource)
		term := kind["coding"].([]resource)[0]
		if len(term) != 3 || term["code"] != code || term["display"] != display ||
			term["system"] != "http://terminology.hl7.org/CodeSystem/v2-0203" {
			t.Fatalf("incorrect external coding: %+v", term)
		}
		delete(term, "display")
		raw, err := json.Marshal(entry)
		if err != nil || (code == "PI" && strings.Contains(string(raw), display)) {
			t.Fatal("external PI display used outside coding")
		}
	}
}
