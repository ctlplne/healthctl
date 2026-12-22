package clinical

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
)

type arithmeticRule struct {
	ID, Role, Unit, Source string
	Age                    int
	Inputs                 []string
}
type arithmeticPolicy struct {
	Version, Owner, Locale, Population, Reassessment, Rights string
	Review                                                   contentReview
	Conversions                                              map[string]float64
	Registry                                                 []arithmeticRule
}

var arithmetic = func() arithmeticPolicy {
	const name = "calculators.json"
	var r arithmeticPolicy
	readContentFile(name, &r)
	if r.Version != "arithmetic-development-1" || r.Review.Status != contentDevelopment || r.Rights == "" || r.Population == "" || r.Owner == "" || r.Reassessment == "" || len(r.Registry) != 7 {
		contentFail(name, "incomplete or activated development registry")
	}
	seen := map[string]bool{}
	for _, rule := range r.Registry {
		if seen[rule.ID] || rule.Age < 18 || rule.Unit == "" || len(rule.Inputs) == 0 || !strings.HasPrefix(rule.Source, "https://") || rule.Role != "clinician" && !(rule.ID == "bmi" && rule.Role == "personal") {
			contentFail(name, "invalid calculator")
		}
		seen[rule.ID] = true
	}
	for _, key := range []string{"in", "cm", "m", "kg", "lb", "creatinineDivisor"} {
		if r.Conversions[key] <= 0 {
			contentFail(name, "missing conversion")
		}
	}
	return r
}()

type NumberInput struct {
	Value  float64 `json:"value"`
	Unit   string  `json:"unit"`
	Source string  `json:"source"`
}
type ArithmeticResult struct {
	ID           string                 `json:"id"`
	Version      string                 `json:"version"`
	Citation     string                 `json:"citation"`
	History      int                    `json:"history"`
	Observations int                    `json:"observations"`
	Inputs       map[string]NumberInput `json:"inputs"`
	Value        float64                `json:"value"`
	Unit         string                 `json:"unit"`
}

func (v ArithmeticResult) Current(history, measurements int) bool {
	return v.Version == arithmetic.Version && v.History == history && v.Observations == measurements
}

// exercise is internal. There is deliberately no arbitrary instrument route.
// The only result exported to the rehearsal client is a noninterpreted BMI.
func (e *Encounter) exercise(name, role string, obs int, in map[string]NumberInput) (ArithmeticResult, error) {
	var out ArithmeticResult
	if !e.Demo || e.ScopeReason != "" || e.PregnancyRelated || e.HistoryRevision < 1 || e.ConfirmedRevision != e.HistoryRevision {
		return out, errors.New("requires a confirmed fictional adult history")
	}
	idx := slices.IndexFunc(arithmetic.Registry, func(v arithmeticRule) bool { return v.ID == name })
	if idx < 0 {
		return out, errors.New("unknown calculation")
	}
	r := arithmetic.Registry[idx]
	if role != "clinician" && role != r.Role || e.Age < r.Age {
		return out, errors.New("outside the permitted role or population")
	}
	result := ArithmeticResult{ID: name, Version: arithmetic.Version, Citation: r.Source, History: e.HistoryRevision, Observations: obs, Inputs: map[string]NumberInput{}, Unit: r.Unit}
	maxItem := 1.
	if name == "phq-9" || name == "gad-7" {
		maxItem = 3
	}
	if name == "audit-c" {
		maxItem = 4
	}
	conv := arithmetic.Conversions
	for _, k := range r.Inputs {
		v, ok := in[k]
		if !ok || strings.TrimSpace(v.Source) == "" {
			return out, fmt.Errorf("missing %s or its source", k)
		}
		if math.IsInf(v.Value, 0) || math.IsNaN(v.Value) {
			return out, fmt.Errorf("invalid %s", k)
		}
		result.Inputs[k] = v
		switch k {
		case "height", "weight", "creatinine":
			if v.Value <= 0 {
				return out, fmt.Errorf("invalid %s", k)
			}
		default:
			if v.Unit != "points" || v.Value < 0 || v.Value > maxItem || math.Trunc(v.Value) != v.Value {
				return out, fmt.Errorf("invalid %s", k)
			}
			result.Value += v.Value
		}
	}
	if len(in) != len(r.Inputs) {
		return out, errors.New("unexpected inputs")
	}
	switch name {
	case "bmi":
		h, w := in["height"], in["weight"]
		if !slices.Contains([]string{"cm", "m", "in"}, h.Unit) || !slices.Contains([]string{"kg", "lb"}, w.Unit) {
			return out, errors.New("unsupported height or weight unit")
		}
		m := h.Value * conv[h.Unit]
		result.Value = w.Value * conv[w.Unit] / (m * m)
	case "egfr-2021":
		v := in["creatinine"]
		x := v.Value
		switch v.Unit {
		case "mg/dL":
		case "µmol/L", "μmol/L":
			x /= conv["creatinineDivisor"]
		default:
			return out, errors.New("unsupported creatinine unit")
		}
		k, alpha, factor := 0.9, -0.302, 1.
		if in["female"].Value == 1 {
			k, alpha, factor = 0.7, -0.241, 1.012
		}
		result.Value = 142 * math.Pow(math.Min(x/k, 1), alpha) * math.Pow(math.Max(x/k, 1), -1.2) * math.Pow(0.9938, float64(e.Age)) * factor
	case "cha2ds2-vasc":
		result.Value += in["priorStrokeTiaEmbolism"].Value
		if e.Age >= 75 {
			result.Value += 2
		} else if e.Age >= 65 {
			result.Value++
		}
	}
	if math.IsNaN(result.Value) || math.IsInf(result.Value, 0) {
		return out, errors.New("invalid arithmetic")
	}
	return result, nil
}

func (e *Encounter) ExerciseBMI(role string, rev int, height, weight NumberInput) (ArithmeticResult, error) {
	return e.exercise("bmi", role, rev, map[string]NumberInput{"height": height, "weight": weight})
}

// Run the independent safety path on a saved response, even if an instrument
// is incomplete, disabled, or the clinician cannot compute its total.
func (e *Encounter) screenQuestionnaire(instrument string, item int, answerID, emergency string) {
	if instrument != "phq-9" || item != 9 {
		return
	}
	a := e.answer(answerID)
	if a == nil || !slices.Contains([]string{"1", "2", "3"}, strings.TrimSpace(a.Text)) {
		return
	}
	e.addWarning(Evidence{AnswerID: a.ID, Quote: a.Text}, "phq9_item9", warningEmergency, emergency)
	e.Pending = ""
	e.State = StateInterrupted
}
