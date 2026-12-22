package server

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ctlplne/healthctl/internal/clinical"
	"github.com/ctlplne/healthctl/internal/provider"
)

func TestRejectionReasonsRecordedPostgres(t *testing.T) {
	db, _, _ := testStore(t)
	s := newTestServer(db, io.Discard)
	c := caller{h: s.Handler()}
	c.signup(t)
	cfg := provider.Config{Kind: "openai", Model: "fixture"}
	s.recordModelUsage(t.Context(), 1, cfg, provider.Metadata{Usage: provider.Usage{Requests: 1, Reported: 1}}, nil, []clinical.Rejection{{Field: "findings", Index: 0, Reason: clinical.ReasonNegated}, {Field: "findings", Index: 2, Reason: clinical.ReasonNegated}, {Field: "choices", Index: 1, Reason: clinical.ReasonAdvice}})
	s.recordModelUsage(t.Context(), 1, cfg, provider.Metadata{FailureReason: clinical.ReasonMultipleQuestions, Usage: provider.Usage{Requests: 2, Reported: 2}}, errors.New("failed"), nil)
	var metrics struct {
		Validation struct {
			ValidatorVersion string
			DroppedItems     map[string]int
			FailedCalls      map[string]int
		}
	}
	check(t, c.call("GET", "/api/qualification", nil), 200, &metrics)
	v := metrics.Validation
	if v.ValidatorVersion != clinical.ValidatorVersion || v.DroppedItems[clinical.ReasonNegated] != 2 || v.DroppedItems[clinical.ReasonAdvice] != 1 || v.FailedCalls[clinical.ReasonMultipleQuestions] != 1 {
		t.Fatalf("validation outcomes were not recorded: %+v", v)
	}
}

func TestProvenanceValidatorVersionPostgres(t *testing.T) {
	db, _, _ := testStore(t)
	s := newTestServer(db, io.Discard)
	c := caller{h: s.Handler()}
	c.signup(t)
	demo := clinical.ProviderRef{Kind: "demo", Model: "synthetic", Structured: "auto"}
	selectProvider(t, c, demo)
	var e clinical.Encounter
	check(t, c.call("POST", "/api/encounters", intake(demo, clinical.DemoConcern)), 200, &e)
	if len(e.Turns) == 0 {
		t.Fatal("the demo interview made no turn")
	}
	meta := e.Turns[0].Meta
	if meta.ValidatorVersion != clinical.ValidatorVersion || len(meta.InputHash) != 24 {
		t.Fatalf("provenance lacks the validator version or input hash: %+v", meta)
	}
	var report clinical.Report
	check(t, c.call("GET", "/api/encounters/"+e.ID+"/export", nil), 200, &report)
	if report.PolicyReview.Version != clinical.PolicyVersion || report.PolicyReview.Status != "development" {
		t.Fatalf("the export must state the policy review status: %+v", report.PolicyReview)
	}
}

func TestClinicalConnectionProbe(t *testing.T) {
	s := &Server{}
	_ = s
	in := clinical.Input{Task: "interview", Answers: []clinical.Answer{{ID: "a1", Kind: "concern", Text: "Synthetic connection check: a mild cough for two days, no fever.", Active: true}}}
	good := clinical.Proposal{Action: "ask", Question: "When did the cough start?", Reason: "Timing helps.", Findings: []clinical.FindingProposal{{Evidence: clinical.Evidence{AnswerID: "a1", Quote: "a mild cough for two days"}, Concept: "cough", Status: "reported_present", Subject: "self"}}}
	if _, _, err := clinical.Sanitize(in, good); err != nil {
		t.Fatalf("a correct probe answer must pass: %v", err)
	}
	bad := clinical.Proposal{Action: "ask", Question: "When? Why?", Reason: "x"}
	if _, _, err := clinical.Sanitize(in, bad); clinical.ReasonOf(err) == "" {
		t.Fatal("an invalid probe answer must fail with a reason code")
	}
}

func TestConnectionAccountingPostgres(t *testing.T) {
	mock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		content := `{"status":"ready"}`
		if !strings.Contains(string(body), "Check the configured model connection.") {
			b, _ := json.Marshal(clinical.Proposal{Action: "ask", Question: "When did the change start?", Reason: "Timing is still unknown.", Choices: []string{"Today", "Yesterday"}, Outstanding: []string{}, Findings: []clinical.FindingProposal{}, UrgentEvidence: []clinical.Evidence{}, Items: []clinical.Item{}})
			content = string(b)
		}
		json.NewEncoder(w).Encode(object{"model": "synthetic-setup", "choices": []any{object{"finish_reason": "stop", "message": object{"role": "assistant", "content": content}}}})
	}))
	defer mock.Close()
	cfg := provider.Config{Kind: "compatible", Model: "synthetic-setup", Endpoint: mock.URL + "/v1", Structured: "auto"}
	t.Setenv("CLINICAL_ALLOWED_ENDPOINTS", cfg.Endpoint)
	db, _, _ := testStore(t)
	s := newTestServer(db, io.Discard)
	c := caller{h: s.Handler()}
	c.signup(t)
	check(t, c.call("POST", "/api/settings/test", object{"provider": cfg}), 200, nil)
	s.recordOperation(t.Context(), 1, "", provider.Config{Kind: "openai", Model: provider.TranscriptionModel},
		provider.Metadata{FailureReason: "transport", Usage: provider.Usage{Requests: 1}}, errors.New("fictional private failure"), nil, "transcription", "dictation")
	var snap struct{ TaskActivity []taskObservation }
	resp := c.call("GET", "/api/installation/operations?download=1", nil)
	check(t, resp, 200, &snap)
	if len(snap.TaskActivity) != 3 {
		t.Fatalf("expected three operations %+v", snap)
	}
	for i, expected := range []string{"connection/interview", "connection/probe", "dictation/transcription"} {
		actual := snap.TaskActivity[i]
		if actual.Purpose+"/"+actual.Task != expected || actual.Operations != 1 || actual.Requests != 1 || (actual.Failures == 1) != (i == 2) {
			t.Fatalf("unexpected operation %+v", actual)
		}
	}
	var metrics struct {
		Usage      struct{ Operations int }
		Validation struct{ FailedCalls map[string]int }
	}
	qualification := c.call("GET", "/api/qualification", nil)
	check(t, qualification, 200, &metrics)
	if metrics.Usage.Operations != 0 || len(metrics.Validation.FailedCalls) != 0 {
		t.Fatal("setup work counted as encounter observations")
	}
	for _, secret := range []string{"fictional private failure", "synthetic-setup", mock.URL, "mild cough for two days", "gpt-4o-transcribe"} {
		if strings.Contains(resp.Body.String(), secret) || strings.Contains(qualification.Body.String(), secret) {
			t.Fatal("setup metadata disclosed")
		}
	}
	var n int
	if err := db.DB.QueryRow(`SELECT count(*) FROM model_operations WHERE purpose<>'encounter' AND encounter_id IS NULL AND schema_version<>'' AND status='returned'`).Scan(&n); err != nil || n != 2 {
		t.Fatalf("missing response versions %d %v", n, err)
	}
	if _, err := db.DB.Exec("UPDATE model_operations SET purpose='connection' WHERE purpose='dictation'"); err == nil {
		t.Fatal("accepted a mislabeled recording")
	}
}
