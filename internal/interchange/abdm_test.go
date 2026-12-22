package interchange

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/ctlplne/healthctl/internal/clinical"
)

func syntheticABDM(answeredBy string) (Brief, ABDMSubject) {
	fact := func(id, concept, status, subject, category, quote string) clinical.Fact {
		return clinical.Fact{ID: id, Active: true, Category: category, FindingProposal: clinical.FindingProposal{
			Evidence: clinical.Evidence{AnswerID: "a" + id, Quote: quote}, Concept: concept, Status: status, Subject: subject}}
	}
	b := Brief{
		ID: "synthetic-encounter", HistoryRevision: 3, Confirmed: true, Concern: "Synthetic cough for three days <b>", Age: 41,
		UpdatedAt: time.Date(2026, 12, 2, 9, 30, 0, 0, time.UTC), Notice: "Synthetic notice.", PreviewNotice: clinical.PreviewNotice(), ModelGuidance: clinical.ModelGuidance(),
		AnsweredBy: answeredBy,
		Warnings:   []clinical.Warning{{Message: "Synthetic urgent warning", Active: true}},
		Facts: []clinical.Fact{
			fact("f1", "Cough", "reported_present", "self", "", "a cough"),
			fact("f2", "Fever", "explicitly_denied", "self", "", "no fever"),
			fact("f3", "Example A tablet", "reported_present", "self", "medication", "Example A in the evening"),
			fact("f4", "Current medicine or supplement use", "explicitly_denied", "self", "medication", "I take no other medicines"),
			fact("f5", "Penicillin allergy", "reported_present", "self", "allergy", "a rash with penicillin"),
			fact("f6", "Known allergies", "uncertain", "self", "allergy", "maybe dust"),
			fact("f7", "Diabetes", "reported_present", "family", "", "my father has diabetes"),
			fact("f8", "Heart disease", "explicitly_denied", "family", "", "no heart disease in the family"),
			fact("f9", "Cough", "reported_present", "other", "", "my colleague coughs too"),
		},
	}
	return b, ABDMSubject{PatientID: "synthetic-patient", Name: "Synthetic Patient", RecordNumber: "SYN-001", ABHA: "91-7171-1611-7181", BirthYear: 1985, Clinic: "Synthetic Hospital", VisitDay: "2026-12-02"}
}

