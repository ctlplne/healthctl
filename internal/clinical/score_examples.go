package clinical

import "fmt"

// ScoreExample is a calculation on one fixed software fixture. No route
// accepts answers or a chart for these unapproved instruments.
type ScoreExample struct {
	Result                  ArithmeticResult `json:"result"`
	Age                     int              `json:"age"`
	Basis                   string           `json:"basis"`
	Missing                 string           `json:"missing"`
	Interrupted             bool             `json:"interrupted,omitempty"`
	OutdatedAfterCorrection bool             `json:"outdatedAfterCorrection"`
}

// RehearseScores keeps the demonstration detached from all persisted
// encounters. It exercises the same input and revision checks as the registry.
func RehearseScores() ([]ScoreExample, error) {
	var examples []ScoreExample
	for _, rule := range arithmetic.Registry {
		var e Encounter
		e.Age, e.Demo, e.HistoryRevision, e.ConfirmedRevision = 40, true, 1, 1
		inputs := map[string]NumberInput{}
		source := "Fictional clinician entry"
		basis := "Synthetic boundary inputs"
		switch rule.ID {
		case "bmi":
			basis = "NHS worked example"
			inputs["height"] = NumberInput{1.70, "m", "Fictional measurement 1"}
			inputs["weight"] = NumberInput{70, "kg", "Fictional measurement 2"}
		case "egfr-2021":
			basis = "National Kidney Foundation verification case"
			e.Age = 18
			inputs["creatinine"] = NumberInput{0.71, "mg/dL", "Fictional report row 1"}
			inputs["female"] = NumberInput{1, "points", source}
		case "phq-9", "gad-7", "audit-c":
			for i, k := range rule.Inputs {
				inputs[k] = NumberInput{float64(i % 2), "points", fmt.Sprintf("Fictional response %d", i+1)}
			}
			if rule.ID == "phq-9" {
				inputs["q9"] = NumberInput{1, "points", "Fictional response 9"}
			}
		case "cha2ds2-vasc", "centor":
			if rule.ID == "cha2ds2-vasc" {
				e.Age = 75
			}
			for i, k := range rule.Inputs {
				inputs[k] = NumberInput{float64(i % 2), "points", source}
			}
		default:
			return nil, fmt.Errorf("missing arithmetic fixture for %s", rule.ID)
		}
		value, err := e.exercise(rule.ID, "clinician", 2, inputs)
		if err != nil {
			return nil, err
		}
		// Model an incomplete questionnaire independently of scoring.
		delete(inputs, rule.Inputs[0])
		interrupted := false
		if rule.ID == "phq-9" {
			a := e.appendAnswer("reply", "Fictional response 9", fmt.Sprint(inputs["q9"].Value), "", "")
			e.screenQuestionnaire(rule.ID, 9, a.ID, "")
			interrupted = e.State == StateInterrupted && e.hasWarning()
			if !interrupted {
				return nil, fmt.Errorf("missing independent interruption")
			}
		}
		_, missing := e.exercise(rule.ID, "clinician", 2, inputs)
		if missing == nil {
			return nil, fmt.Errorf("incomplete fixture calculated for %s", rule.ID)
		}
		e.changed()
		examples = append(examples, ScoreExample{Result: value, Age: e.Age, Basis: basis, Missing: missing.Error(), Interrupted: interrupted, OutdatedAfterCorrection: !value.Current(e.HistoryRevision, 2)})
	}
	return examples, nil
}
