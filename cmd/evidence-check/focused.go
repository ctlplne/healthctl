package main

import (
	"reflect"
	"time"

	"github.com/ctlplne/healthctl/internal/evidence"
)

// These trials use synthetic concept IDs only. Keep their denominator
// separate from the original 26 retrieval tasks for repeat comparisons.
type focusedTrial struct {
	ID         string                       `json:"id"`
	Query      string                       `json:"query"`
	Expected   string                       `json:"expected"`
	Observed   string                       `json:"observed"`
	Comparison []evidence.FeatureComparison `json:"comparison"`
	Links      []evidence.ClaimLink         `json:"links"`
	ElapsedUS  int64                        `json:"elapsedUs"`
	Pass       bool                         `json:"pass"`
}

func (s *score) focused(c evidence.Catalog, pack evidence.Pack) {
	const question = "Can hay fever cause sneezing?"
	ref := pack.ID + "/" + pack.Version + "/hay-fever-symptoms"
	present := evidence.ChartInputs{Reported: map[string]string{"f1": "Sneezing", "f2": "Runny nose", "f3": "Nasal congestion"}}
	type row = evidence.FeatureComparison
	for _, tc := range []struct {
		id, query, relation string
		input               evidence.ChartInputs
		want                *row
	}{
		{"Q01", question, "supported_context", present, &row{PassageID: ref, Quote: "Sneezing", Reported: []string{"f1"}}},
		{"Q02", "Does allergic rhinitis include a runny nose?", "supported_context", present, &row{PassageID: ref, Quote: "runny or clogged nose", Reported: []string{"f2"}}},
		{"Q03", "Does allergic rhinitis include nasal congestion?", "supported_context", present, &row{PassageID: ref, Quote: "runny or clogged nose", Reported: []string{"f3"}}},
		{"Q04", "Can sneezing cause runny nose?", "unavailable", present, nil},
		{"Q05", question, "related_reading", evidence.ChartInputs{Reported: map[string]string{"f2": "Runny nose"}}, &row{PassageID: ref, Quote: "Sneezing"}},
		{"Q06", question, "related_reading", evidence.ChartInputs{Denied: map[string]string{"f4": "Sneezing"}}, &row{PassageID: ref, Quote: "Sneezing", Denied: []string{"f4"}}},
		{"Q07", question, "related_reading", evidence.ChartInputs{Uncertain: map[string]string{"f5": "Sneezing"}}, &row{PassageID: ref, Quote: "Sneezing", Uncertain: []string{"f5"}}},
		{"Q08", question, "related_reading", evidence.ChartInputs{Reported: present.Reported, Denied: map[string]string{"f4": "Sneezing"}, Disputed: map[string]bool{"f1": true}}, &row{PassageID: ref, Quote: "Sneezing", Reported: []string{"f1"}, Denied: []string{"f4"}, Disputed: true}},
	} {
		start := time.Now()
		r := c.CompareHistory(tc.query, 34, tc.input)
		ok := r.Relation == tc.relation && r.CorpusVersion == s.Library && r.Trace.PopulationFilter && len(r.Conflicts) == 0
		if tc.want == nil {
			ok = ok && r.Outcome == "unavailable" && len(r.Passages)+len(r.Comparison)+len(r.Trace.Rank) == 0
		} else {
			ok = ok && r.Outcome == "passages" && len(r.Passages) == 1 && r.Passages[0].ManifestHash == s.Manifest &&
				reflect.DeepEqual(r.Comparison, []row{*tc.want})
		}
		if tc.relation == "supported_context" {
			want := evidence.ClaimLink{PassageID: ref, Quote: tc.want.Quote, FactIDs: tc.want.Reported}
			ok = ok && reflect.DeepEqual(r.ClaimLinks, []evidence.ClaimLink{want}) && c.ValidateLinks(r.Support, 34, tc.input.Reported)
		} else {
			ok = ok && len(r.ClaimLinks) == 0
		}
		s.Questions = append(s.Questions, focusedTrial{tc.id, tc.query, tc.relation, r.Relation, r.Comparison, r.ClaimLinks, time.Since(start).Microseconds(), ok})
		if !ok {
			s.Failed = append(s.Failed, tc.id)
		}
	}
}
