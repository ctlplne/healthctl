package clinical

import (
	"math"
	"strings"
	"testing"
)

// See docs/v1/calculations.md for the published arithmetic checkpoints.
// These are verification inputs, never chart data or clinical thresholds.
func TestCalculationExamples(t *testing.T) {
	cases, err := RehearseScores()
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]float64{"bmi": 24.2, "egfr-2021": 126, "phq-9": 5, "gad-7": 3, "audit-c": 1, "cha2ds2-vasc": 6, "centor": 2}
	for _, tc := range cases {
		id := tc.Result.ID
		v, ok := want[id]
		got := math.Round(tc.Result.Value)
		if id == "bmi" {
			got = math.Round(tc.Result.Value*10) / 10
		}
		if !ok || got != v || !tc.OutdatedAfterCorrection || !strings.HasPrefix(tc.Missing, "missing ") || tc.Interrupted != (id == "phq-9") {
			t.Errorf("unexpected exercise %+v", tc)
		}
		delete(want, id)
	}
	if len(want) != 0 {
		t.Fatal("missing exercises", want)
	}
}

// NKF Table S1, both sides of the two coefficient boundaries, then older
// adult examples. Compare at the published integer precision in both units.
func TestKidneyEquationCheckpoints(t *testing.T) {
	var e Encounter
	e.Demo, e.HistoryRevision, e.ConfirmedRevision = true, 1, 1
	for _, tc := range []struct {
		age              int
		female, cr, want float64
	}{
		{18, 0, .90, 127}, {18, 0, .91, 125}, {18, 1, .70, 128}, {18, 1, .71, 126},
		{90, 0, .50, 97}, {90, 0, 1.50, 44}, {90, 1, .50, 89}, {90, 1, 1.50, 33},
	} {
		e.Age = tc.age
		for unit, mult := range map[string]float64{"mg/dL": 1, "µmol/L": 88.4, "μmol/L": 88.4} {
			in := map[string]NumberInput{"creatinine": {tc.cr * mult, unit, "fictional row"}, "female": {tc.female, "points", "fictional confirmation"}}
			result, err := e.exercise("egfr-2021", "clinician", 2, in)
			if err != nil || math.Round(result.Value) != tc.want {
				t.Fatalf("verification case %v %q got %v %v", tc, unit, result, err)
			}
			if _, err := e.exercise("egfr-2021", "personal", 2, in); err == nil {
				t.Fatal("personal score")
			}
			delete(in, "female")
			if _, err := e.exercise("egfr-2021", "clinician", 2, in); err == nil || !strings.Contains(err.Error(), "female") {
				t.Fatal("missing input inferred")
			}
		}
	}
	e.Age = 17
	if _, err := e.exercise("egfr-2021", "clinician", 2, map[string]NumberInput{"creatinine": {1, "mg/dL", "example"}, "female": {1, "points", "example"}}); err == nil {
		t.Fatal("underage")
	}
}

// WHO, Know your cardiovascular disease risk, page 13. Only the numerical
// example is used. No interpretation or category is calculated.
func TestSecondPublishedBMIExample(t *testing.T) {
	var e Encounter
	e.Demo, e.Age, e.HistoryRevision, e.ConfirmedRevision = true, 40, 1, 1
	got, err := e.ExerciseBMI("personal", 0, NumberInput{170, "cm", "fictional"}, NumberInput{58, "kg", "fictional"})
	if err != nil || math.Round(got.Value*10) != 201 {
		t.Fatal(got, err)
	}
}
