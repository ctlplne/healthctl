package evidence

import (
	"slices"
	"sort"
	"strings"
)

type indexedPassage struct {
	passage Passage
	body    string
}

var stopWords = map[string]bool{"a": true, "an": true, "the": true, "what": true, "is": true, "are": true, "of": true, "in": true, "for": true, "and": true, "or": true, "can": true, "to": true, "does": true, "how": true}

func (c *Catalog) index(p Passage) {
	idx := len(c.documents)
	for _, term := range p.Topics {
		c.addConcept(term, topicAlias, idx)
	}
	for _, f := range p.Features {
		for _, term := range f.Concepts {
			c.addConcept(term, featureAlias, idx)
		}
	}
	c.documents = append(c.documents, indexedPassage{p, normalize(p.Text)})
	parts := []struct {
		text   string
		weight int
	}{{p.Title, 5}, {p.Section, 3}, {p.Text, 2}, {p.Publisher, 1}}
	for _, part := range parts {
		for _, word := range strings.Fields(normalize(part.text)) {
			if stopWords[word] {
				continue
			}
			if c.postings[word] == nil {
				c.postings[word] = map[int]int{}
			}
			c.postings[word][idx] += part.weight
		}
	}
}

func (c Catalog) Browse(query string) Result {
	result := Result{Trace: c.trace("Local lexical fallback · no embedding model"), CorpusVersion: c.Version, Outcome: "unavailable", Reason: "No active passage matches the search terms.", Passages: []Passage{}, Conflicts: []string{}}
	q := normalize(query)
	words := map[string]bool{}
	for _, w := range strings.Fields(q) {
		if !stopWords[w] {
			words[w] = true
		}
	}
	if len(query) > 512 || len(words) == 0 {
		return result
	}
	type score struct {
		id         int
		sum, terms int
		concept    conceptKind
	}
	scores := map[int]score{}
	for w := range words {
		for id, weight := range c.postings[w] {
			s := scores[id]
			s.id = id
			s.sum += weight
			s.terms++
			scores[id] = s
		}
	}
	for id, hit := range c.conceptMatches(q) {
		if len(hit.covered)*2 < len(words) {
			continue
		}
		result.Trace.Method = "Local lexical and curated concept indexes · no embedding model"
		s := scores[id]
		s.id = id
		s.concept = hit.kinds
		s.sum += 30
		if hit.kinds == topicAlias|featureAlias {
			s.sum += 30
		}
		for word := range hit.covered {
			if c.postings[word][id] == 0 {
				s.terms++
			}
		}
		scores[id] = s
	}
	hits := []score{}
	for id, s := range scores {
		if s.terms*2 < len(words) {
			continue
		}
		if strings.Contains(c.documents[id].body, q) {
			s.sum += 50
		}
		s.sum += 10 * s.terms
		hits = append(hits, s)
	}
	sort.Slice(hits, func(i, j int) bool {
		if hits[i].sum != hits[j].sum {
			return hits[i].sum > hits[j].sum
		}
		a, b := c.documents[hits[i].id].passage, c.documents[hits[j].id].passage
		return a.Collection+"/"+a.ID < b.Collection+"/"+b.ID
	})
	for _, h := range hits[:min(15, len(hits))] {
		p := c.documents[h.id].passage
		result.Passages = append(result.Passages, c.visible(p))
		method := "terms"
		switch h.concept {
		case topicAlias:
			method = "curated topic"
		case featureAlias:
			method = "curated feature"
		case topicAlias | featureAlias:
			method = "curated topic and feature"
		}
		if c.disputed(p) {
			method += " with declared disagreement"
			result.Conflicts = append(result.Conflicts, "A matching passage declares a disagreement or is disputed. Use a specific topic question to compare available sources.")
		}
		result.Trace.Rank = append(result.Trace.Rank, Rank{reference(p), h.terms, h.sum, method})
	}
	result.Conflicts = slices.Compact(result.Conflicts)
	if len(result.Passages) > 0 {
		result.Outcome = "passages"
		result.Reason = "Search matches in active sources and curated aliases. These are search results. No claim about a person was evaluated."
	}
	return result
}

func (c Catalog) Explain(index int, name, term string, age int, facts map[string]string) Support {
	r := c.Search(term)
	if r.Outcome != "passages" {
		r = c.Search(name)
	}
	s := Support{ItemIndex: index, Result: r, Relation: "unavailable", ClaimLinks: []ClaimLink{}}
	if r.Outcome != "passages" || s.compareOnly() {
		return s
	}
	s.Relation = "related_reading"
	s.Reason = "Related background on this topic. No passage-to-finding link has been established for the reported evidence."
	for _, p := range r.Passages {
		if !p.EligibleForHistory(age) {
			continue
		}
		matches := slices.ContainsFunc(p.Conditions, func(condition string) bool {
			return normalize(condition) == normalize(name) || normalize(condition) == normalize(term)
		})
		if !matches {
			continue
		}
		for _, feature := range p.Features {
			var ids []string
			for id, concept := range facts {
				if slices.ContainsFunc(feature.Concepts, func(allowed string) bool { return normalize(allowed) == normalize(concept) }) {
					ids = append(ids, id)
				}
			}
			if len(ids) > 0 {
				sort.Strings(ids)
				s.ClaimLinks = append(s.ClaimLinks, ClaimLink{p.Collection + "/" + p.Version + "/" + p.ID, feature.Quote, ids})
			}
		}
	}
	if len(s.ClaimLinks) > 0 && !c.ValidateLinks(s, age, facts) {
		s.ClaimLinks = []ClaimLink{}
	}
	if len(s.ClaimLinks) > 0 {
		s.Relation = "supported_context"
		s.Reason = "These exact source words describe a feature of this condition that also appears in the reviewed history. The source does not determine the diagnosis or its rank."
	}
	return s
}

// ExplainForHistory applies the same eligibility rules as an explicit chart
// search before either term is ranked. General catalog browsing stays separate.
func (c Catalog) ExplainForHistory(index int, name, term string, age int, facts map[string]string) Support {
	s := c.forAge(age).Explain(index, name, term, age, facts)
	s.Trace.PopulationFilter = true
	if s.Outcome == "unavailable" {
		s.Reason = "No applicable passage was found for this history and topic."
	}
	return s
}
