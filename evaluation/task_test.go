package evaluation

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/ctlplne/healthctl/internal/clinical"
	"github.com/ctlplne/healthctl/internal/provider"
)

func TestTaskTrace(t *testing.T) {
	in := clinical.Input{Task: "assessment", HistoryRevision: 2}
	meta := clinical.ModelMeta{Endpoint: "must-stay-private", ValidatorVersion: clinical.ValidatorVersion, Settings: map[string]any{
		"usage": provider.Usage{Requests: 2, Retries: 1, Repairs: 1, DurationMS: 1234}, "failureReason": "schema_mismatch", "rejected": "must-stay-private"}}
	items := measuredTask(nil, in, meta)
	if len(items) != 1 || items[0].Usage == nil || items[0].Usage.Repairs != 1 || items[0].Revision != 2 || items[0].Failure != "schema_mismatch" {
		t.Fatal(items)
	}
	b, err := json.Marshal(items)
	if err != nil || strings.Contains(string(b), "must-stay-private") {
		t.Fatal("private fields")
	}
	if measuredTask(nil, in, clinical.ModelMeta{Provider: "evaluation-fixture"}) != nil {
		t.Fatal("changed fixture")
	}
}

type measurementFixture struct {
	Fixture
	Secret string
}

func (m measurementFixture) Propose(_ context.Context, _ clinical.Input) (clinical.Proposal, clinical.ModelMeta, error) {
	return clinical.Proposal{}, clinical.ModelMeta{ValidatorVersion: clinical.ValidatorVersion, Settings: map[string]any{"failureReason": "timeout"}}, context.DeadlineExceeded
}

func TestTaskReportMeter(t *testing.T) {
	m := &ReportMeter{Model: measurementFixture{Secret: "must-stay-private"}, Repetition: 2}
	_, _, err := m.Propose(t.Context(), clinical.Input{Task: "interview"})
	if err != context.DeadlineExceeded || len(m.Measurements) != 1 || m.Measurements[0].Failure != "timeout" {
		t.Fatal(err, m.Measurements)
	}
	b, err := json.Marshal(m)
	if err != nil || strings.Contains(string(b), "must-stay-private") || !strings.Contains(string(b), `"repetition":2`) {
		t.Fatal(string(b), err)
	}
}
