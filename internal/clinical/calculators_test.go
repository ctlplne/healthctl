package clinical

import (
	"math"
	"strings"
	"testing"
)

func TestArithmeticRegistry(t *testing.T) {
	e := guided(t, "A fictional exercise")
	e.Demo = true
	e.ConfirmedRevision = e.HistoryRevision
	point := func(v float64) NumberInput { return NumberInput{v, "points", "fixture"} }
	for _, tc := range []struct {
		id                string
		maximum, expected int
	}{{"phq-9", 3, 27}, {"gad-7", 3, 21}, {"audit-c", 4, 12}, {"cha2ds2-vasc", 1, 9}, {"centor", 1, 4}} {
		t.Run(tc.id, func(t *testing.T) {
			e.Age = 75
			in := map[string]NumberInput{}
			for _, r := range arithmetic.Registry {
				if r.ID == tc.id {
					for _, k := range r.Inputs {
						in[k] = point(float64(tc.maximum))
					}
				}
			}
			if _, err := e.exercise(tc.id, "personal", 0, in); err == nil {
				t.Fatal("personal access")
			}
			res, err := e.exercise(tc.id, "clinician", 0, in)
			if err != nil || res.Value != float64(tc.expected) {
				t.Fatal(err, res)
			}
			for k := range in {
				in[k] = point(0)
			}
			for _, a := range []int{64, 65, 74, 75} {
				e.Age = a
				v, err := e.exercise(tc.id, "clinician", 0, in)
				want := 0.
				if tc.id == "cha2ds2-vasc" {
					want = map[int]float64{64: 0, 65: 1, 74: 1, 75: 2}[a]
				}
				if err != nil || v.Value != want {
					t.Fatal(a, v, err)
				}
			}
			for k := range in {
				in[k] = point(float64(tc.maximum + 1))
				if _, err := e.exercise(tc.id, "clinician", 0, in); err == nil {
					t.Fatal("out of range")
				}
				delete(in, k)
				if _, err := e.exercise(tc.id, "clinician", 0, in); err == nil || !strings.Contains(err.Error(), k) {
					t.Fatal("missing reason")
				}
				in[k] = point(0)
			}
		})
	}
	for _, tc := range []struct {
		age                       int
		creatinine, sex, expected float64
	}{{65, 1, 1, 62.520294}, {60, 1, 0, 86.16262}, {25, 0.65, 1, 125.227634}} {
		e.Age = tc.age
		for u, k := range map[string]float64{"mg/dL": 1, "µmol/L": 88.4} {
			res, err := e.exercise("egfr-2021", "clinician", 2, map[string]NumberInput{"creatinine": {tc.creatinine * k, u, "synthetic row"}, "female": point(tc.sex)})
			if err != nil || math.Abs(res.Value-tc.expected) > 0.00001 {
				t.Fatal(res, err)
			}
		}
	}
	h, w := NumberInput{180, "cm", "user"}, NumberInput{81, "kg", "user"}
	res, err := e.ExerciseBMI("personal", 4, h, w)
	if err != nil || math.Abs(res.Value-25) > 0.0001 || res.Current(e.HistoryRevision, 5) || res.Current(e.HistoryRevision+1, 4) {
		t.Fatal(res, err)
	}
	h.Value, h.Unit = 180/2.54, "in"
	w.Value, w.Unit = 81/.45359237, "lb"
	result, err := e.ExerciseBMI("clinician", 4, h, w)
	if err != nil || math.Abs(result.Value-25) > 0.0001 {
		t.Fatal(result, err)
	}
	e.Demo = false
	if _, err := e.ExerciseBMI("personal", 4, h, w); err == nil {
		t.Fatal("clinical activation")
	}
}
func TestQuestionnaireWarningIndependent(t *testing.T) {
	for _, value := range []string{"0", "1", "2", "3"} {
		e := guided(t, "Fictional questionnaire")
		a := e.appendAnswer("reply", "Synthetic item 9", value, "", "")
		e.screenQuestionnaire("phq-9", 9, a.ID, "")
		if e.hasWarning() != (value != "0") || (value != "0" && e.State != StateInterrupted) {
			t.Fatal(value, e.Warnings)
		}
		if _, err := e.exercise("phq-9", "clinician", 0, nil); err == nil {
			t.Fatal("incomplete questionnaire scored")
		}
	}
}
