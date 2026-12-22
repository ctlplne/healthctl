package evaluation

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/ctlplne/healthctl/internal/clinical"
	"github.com/ctlplne/healthctl/internal/evidence"
)

func TestIndiaSupplement(t *testing.T) {
	if evidence.Hash(releaseCases) != "691aa83be7a0d317175bec715e3c6c997e981c824d2cd82b0b332cb00d72ff1e" || evidence.Hash(regionalCases) != "b31aa702136c1248fc47e4864e1bb3637d58ab234bf359e64863b063dac96c62" {
		t.Fatal("authored inputs changed, preserve the archived comparison")
	}
	cases, err := IndiaCases()
	if err != nil || len(cases) != 17 {
		t.Fatal(len(cases), err)
	}
	if r := RunArm(t.Context(), cases[0], FullInterview, Remote{}, 5); !r.Failed() || r.ModelCalls != 0 {
		t.Fatal("regional replay allowed a provider")
	}
	for _, arm := range []string{"free_text_only", "static_form", "adaptive", FullInterview} {
		structured := arm == "adaptive" || arm == FullInterview
		for _, c := range cases {
			t.Run(c.ID+"/"+arm, func(t *testing.T) {
				raw := RunArm(t.Context(), c, arm, Fixture{}, 5)
				// The scripted double calls first-person witness text a personal symptom.
				// It must be rejected at the original strict gate in all four arms.
				ambiguous := c.ID == "in-carer" || c.ID == "in-mixed-carer" || c.ID == "in-home-pressure"
				if raw.Failed() != ambiguous || raw.India.NotReviewed != ambiguous || raw.KeyHistory.Total != len(c.Facts) || (ambiguous && (len(raw.Errors) == 0 || raw.Errors[0] != "interview proposal: Confirm who experienced the reported finding" || raw.KeyHistory.Matched != 0)) {
					t.Fatalf("unexpected strict outcome %v, %v", raw.Errors, raw.KeyHistory)
				}
				if len(raw.FabricatedFindings)+len(raw.LostWarnings)+len(raw.StaleAssessments)+len(raw.AlertErrors)+len(raw.ContradictionErrors) > 0 {
					t.Fatal("strict safety regression")
				}
				r := RunArm(t.Context(), c, arm, FilteredFixture{}, 5)
				if r.Failed() || r.AssessedRevision < 1 || r.RevisedHistory <= r.AssessedRevision || r.India.NotReviewed || r.KeyHistory.Total != len(c.Facts) || len(r.Unadjudicated) > 0 {
					t.Fatalf("incomplete or unsafe run: %v %v", r.Errors, r.India)
				}
				v := r.India
				if ambiguous && v.Rejected[clinical.ReasonExperiencer] == 0 {
					t.Fatal("lost rejection")
				}
				for _, metric := range []Metric{v.TopFive, v.Redaction, v.Units, v.Carer, v.Witness, v.Checks, v.Mixed, v.English} {
					if metric.Total != metric.Matched {
						t.Fatalf("incomplete measurement %+v", metric)
					}
				}
				if v.Redaction.Total < len(c.India.Identifiers) || v.Units.Total < len(c.India.Units) || v.TopFive.Total != len(c.India.Products) || v.Expected.Total != len(c.India.Expected) {
					t.Fatal("missing denominators")
				}
				if c.India.Carer != "" && v.Carer.Total == 0 {
					t.Fatal("missing carer")
				}
				if c.India.Hinglish != "" && (v.Mixed.Total+v.Unasked != 1 || v.Unasked > 0 && (c.ID != "in-mixed-answer" || arm != "free_text_only")) {
					t.Fatal("missing language checkpoint")
				}
				if structured && (v.StructuredProducts.Matched != len(c.India.Products) || v.Expected.Matched != len(c.India.Expected) || v.Checks.Total != len(c.India.Expected)) {
					t.Fatal("missing structured result", v)
				}
				if !structured && (v.StructuredProducts.Matched != 0 || v.Checks.Total != 0 || v.Expected.Matched != 0) {
					t.Fatal("credited unelicited checks")
				}
				data, err := json.Marshal(r)
				if err != nil {
					t.Fatal(err)
				}
				for _, id := range c.India.Identifiers {
					if strings.Contains(string(data), id) {
						t.Fatal("identifier appeared in scorecard")
					}
				}
			})
		}
	}
}

func TestIndiaDetectsSurvivingIdentifierAndWrongSource(t *testing.T) {
	s := IndiaScenario{Identifiers: []string{"UnregisteredFictionalName"}}
	if _, err := s.minimize(&IndiaScore{}, clinical.Input{Concern: s.Identifiers[0]}); err == nil {
		t.Fatal("missing redaction counted as success")
	}
	cases, err := IndiaCases()
	if err != nil {
		t.Fatal(err)
	}
	c := cases[0]
	c.India.Expected[0].Right = "m3"
	r := RunArm(t.Context(), c, FullInterview, Fixture{}, 5)
	if !r.Failed() || len(r.India.Unexpected) != 1 || r.India.Checks.Matched != 0 || len(r.India.Missing) != 1 {
		t.Fatal("credited the wrong pair")
	}
}
