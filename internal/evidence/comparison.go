package evidence

import "slices"

// Keep returned observations independent of the cached index. A conflict
// with an out-of-scope document may be indicated but must not identify it.
func (c Catalog) visible(p Passage) Passage {
	p.Conditions = slices.Clone(p.Conditions)
	p.Topics = slices.Clone(p.Topics)
	p.Features = slices.Clone(p.Features)
	for i, feature := range p.Features {
		p.Features[i].Concepts = slices.Clone(feature.Concepts)
	}
	if p.License != nil {
		a := *p.License
		p.License = &a
	}
	if p.Applicability != nil {
		a := *p.Applicability
		p.Applicability = &a
	}
	p.ConflictsWith = slices.DeleteFunc(slices.Clone(p.ConflictsWith), func(ref string) bool {
		_, ok := c.byRef[ref]
		return !ok
	})
	return p
}

func (c *Catalog) indexDisagreements() {
	c.opposing = map[string][]string{}
	for ref, p := range c.byRef {
		for _, other := range p.ConflictsWith {
			if _, ok := c.byRef[other]; ok {
				c.opposing[other] = append(c.opposing[other], ref)
			}
		}
	}
	for _, list := range c.opposing {
		slices.Sort(list)
	}
}
func (c Catalog) disputed(p Passage) bool {
	return len(p.ConflictsWith) > 0 || len(c.opposing[reference(p)]) > 0
}

// A second passage may have been included solely to surface a disagreement.
// Show both records for inspection without presenting either as support.
func (s *Support) compareOnly() bool {
	if len(s.Conflicts) == 0 {
		return false
	}
	s.Relation = "related_reading"
	s.Reason = "A source declares a disagreement. Compare the passages and their limits. No link to a reported finding was accepted."
	s.ClaimLinks = []ClaimLink{}
	return true
}
