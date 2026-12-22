package interchange

import (
	"bytes"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ctlplne/healthctl/internal/clinical"
)

// Exercise the handoff with the same active report_entry shape produced by
// review. An approved report row is distinct from the user's own account.
func TestABDMReportedHistoryBoundary(t *testing.T) {
	b, who := syntheticABDM("sibling")
	b.Demo = true
	b.Concern = "Help me understand my routine screening. No symptoms."
	b.Warnings[0].PolicyVersion = "test-policy-3"
	b.Warnings[0].CreatedAt = b.UpdatedAt
	b.Warnings[0].Level = "prompt"
	row := b.Facts[2]
	row.ID, row.SourceType, row.DocumentID, row.Status = "r1", "report_entry", "file", "documented"
	row.Concept, row.Quote = "RowMarker", "RowQuote"
	old := b.Facts[2]
	old.SourceOutdated, old.Quote = true, "OldQuote"
	e := &clinical.Encounter{}
	e.ReportFirst = true
	e.Facts = []clinical.Fact{row, old}
	handoff := FromEncounter(e)
	b.Facts = handoff.Facts
	b.ReportFirst = handoff.ReportFirst
	b.ReportFindings = []clinical.ReportExtract{{Name: row.Concept, Quote: row.Quote}}
	consultation := ABDM(b, who)
	raw, err := json.Marshal(consultation)
	if err != nil {
		t.Fatal(err)
	}
	for _, prohibited := range []string{"RowMarker", "RowQuote", "OldQuote", "MedicationStatement", `"resourceType":"Condition"`} {
		if bytes.Contains(raw, []byte(prohibited)) {
			t.Errorf("unexpected outpatient payload %q", prohibited)
		}
	}
	for _, required := range []string{"FICTIONAL EXERCISE", b.Concern, "test-policy-3", b.Warnings[0].Message, "report rows"} {
		if !bytes.Contains(raw, []byte(required)) {
			t.Errorf("missing outpatient context %q", required)
		}
	}
	doc, err := HealthDocument(b, who)
	if err != nil {
		t.Fatal(err)
	}
	attachment := doc["entry"].([]resource)[3]["resource"].(resource)["content"].([]resource)[0]["attachment"].(resource)
	pdf, err := base64.StdEncoding.DecodeString(attachment["data"].(string))
	if err != nil {
		t.Fatal(err)
	}
	for _, prohibited := range []string{"RowMarker", "RowQuote", "OldQuote"} {
		if bytes.Contains(pdf, []byte(hex.EncodeToString([]byte(prohibited)))) {
			t.Errorf("history PDF includes %q", prohibited)
		}
	}
	if !bytes.Contains(pdf, []byte(hex.EncodeToString([]byte("test-policy-3")))) {
		t.Error("missing warning policy in attachment")
	}
	// Selected report data remains in the separate R4 observations path.
	full, err := json.Marshal(FHIR(b))
	if err != nil || !strings.Contains(string(full), "RowQuote") {
		t.Fatal("separate report export lost the reviewed row", err)
	}
}

func TestABDMReportFirstWithoutRows(t *testing.T) {
	b, who := syntheticABDM("carer")
	who.RecordNumber, who.ABHA, who.BirthYear = "", "", 0
	e := &clinical.Encounter{}
	e.ReportFirst, e.Demo = true, true
	e.ID, e.Concern, e.Age, e.UpdatedAt = b.ID, "Review my report.", b.Age, b.UpdatedAt
	e.HistoryRevision = b.HistoryRevision
	b = FromEncounter(e)
	raw, err := json.Marshal(ABDM(b, who))
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(raw, []byte(`"resourceType":"Condition"`)) || !bytes.Contains(raw, []byte(b.Concern)) {
		t.Error("the opening question was encoded as an active condition or lost")
	}
	if !bytes.Contains(raw, []byte(`"code":"PI"`)) || bytes.Contains(raw, []byte(`"code":"ABHA"`)) || bytes.Contains(raw, []byte(`"code":"MR"`)) {
		t.Error("missing or misrepresented installation-only identifier")
	}
	if dir := os.Getenv("HEALTHCTL_FIXTURE_DIR"); dir != "" {
		if err := os.WriteFile(filepath.Join(dir, "abdm-report.json"), raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
}
