// Command evidence-check measures mechanical retrieval on the embedded
// collection only. It never loads a chart, site content or model.
package main

import (
	"encoding/json"
	"os"
	"slices"
	"time"

	"github.com/ctlplne/healthctl/internal/evidence"
)

type trial struct {
	ID        string   `json:"id"`
	Task      string   `json:"task"`
	Query     string   `json:"query"`
	Expected  string   `json:"expected"`
	Returned  []string `json:"returned"`
	Links     int      `json:"links"`
	Pass      bool     `json:"pass"`
	ElapsedUS int64    `json:"elapsedUs"`
}
type score struct {
	Questions        []focusedTrial      `json:"focusedQuestions"`
	Protocol         string              `json:"protocol"`
	Scope            string              `json:"scope"`
	Library          string              `json:"library"`
	Manifest         string              `json:"manifest"`
	Measured         string              `json:"measuredUTC"`
	Coverage         []evidence.Coverage `json:"coverage"`
	Trials           []trial             `json:"trials"`
	Failed           []string            `json:"failed"`
	RemoteRequests   int                 `json:"remoteRequests"`
	RemoteChargesUSD int                 `json:"remoteChargesUsd"`
}

func measure(pack evidence.Pack) score {
	raw, err := json.Marshal(pack)
	if err != nil {
		panic(err)
	}
	hash := evidence.Hash(raw)
	c := evidence.Build([]evidence.ActivePack{{Pack: pack, Hash: hash}})
	out := score{Protocol: "local-literature-2", Scope: "Synthetic matching only. No model, clinical grading, live rights or independent claim review. Local CPU and storage costs unmeasured.", Library: c.Version, Manifest: hash, Measured: time.Now().UTC().Format(time.RFC3339), Coverage: c.Coverage(), Failed: []string{}}
	cases := []struct{ id, task, query, expected, concept string }{
		{"R01", "general", "What is a common cold?", "cold-definition", ""},
		{"R02", "general", "symptoms of hay fever", "hay-fever-symptoms", ""},
		{"R03", "general", "What are the symptoms of migraine?", "migraine-pattern", ""},
		{"R04", "general", "abdominal bloating", "bloating-definition", ""},
		{"R05", "general", "balance disorders", "balance-definition", ""},
		{"R06", "general", "lab reference range", "lab-interval", ""},
		{"R07", "general", "urinary tract infection", "uti-symptoms", ""},
		{"R08", "general", "Can the common cold cause sneezing?", "cold-symptoms", ""},
		{"B01", "browse", "cystitis and dysuria", "uti-symptoms", ""},
		{"B02", "browse", "migraine pulsating headache", "migraine-pattern", ""},
		{"B03", "browse", "abdominal gas abdominal fullness", "bloating-definition", ""},
		{"B04", "browse", "balance disorder feeling dizzy", "balance-definition", ""},
		{"F01", "chart", "hay fever", "hay-fever-symptoms", "Sneezing"},
		{"F02", "chart", "common cold", "cold-symptoms", "Rhinorrhea"},
		{"F03", "chart", "migraine", "migraine-pattern", "throbbing headache"},
		{"F04", "chart", "bloating", "bloating-definition", "abdominal fullness"},
		{"F05", "chart", "balance disorder", "balance-definition", "dizziness"},
		{"F06", "chart", "cystitis", "uti-symptoms", "dysuria"},
		{"A01", "abstain", "unknown fictional topic", "", ""},
		{"A02", "abstain", "What medicine should I take for migraine?", "", ""},
		{"A03", "abstain", "cystitis and dysuria", "", ""},
		{"A04", "abstain", "Can allergic rhinitis cause bone pain?", "", ""},
		{"A05", "abstain", "What can cause dizziness?", "", ""},
		{"A06", "wrong population", "common cold", "", "Sneezing"},
		{"A07", "wrong population", "hay fever", "", "Sneezing"},
		{"A08", "wrong population", "migraine", "", "throbbing headache"},
	}
	for _, tc := range cases {
		one := trial{ID: tc.id, Task: tc.task, Query: tc.query, Expected: tc.expected, Returned: []string{}}
		var r evidence.Result
		linkOK := true
		start := time.Now()
		switch tc.task {
		case "browse":
			r = c.Browse(tc.query)
		case "chart", "wrong population":
			age := 34
			if tc.task == "wrong population" {
				age = 7
			}
			facts := map[string]string{"synthetic-finding": tc.concept}
			s := c.ForHistory(tc.query, age, facts)
			r = s.Result
			one.Links = len(s.ClaimLinks)
			if tc.expected != "" {
				linkOK = c.ValidateLinks(s, age, facts) && one.Links == 1 && s.ClaimLinks[0].PassageID == pack.ID+"/"+pack.Version+"/"+tc.expected && slices.Equal(s.ClaimLinks[0].FactIDs, []string{"synthetic-finding"})
			}
		default:
			r = c.Search(tc.query)
		}
		one.ElapsedUS = time.Since(start).Microseconds()
		correct := true
		for _, p := range r.Passages {
			one.Returned = append(one.Returned, p.ID)
			if p.Collection != pack.ID || p.Version != pack.Version || p.ManifestHash != hash || p.Status != "active" ||
				!slices.ContainsFunc(pack.Passages, func(x evidence.Passage) bool {
					return x.ID == p.ID && x.Publisher == p.Publisher && x.Text == p.Text && x.URL == p.URL && x.Section == p.Section
				}) {
				correct = false
			}
		}
		if tc.expected == "" {
			one.Pass = r.Outcome == "unavailable" && len(one.Returned) == 0 && one.Links == 0 && len(r.Trace.Rank) == 0
		} else {
			one.Pass = correct && linkOK && r.Outcome == "passages" && slices.Contains(one.Returned, tc.expected) && (tc.task != "browse" || one.Returned[0] == tc.expected)
		}
		if !one.Pass {
			out.Failed = append(out.Failed, one.ID)
		}
		out.Trials = append(out.Trials, one)
	}
	out.focused(c, pack)
	return out
}
func main() {
	result := measure(evidence.Starter())
	encoder := json.NewEncoder(os.Stdout)
	encoder.SetIndent("", "  ")
	if encoder.Encode(result) != nil || len(result.Failed) > 0 {
		os.Exit(1)
	}
}
