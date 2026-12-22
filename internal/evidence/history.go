package evidence

import "sort"

// ChartInputs contains only checked concept labels and stable IDs. No
// narrative, answer text or chart data belongs in the collection index.
type ChartInputs struct {
	Reported, Denied, Uncertain map[string]string
	Disputed                    map[string]bool
}

type FeatureComparison struct {
	PassageID string   `json:"passageId"`
	Quote     string   `json:"quote"`
	Reported  []string `json:"reported,omitempty"`
	Denied    []string `json:"denied,omitempty"`
	Uncertain []string `json:"uncertain,omitempty"`
	Disputed  bool     `json:"disputed,omitempty"`
}

// HistoryResult is transient and only available to the authorized chart
// reader. Neither a saved assessment nor a standalone search gets these rows.
type HistoryResult struct {
	Support
	Comparison []FeatureComparison `json:"comparison,omitempty"`
}

func (c Catalog) ForHistory(query string, age int, facts map[string]string) Support {
	return c.CompareHistory(query, age, ChartInputs{Reported: facts}).Support
}

// A quotation can contain alternatives. In a focused question matching a
// sibling alias in the same quotation does not establish the requested fact.
func (q question) focus(p Passage) string {
	if q.feature != "" {
		return q.feature
	}
	if !names(p.Conditions, q.topic) {
		return q.topic
	}
	return ""
}

func (row *FeatureComparison) matching(f Feature, focus string, statements map[string]string, disputed map[string]bool) []string {
	var ids []string
	for id, concept := range statements {
		key := normalize(concept)
		if id == "" || (focus != "" && key != focus) || !names(f.Concepts, key) {
			continue
		}
		ids = append(ids, id)
		row.Disputed = row.Disputed || disputed[id]
	}
	sort.Strings(ids)
	return ids
}

func (c Catalog) CompareHistory(query string, age int, facts ChartInputs) HistoryResult {
	c = c.forAge(age)
	q := parseQuestion(query)
	result := c.search(q)
	result.Trace.PopulationFilter = true
	out := HistoryResult{Support: Support{Result: result, Relation: "unavailable", ClaimLinks: []ClaimLink{}}}
	if out.compareOnly() {
		return out
	}
	if result.Outcome != "passages" {
		out.Reason = "No applicable passage was found for this history and question."
		return out
	}
	out.Relation = "related_reading"
	out.Reason = "Local references only. A shared feature does not establish a diagnosis."
	if q.feature != "" {
		out.Reason = result.Reason + " Only the requested feature is compared."
	}
	for _, p := range result.Passages {
		focus := q.focus(p)
		for _, f := range p.Features {
			if focus != "" && !f.matches(focus) {
				continue
			}
			row := FeatureComparison{PassageID: reference(p), Quote: f.Quote}
			row.Reported = row.matching(f, focus, facts.Reported, facts.Disputed)
			row.Denied = row.matching(f, focus, facts.Denied, facts.Disputed)
			row.Uncertain = row.matching(f, focus, facts.Uncertain, facts.Disputed)
			// A combination of statements in a row need not be a logical
			// contradiction. Show the sources and withhold positive support.
			if len(row.Reported) > 0 && len(row.Denied) == 0 && len(row.Uncertain) == 0 && !row.Disputed {
				out.ClaimLinks = append(out.ClaimLinks, ClaimLink{row.PassageID, row.Quote, append([]string(nil), row.Reported...)})
			}
			out.Comparison = append(out.Comparison, row)
		}
	}
	if len(out.ClaimLinks) > 0 {
		if !c.ValidateLinks(out.Support, age, facts.Reported) {
			out.ClaimLinks = []ClaimLink{}
			out.Comparison = nil
		} else {
			out.Relation = "supported_context"
		}
	}
	return out
}
