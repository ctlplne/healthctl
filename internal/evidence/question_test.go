package evidence

import (
	"reflect"
	"strings"
	"testing"
)

func TestSpecificQuestionKeepsFeatureAndConditionTogether(t *testing.T) {
	c := Build([]ActivePack{{Starter(), "first"}})
	for _, query := range []string{"Can sneezing cause runny nose?", "Does dizziness include unsteadiness?", "Can headache lead to throbbing headache?"} {
		if got := c.Search(query); got.Outcome != "unavailable" || len(got.Passages) != 0 || len(got.Trace.Rank) != 0 {
			t.Errorf("feature-only alias treated as a condition for %q", query)
		}
	}
	for _, tc := range []struct {
		query string
		want  []string
	}{
		{"Can hay fever cause sneezing?", []string{"f1"}},
		{"Does allergic rhinitis include a runny nose?", []string{"f2"}},
		{"Does allergic rhinitis include nasal congestion?", []string{"f3"}},
		{"Can the common cold cause sneezing?", []string{"f1"}},
		{"sneezing", []string{"f1"}},
		{"symptoms of hay fever", []string{"f1", "f2", "f3"}},
	} {
		facts := map[string]string{"f1": "Sneezing", "f2": "Runny nose", "f3": "Nasal congestion"}
		got := c.ForHistory(tc.query, 38, facts)
		var ids []string
		for _, link := range got.ClaimLinks {
			ids = append(ids, link.FactIDs...)
		}
		if !reflect.DeepEqual(ids, tc.want) || !c.ValidateLinks(got, 38, facts) {
			t.Errorf("%q got finding links %v, want %v", tc.query, ids, tc.want)
		}
	}
	got := c.ForHistory("Can hay fever cause sneezing?", 38, map[string]string{"f1": "Runny nose"})
	if got.Relation != "related_reading" || len(got.ClaimLinks) != 0 || len(got.Passages) != 1 {
		t.Errorf("unrelated chart feature presented as support: %s, %d links", got.Relation, len(got.ClaimLinks))
	}
	if !strings.Contains(strings.ToLower(c.Search("Can hay fever cause sneezing?").Reason), "cause") {
		t.Error("feature passage did not explain limits on causation")
	}
}

func TestComparisonDoesNotTurnOtherStatementsIntoSupport(t *testing.T) {
	c := Build([]ActivePack{{Starter(), "first"}})
	query := "Can hay fever cause sneezing?"
	symptom := func(id string) map[string]string { return map[string]string{id: "Sneezing"} }
	for _, tc := range []struct {
		name  string
		input ChartInputs
		want  FeatureComparison
	}{
		{"denial", ChartInputs{Denied: symptom("d")}, FeatureComparison{Denied: []string{"d"}}},
		{"uncertain", ChartInputs{Uncertain: symptom("u")}, FeatureComparison{Uncertain: []string{"u"}}},
		{"mixed", ChartInputs{Reported: symptom("p"), Denied: symptom("d"), Uncertain: symptom("u")}, FeatureComparison{Reported: []string{"p"}, Denied: []string{"d"}, Uncertain: []string{"u"}}},
		{"dispute on one side", ChartInputs{Reported: symptom("p"), Disputed: map[string]bool{"p": true}}, FeatureComparison{Reported: []string{"p"}, Disputed: true}},
		{"other feature", ChartInputs{Denied: map[string]string{"d": "Runny nose"}}, FeatureComparison{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := c.CompareHistory(query, 32, tc.input)
			tc.want.PassageID = "nih-adult-reference/" + Starter().Version + "/hay-fever-symptoms"
			tc.want.Quote = "Sneezing"
			if got.Relation != "related_reading" || len(got.ClaimLinks) != 0 || !reflect.DeepEqual(got.Comparison, []FeatureComparison{tc.want}) {
				t.Errorf("unexpected support or comparison: %v %v", got.ClaimLinks, got.Comparison)
			}
		})
	}
	facts := ChartInputs{Reported: symptom("p"), Denied: map[string]string{"d": "Runny nose"}}
	pub, other := disagreement()
	for _, r := range []HistoryResult{
		c.CompareHistory(query, 0, facts),
		c.CompareHistory(query, 12, facts),
		c.CompareHistory("Can sneezing cause runny nose?", 32, facts),
		Build([]ActivePack{{pub, "one"}, {other, "two"}}).CompareHistory(query, 32, facts),
	} {
		if len(r.ClaimLinks) != 0 || len(r.Comparison) != 0 {
			t.Error("unavailable or disputed source supplied a finding")
		}
	}
	broad := c.CompareHistory("hay fever", 32, facts)
	if len(broad.Comparison) != 2 || len(broad.ClaimLinks) != 1 || broad.ClaimLinks[0].Quote != "Sneezing" || broad.Comparison[1].Denied[0] != "d" {
		t.Errorf("distinct findings collapsed: %v", broad.Comparison)
	}
	broad.Comparison[0].Reported[0] = "changed"
	if broad.ClaimLinks[0].FactIDs[0] != "p" {
		t.Error("interactive comparison mutated the support link")
	}
}
