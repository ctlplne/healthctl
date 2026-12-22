package evidence

import "strings"

// Only aliases actually present in a passage's curated manifest give it a
// concept hit. Even when two publishers use one shared word their other
// terms aren't interchangeable. This is a sparse, local, non-neural index.
type conceptKind uint8

const (
	topicAlias conceptKind = 1 << iota
	featureAlias
)

func (c *Catalog) addConcept(term string, kind conceptKind, doc int) {
	key := normalize(term)
	if key == "" || stopWords[key] {
		return
	}
	if c.concepts[key] == nil {
		c.concepts[key] = map[int]conceptKind{}
	}
	c.concepts[key][doc] |= kind
	c.maxPhrase = max(c.maxPhrase, len(key))
}

type match struct {
	kinds   conceptKind
	covered map[string]bool
}

// Match entire phrases at token boundaries. Repeated or overlapping aliases
// count at most once per term. Query text never enters a cache or trace.
func (c Catalog) conceptMatches(q string) map[int]match {
	hits := map[int]match{}
	words := strings.Fields(q)
	for start := range words {
		var phrase string
		for i := start; i < len(words); i++ {
			if i > start {
				phrase += " "
			}
			phrase += words[i]
			if len(phrase) > c.maxPhrase {
				break
			}
			for doc, kind := range c.concepts[phrase] {
				m := hits[doc]
				if m.covered == nil {
					m.covered = map[string]bool{}
				}
				for _, word := range words[start : i+1] {
					if !stopWords[word] {
						m.covered[word] = true
					}
				}
				m.kinds |= kind
				hits[doc] = m
			}
		}
	}
	return hits
}
