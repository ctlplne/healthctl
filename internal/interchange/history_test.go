package interchange

import (
	"encoding/json"
	"testing"

	"github.com/ctlplne/healthctl/internal/clinical"
)

func TestHistoryReader(t *testing.T) {
	e := clinical.Encounter{EncounterIdentity: clinical.EncounterIdentity{ID: "synthetic"}, HistoryRecord: clinical.HistoryRecord{HistoryRevision: 2, ConfirmedRevision: 2, Answers: []clinical.Answer{
		{ID: "a1", Active: false, Text: "A fever."}, {ID: "a2", Active: true, By: "carer", Text: "फिर 5.4 mg. No fever.", Supersedes: "a1"}}, Facts: []clinical.Fact{{ID: "f1", Active: true, StartByte: len("फिर "), EndByte: len("फिर 5.4 mg"), FindingProposal: clinical.FindingProposal{Evidence: clinical.Evidence{AnswerID: "a2", Quote: "5.4 mg"}}}}},
		SafetyRecord: clinical.SafetyRecord{Warnings: []clinical.Warning{{ID: "w1", Message: "Earlier warning.", Active: false}, {ID: "w2", Message: "Current warning.", Active: true}}}}
	old, _ := json.Marshal(e.Report())
	h, err := ReadHistory(old)
	if err != nil || h.ExportVersion != History2 || len(h.Origins) != 6 || h.Origins[0].Current || !h.Origins[1].Current || h.Origins[2].Current || h.Origins[5].Start != len("फिर ") || h.Origins[5].Reporter != "carer" {
		t.Fatalf("lost origin %v %+v", err, h.Origins)
	}
	raw, _ := json.Marshal(h)
	if _, err := ReadHistory(raw); err != nil {
		t.Fatal(err)
	}
	h.Origins[0].Current = true
	raw, _ = json.Marshal(h)
	if _, err := ReadHistory(raw); err == nil {
		t.Fatal("altered attribution accepted")
	}
	h.ExportVersion = "clinical-history/999"
	raw, _ = json.Marshal(h)
	if _, err := ReadHistory(raw); err == nil {
		t.Fatal("unknown version accepted")
	}
}
