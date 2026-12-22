package clinical

import (
	"slices"
	"strings"
)

type medicineRules struct {
	Version, Owner, Locale, Population, Reassessment, Source, Duplicate, Allergy string
	Review                                                                       contentReview
	Classes                                                                      []struct {
		Name    string
		Members []string
	}
	Pairs []struct{ Left, Right, Severity, Source, Quote string }
}

var checkRules = func() medicineRules {
	var v medicineRules
	const file = "medicine-checks.json"
	readContentFile(file, &v)
	if v.Version != "fictional-1" || v.Source == "" || v.Review.Status != contentDevelopment || v.Owner == "" || v.Locale == "" || v.Population == "" || v.Reassessment == "" || v.Duplicate == "" || v.Allergy == "" {
		contentFail(file, "missing development metadata")
	}
	for _, p := range v.Pairs {
		if p.Left == p.Right || p.Left == "" || p.Right == "" || p.Quote == "" || p.Source == "" || p.Severity != "serious" && p.Severity != "check" {
			contentFail(file, "invalid fictional pair")
		}
	}
	for _, c := range v.Classes {
		if c.Name == "" || len(c.Members) == 0 {
			contentFail(file, "invalid fictional class")
		}
	}
	return v
}()

type MedicineFinding struct {
	Left     string `json:"left"`
	Right    string `json:"right"`
	Kind     string `json:"kind"`
	Severity string `json:"severity"`
	Reason   string `json:"reason"`
	Source   string `json:"source"`
	Quote    string `json:"quote"`
}
type MedicineChecks struct {
	History   int               `json:"history"`
	Version   string            `json:"version"`
	Stale     bool              `json:"stale"`
	Checked   int               `json:"checked"`
	Unchecked []string          `json:"unchecked"`
	Findings  []MedicineFinding `json:"findings"`
	Truncated bool              `json:"truncated"`
}

func (e *Encounter) medicineChecks() MedicineChecks {
	r := checkRules
	out := MedicineChecks{History: e.HistoryRevision, Version: r.Version, Unchecked: []string{}, Findings: []MedicineFinding{}}
	type part struct{ id, name string }
	var ingredients, allergies []part
	for _, f := range e.Facts {
		if !f.Active || f.SourceOutdated || !f.Confirmed || f.Status != "reported_present" || f.Subject != "self" {
			continue
		}
		switch f.Category {
		case "medication":
			if f.Medicine == nil || f.Medicine.Status != "selected" || len(f.Medicine.Ingredients) == 0 {
				out.Unchecked = append(out.Unchecked, f.ID)
				continue
			}
			out.Checked++
			for _, a := range f.Medicine.Ingredients {
				ingredients = append(ingredients, part{f.ID, a.Name})
			}
		case "allergy":
			var substance string
			if a := e.answer(f.AnswerID); a != nil && !a.SourceOutdated {
				for _, entry := range a.Entries {
					if entryLine(*backgroundByID("allergies"), entry) == f.Quote {
						substance = strings.ToLower(strings.TrimSpace(entry["substance"]))
					}
				}
			}
			if substance != "" {
				allergies = append(allergies, part{f.ID, substance})
			} else {
				out.Unchecked = append(out.Unchecked, f.ID)
			}
		}
	}
	add := func(a, b part, kind, severity, why, source, quote string) {
		if len(out.Findings) >= 100 {
			out.Truncated = true
			return
		}
		out.Findings = append(out.Findings, MedicineFinding{a.id, b.id, kind, severity, why, source, quote})
	}
	for i, a := range ingredients {
		if out.Truncated {
			break
		}
		for _, b := range ingredients[:i] {
			if a.id == b.id {
				continue
			}
			if a.name == b.name {
				add(a, b, "duplicate", "check", a.name, r.Source, r.Duplicate)
			}
			for _, p := range r.Pairs {
				if a.name == p.Left && b.name == p.Right || a.name == p.Right && b.name == p.Left {
					add(a, b, "pair", p.Severity, a.name+" + "+b.name, p.Source, p.Quote)
				}
			}
		}
		for _, b := range allergies {
			if a.name == b.name {
				add(a, b, "reported allergy", "check", b.name, r.Source, r.Allergy)
			}
			for _, c := range r.Classes {
				if b.name == c.Name && slices.Contains(c.Members, a.name) {
					add(a, b, "reported class", "check", a.name+" · "+c.Name, r.Source, r.Allergy)
				}
			}
		}
	}
	return out
}
