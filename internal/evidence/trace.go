package evidence

import (
	"reflect"
	"slices"
	"sort"
	"strings"
)

type Rank struct {
	Reference string `json:"reference"`
	Matched   int    `json:"matched"`
	Score     int    `json:"score"`
	Mode      string `json:"mode"`
}
type Trace struct {
	Method           string `json:"method"`
	PopulationFilter bool   `json:"populationFilter"`
	Included         int    `json:"included"`
	Rank             []Rank `json:"rank"`
}

func reference(p Passage) string { return p.Collection + "/" + p.Version + "/" + p.ID }
func (c Catalog) trace(method string) *Trace {
	return &Trace{Method: method, Included: len(c.documents), Rank: []Rank{}}
}

// LegacyManifest verifies a snapshot written before passages carried hashes.
// Only an exact copy of an active, unmanaged source qualifies. Return a
// transient check value so callers can preserve the original wire format.
func (c Catalog) LegacyManifest(saved Passage) string {
	if saved.ManifestHash != "" || saved.License != nil || saved.Status != "active" {
		return ""
	}
	current, ok := c.byRef[reference(saved)]
	if !ok || current.License != nil || current.Status != "active" || current.ManifestHash == "" {
		return ""
	}
	saved.ManifestHash = current.ManifestHash
	if !reflect.DeepEqual(saved, c.visible(current)) {
		return ""
	}
	return current.ManifestHash
}

// EligibleForHistory is shared by new chart searches, attached references
// and the review of earlier, saved passages. Zero means the age is missing.
func (p Passage) EligibleForHistory(age int) bool {
	a := p.Applicability
	return age > 0 && age <= 125 && a != nil && a.Scope == "general_education" && age >= a.MinAge && age <= a.MaxAge
}

// Apply chart limits before finding candidates or resolving a conflict.
// Excluded metadata must not become an explanation or a ranking signal.
func (c Catalog) forAge(age int) Catalog {
	out := Catalog{Version: c.Version, aliases: map[string][]Passage{}, byRef: map[string]Passage{}}
	for _, d := range c.documents {
		p := d.passage
		if !p.EligibleForHistory(age) {
			continue
		}
		out.byRef[reference(p)] = p
		out.documents = append(out.documents, d)
		for _, alias := range p.Topics {
			out.aliases[normalize(alias)] = append(out.aliases[normalize(alias)], p)
		}
	}
	out.indexDisagreements()
	return out
}

// ValidateLinks checks both the exact registered quotation and its approved
// mapping to every cited finding. No generative claim is accepted here.
func (c Catalog) ValidateLinks(s Support, age int, facts map[string]string) bool {
	if s.CorpusVersion != c.Version || len(s.ClaimLinks) == 0 || len(s.Conflicts) != 0 {
		return false
	}
	for _, l := range s.ClaimLinks {
		p, ok := c.byRef[l.PassageID]
		if !ok || c.disputed(p) || !slices.ContainsFunc(s.Passages, func(q Passage) bool {
			return p.Status == "active" && reflect.DeepEqual(q, p)
		}) || !p.EligibleForHistory(age) || !strings.Contains(p.Text, l.Quote) || len(l.FactIDs) == 0 {
			return false
		}
		for _, id := range l.FactIDs {
			concept, ok := facts[id]
			if !ok || normalize(concept) == "" || !slices.ContainsFunc(p.Features, func(f Feature) bool {
				return f.Quote == l.Quote && slices.ContainsFunc(f.Concepts, func(t string) bool { return normalize(t) == normalize(concept) })
			}) {
				return false
			}
		}
	}
	return true
}

type Coverage struct {
	Source      string   `json:"source"`
	Publisher   string   `json:"publisher"`
	Topics      []string `json:"topics"`
	Population  string   `json:"population"`
	Region      string   `json:"region"`
	Verified    string   `json:"verified"`
	Limitations string   `json:"limitations"`
}

func (c Catalog) Coverage() []Coverage {
	out := []Coverage{}
	for _, d := range c.documents {
		p := d.passage
		region := "Unspecified"
		if p.License != nil {
			region = p.License.Jurisdiction
		}
		out = append(out, Coverage{reference(p), p.Publisher, slices.Clone(p.Topics), p.Population, region, p.Verified, p.Limitations})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Source < out[j].Source })
	return out
}