// The mapping follows the mandatory elements and fixed values of the ABDM
// profiles (ndhm.in#6.5.0): DocumentBundle, OPConsultRecord, Patient,
// Encounter, Condition, MedicationStatement, AllergyIntolerance and
// FamilyMemberHistory.
func TestABDMBundleMeetsTheProfilesMandatoryElements(t *testing.T) {
	b, who := syntheticABDM("")
	raw, err := json.Marshal(ABDM(b, who))
	if err != nil {
		t.Fatal(err)
	}
	if out := os.Getenv("ABDM_SAMPLE_OUT"); out != "" {
		if err := os.WriteFile(out, raw, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	var bundle struct {
		ResourceType string
		Meta         struct {
			VersionID string `json:"versionId"`
			Profile   []string
		}
		Identifier struct{ System, Value string }
		Type       string
		Timestamp  string
		Entry      []struct {
			FullURL  string `json:"fullUrl"`
			Request  any
			Response any
			Resource map[string]any
		}
	}
	if err := json.Unmarshal(raw, &bundle); err != nil {
		t.Fatal(err)
	}
	if bundle.ResourceType != "Bundle" || bundle.Type != "document" || bundle.Meta.VersionID == "" || bundle.Identifier.System == "" || bundle.Identifier.Value == "" || bundle.Timestamp == "" ||
		len(bundle.Meta.Profile) != 1 || bundle.Meta.Profile[0] != abdmBase+"DocumentBundle" {
		t.Fatalf("DocumentBundle mandatory elements: %+v", bundle)
	}
	byURL, kinds := map[string]map[string]any{}, map[string]int{}
	for i, e := range bundle.Entry {
		if e.Request != nil || e.Response != nil || e.FullURL == "" || byURL[e.FullURL] != nil {
			t.Fatalf("entry %d: a document entry needs a unique fullUrl and no request or response", i)
		}
		byURL[e.FullURL] = e.Resource
		kinds[e.Resource["resourceType"].(string)]++
		if e.FullURL != "urn:uuid:"+e.Resource["id"].(string) {
			t.Fatalf("entry %d: fullUrl and id disagree", i)
		}
	}
	// Every reference in the document resolves inside it.
	var walk func(v any)
	walk = func(v any) {
		switch x := v.(type) {
		case map[string]any:
			if r, ok := x["reference"].(string); ok && byURL[r] == nil {
				t.Fatalf("reference %s does not resolve inside the bundle", r)
			}
			for _, c := range x {
				walk(c)
			}
		case []any:
			for _, c := range x {
				walk(c)
			}
		}
	}
	for _, e := range bundle.Entry {
		walk(e.Resource)
	}
	comp := bundle.Entry[0].Resource
	coding := comp["type"].(map[string]any)["coding"].([]any)
	fixed := coding[0].(map[string]any)
	if comp["resourceType"] != "Composition" || len(coding) != 1 || fixed["system"] != "http://snomed.info/sct" || fixed["code"] != "371530004" || fixed["display"] != "Clinical consultation report" {
		t.Fatalf("the first entry must be an OPConsultRecord with its fixed type: %v", comp["type"])
	}
	for _, k := range []string{"status", "subject", "encounter", "date", "author", "title", "section"} {
		if comp[k] == nil {
			t.Fatalf("OPConsultRecord lacks mandatory %s", k)
		}
	}
	if comp["status"] != "preliminary" {
		t.Fatal("an unverified user-reported history must not be exported as final")
	}
	want := map[string]string{"422843007": "Condition", "722446000": "AllergyIntolerance", "371529009": "", "422432008": "FamilyMemberHistory", "721912009": "MedicationStatement"}
	seen := map[string]bool{}
	for _, s := range comp["section"].([]any) {
		sec := s.(map[string]any)
		if sec["text"] == nil {
			t.Fatalf("section %v has no text", sec["title"])
		}
		code, _ := sec["code"].(map[string]any)
		if code == nil {
			if sec["entry"] != nil {
				t.Fatalf("an uncoded section may carry text only: %v", sec["title"])
			}
			continue
		}
		c := code["coding"].([]any)[0].(map[string]any)["code"].(string)
		kind, ok := want[c]
		if !ok || seen[c] {
			t.Fatalf("unexpected or repeated section code %s", c)
		}
		seen[c] = true
		entries, _ := sec["entry"].([]any)
		for _, e := range entries {
			target := byURL[e.(map[string]any)["reference"].(string)]
			if target["resourceType"] != kind {
				t.Fatalf("section %s holds a %v", c, target["resourceType"])
			}
		}
	}
	if len(seen) != len(want) {
		t.Fatalf("sections present: %v", seen)
	}
	// One resource per thing the patient said they have. Nothing denied,
	// uncertain or about someone else becomes a resource.
	if kinds["Condition"] != 1 || kinds["MedicationStatement"] != 1 || kinds["AllergyIntolerance"] != 1 || kinds["FamilyMemberHistory"] != 1 || kinds["Patient"] != 1 || kinds["Encounter"] != 1 || kinds["Composition"] != 1 {
		t.Fatalf("resources: %v", kinds)
	}
	text := string(raw)
	for _, denied := range []string{"Fever", "Known allergies", "Heart disease", "my colleague coughs too", "I take no other medicines"} {
		if !strings.Contains(text, denied) {
			t.Fatalf("%q was dropped from the record's text", denied)
		}
	}
	for _, e := range bundle.Entry {
		r := e.Resource
		blob, _ := json.Marshal(r)
		switch r["resourceType"] {
		case "Patient":
			ids := r["identifier"].([]any)
			if len(ids) != 2 || r["name"].([]any)[0].(map[string]any)["text"] != "Synthetic Patient" || r["birthDate"] != "1985" || r["gender"] != nil {
				t.Fatalf("patient: %s", blob)
			}
			for _, id := range ids {
				i := id.(map[string]any)
				if i["type"] == nil || i["value"] == "" {
					t.Fatalf("a patient identifier needs a type and a value: %s", blob)
				}
			}
			if !strings.Contains(string(blob), `"code":"MR"`) || !strings.Contains(string(blob), `"code":"ABHA"`) || !strings.Contains(string(blob), "91-7171-1611-7181") {
				t.Fatalf("patient identifiers: %s", blob)
			}
		case "Encounter":
			if r["status"] == nil || r["class"].(map[string]any)["code"] != "AMB" {
				t.Fatalf("encounter: %s", blob)
			}
		case "Condition":
			if r["code"].(map[string]any)["text"] != b.Concern || r["code"].(map[string]any)["coding"] != nil || r["subject"] == nil || !strings.Contains(string(blob), `"code":"unconfirmed"`) {
				t.Fatalf("the concern must be the patient's words, uncoded and unconfirmed: %s", blob)
			}
		case "MedicationStatement":
			if r["status"] == nil || r["medicationCodeableConcept"].(map[string]any)["text"] != "Example A tablet" || r["medicationReference"] != nil || r["subject"] == nil {
				t.Fatalf("medicine: %s", blob)
			}
		case "AllergyIntolerance":
			if r["code"].(map[string]any)["text"] != "Penicillin allergy" || r["patient"] == nil || r["clinicalStatus"] == nil || !strings.Contains(string(blob), `"code":"unconfirmed"`) {
				t.Fatalf("allergy: %s", blob)
			}
		case "FamilyMemberHistory":
			if r["status"] == nil || r["patient"] == nil || r["relationship"] == nil || len(r["condition"].([]any)) != 1 || !strings.Contains(string(blob), "Diabetes") {
				t.Fatalf("family history: %s", blob)
			}
		}
		// No clinical code is ever assigned to the patient's words.
		if r["resourceType"] != "Composition" && (strings.Contains(string(blob), "snomed.info") || strings.Contains(string(blob), "icd-10")) {
			t.Fatalf("a clinical code was assigned: %s", blob)
		}
	}
	if strings.Contains(text, "<b>") && !strings.Contains(text, "\\u0026lt;b\\u0026gt;") {
		t.Fatal("the patient's words must be escaped in narrative text")
	}
}

// With no record number or ABHA the patient still has the identifier the
// profile requires, labelled as local. A carer's account names the carer.
func TestABDMFallbackIdentifierAndCarer(t *testing.T) {
	b, who := syntheticABDM("daughter")
	who.RecordNumber, who.ABHA, who.BirthYear, who.Clinic = "", "", 0, ""
	raw, _ := json.Marshal(ABDM(b, who))
	text := string(raw)
	if !strings.Contains(text, `"value":"synthetic-patient"`) || !strings.Contains(text, "local to this installation") || strings.Contains(text, `"code":"ABHA"`) || strings.Contains(text, "birthDate") {
		t.Fatalf("fallback identifier: %s", text)
	}
	if !strings.Contains(text, `"resourceType":"RelatedPerson"`) || !strings.Contains(text, "daughter supplied these answers on their behalf") {
		t.Fatal("a carer's account must name who answered")
	}
	// The same history exports to the same document identifiers.
	again, _ := json.Marshal(ABDM(b, who))
	if string(again) != text {
		t.Fatal("the export is not deterministic")
	}
}

func TestEarlierDiaryNoticeInExports(t *testing.T) {
	b, who := syntheticABDM("")
	when := time.Date(2025, 4, 5, 6, 7, 8, 0, time.UTC)
	w := clinical.Warning{ID: "w1", FromDiary: true, CreatedAt: when,
		PolicyVersion: "fictional-v1", Message: "Fictional notice from diary.", Rule: "explicit_screen",
		Evidence: clinical.Evidence{AnswerID: "a1", Quote: "Earlier self-report"}}
	b.Warnings = []clinical.Warning{w}
	doc, err := HealthDocument(b, who)
	if err != nil {
		t.Fatal(err)
	}
	for _, check := range []struct {
		name string
		doc  resource
	}{
		{"FHIR", FHIR(b)}, {"ABDM consultation", ABDM(b, who)}, {"ABDM history", doc},
	} {
		t.Run(check.name, func(t *testing.T) {
			raw, err := json.Marshal(check.doc)
			if err != nil {
				t.Fatal(err)
			}
			for _, word := range []string{w.Message, when.Format(time.RFC3339), w.PolicyVersion, "Earlier diary notice"} {
				if !strings.Contains(string(raw), word) {
					t.Fatal("missing", word)
				}
			}
			if strings.Contains(string(raw), "ACTIVE") {
				t.Fatal("presented an earlier event as active")
			}
		})
	}
	e := clinical.Encounter{EncounterIdentity: clinical.EncounterIdentity{ID: "fictional"},
		HistoryRecord: clinical.HistoryRecord{HistoryRevision: 1, Answers: []clinical.Answer{{ID: "a1", Active: true, Text: "My walk."}}},
		SafetyRecord:  clinical.SafetyRecord{Warnings: []clinical.Warning{w}}}
	raw, err := json.Marshal(HistoryWithOrigins(e.Report()))
	if err != nil {
		t.Fatal(err)
	}
	h, err := ReadHistory(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(h.Warnings) != 1 || h.Warnings[0] != w || len(h.Origins) == 0 || h.Origins[0].Current || h.Origins[0].Policy != w.PolicyVersion || len(h.Origins[0].DependsOn) != 1 || h.Origins[0].DependsOn[0] != "a1" {
		t.Fatal("history lost time, warning attribution or state")
	}
}
