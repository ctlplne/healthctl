// Package contextual links a condition's educational sources to the patient's confirmed findings.
package contextual

import (
	"strings"

	"github.com/ctlplne/healthctl/internal/clinical"
	"github.com/ctlplne/healthctl/internal/evidence"
)

// CurrentSelfReport is the common gate for manual research and contextual
// explanations. A report measurement and a historical observation are not
// interchangeable with a current symptom reported in a patient answer.
func CurrentSelfReport(f clinical.Fact) bool {
	return f.Status == "reported_present" && currentStatement(f)
}

func currentStatement(f clinical.Fact) bool {
	if f.ID == "" || !f.Active || f.SourceOutdated || !f.Confirmed || f.Subject != "self" || f.SourceType != "patient_answer" {
		return false
	}
	switch strings.ToLower(strings.TrimSpace(f.TimeContext)) {
	case "", "current", "currently", "ongoing", "today", "right now", "now", "present":
		return true
	}
	return false
}

// ForComparison intentionally keeps denials and uncertainty out of the
// affirmative finding map. Only IDs and concepts leave the history layer.
func ForComparison(facts []clinical.Fact, conflicts []clinical.Contradiction, answers []clinical.Answer) evidence.ChartInputs {
	byID := make(map[string]clinical.Answer, len(answers))
	for _, a := range answers {
		if _, ambiguous := byID[a.ID]; ambiguous {
			byID[a.ID] = clinical.Answer{}
			continue
		}
		byID[a.ID] = a
	}
	counts := map[string]int{}
	for _, f := range facts {
		counts[f.ID]++
	}
	inputs := evidence.ChartInputs{Reported: map[string]string{}, Denied: map[string]string{}, Uncertain: map[string]string{}, Disputed: map[string]bool{}}
	for _, f := range facts {
		if !currentStatement(f) || strings.TrimSpace(f.Concept) == "" {
			continue
		}
		a := byID[f.AnswerID]
		if counts[f.ID] != 1 || a.ID == "" || !a.Active || a.SourceOutdated || a.By != "" ||
			f.StartByte < 0 || f.EndByte > len(a.Text) || f.StartByte >= f.EndByte ||
			strings.TrimSpace(f.Quote) == "" || a.Text[f.StartByte:f.EndByte] != f.Quote {
			continue
		}
		switch f.Status {
		case "reported_present":
			inputs.Reported[f.ID] = f.Concept
		case "explicitly_denied":
			inputs.Denied[f.ID] = f.Concept
		case "uncertain":
			inputs.Uncertain[f.ID] = f.Concept
		}
	}
	for _, c := range conflicts {
		for _, id := range c.FactIDs {
			if inputs.Reported[id] != "" || inputs.Denied[id] != "" || inputs.Uncertain[id] != "" {
				inputs.Disputed[id] = true
			}
		}
	}
	return inputs
}

func Explain(cat evidence.Catalog, e *clinical.Encounter, index int, item clinical.Item) evidence.Support {
	facts := map[string]string{}
	for _, id := range item.Supporting {
		for _, f := range e.Facts {
			if f.ID == id && CurrentSelfReport(f) {
				facts[id] = f.Concept
			}
		}
	}
	return cat.ExplainForHistory(index, item.Name, item.ClinicalTerm, e.Age, facts)
}
