package clinical

import (
	"strings"
)

// The app's list of condition names. An assessment item whose name is on the
// list is shown with the app's name, clinical term and description. Any other
// name is kept, but labeled as the model's own suggestion. Descriptions are
// development content: none of them has been clinically reviewed yet, so each
// one says so. "Don't miss" lines per pathway are development content too.
const ConditionListVersion = "development-3"

type condition struct {
	Name        string
	Term        string
	Synonyms    []string
	Description string
}

// The list lives in content/conditions.json; see content.go.

func normalName(s string) string {
	return strings.Join(strings.Fields(strings.ToLower(strings.Trim(s, " .,"))), " ")
}

func findCondition(names ...string) (condition, bool) {
	for _, n := range names {
		n = normalName(n)
		if n == "" {
			continue
		}
		for _, c := range conditionList {
			if n == normalName(c.Name) || c.Term != "" && n == normalName(c.Term) {
				return c, true
			}
			for _, s := range c.Synonyms {
				if n == normalName(s) {
					return c, true
				}
			}
		}
	}
	return condition{}, false
}

// renderItems applies the app's names and descriptions. The rationale is
// already built from the cited facts by reviewedRationale.
func renderItems(items []Item) []Item {
	for i := range items {
		c, ok := findCondition(items[i].Name, items[i].ClinicalTerm)
		if !ok {
			items[i].Vetted = false
			items[i].Description = ""
			items[i].DescriptionStatus = ""
			continue
		}
		items[i].Vetted = true
		items[i].Name, items[i].ClinicalTerm = c.Name, c.Term
		items[i].Description = c.Description
		items[i].DescriptionStatus = "development, not clinically reviewed"
	}
	return items
}

// Don't-miss conditions for each pathway. If an assessment doesn't include
// one, the app adds a fixed line asking the user to raise it with a
// clinician. It is never presented as a diagnosis.
// The lines live in the content files; see content.go.

// dontMissLines lists the app's fixed lines for dangerous causes the
// assessment doesn't include.
func dontMissLines(pathways []Pathway, items []Item) []string {
	var out []string
	for _, p := range pathways {
		for _, d := range dontMiss[p.ID] {
			present := false
			for _, it := range items {
				if c, ok := findCondition(it.Name, it.ClinicalTerm); ok && c.Name == d.condition {
					present = true
				}
			}
			if !present && !contains(out, d.line) {
				out = append(out, d.line)
			}
		}
	}
	return out
}

// MarkUnstable compares two runs of the same assessment. A possibility that
// appears in only one run is marked unstable and kept.
func MarkUnstable(first, second []Item) []Item {
	key := func(it Item) string {
		if c, ok := findCondition(it.Name, it.ClinicalTerm); ok {
			return c.Name
		}
		return normalName(it.Name)
	}
	other := map[string]bool{}
	for _, it := range second {
		other[key(it)] = true
	}
	out := append([]Item{}, first...)
	for i := range out {
		out[i].Unstable = !other[key(out[i])]
	}
	return out
}
