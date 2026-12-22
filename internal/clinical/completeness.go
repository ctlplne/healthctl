package clinical

import (
	"fmt"
	"strings"
)

// Completeness counts how much of what the app expects for a history has been
// covered. It is a count against the app's own checklists, not a judgment of
// clinical quality: the checklists are development content, and a concern
// with no checklist has nothing to count for its own details.
//
// Each expected item is in one of three states. Answered: the user gave an
// answer, including "none" or "does not apply". Declined: the app asked and
// the user was not sure or skipped it. Not asked: the question never came up.
type Completeness struct {
	Version  string                `json:"version"`
	Expected int                   `json:"expected"`
	Answered int                   `json:"answered"`
	Declined int                   `json:"declined"`
	NotAsked int                   `json:"notAsked"`
	Sections []CompletenessSection `json:"sections"`
	// NoChecklist is true when none of the app's checklists matched the
	// concern, so its own details and safety questions are not counted.
	NoChecklist bool `json:"noChecklist"`
	// Full is false for a short, return, report-first or demonstration visit,
	// which leaves out the wider background and the review of systems.
	Full    bool   `json:"full"`
	Summary string `json:"summary"`
}

type CompletenessSection struct {
	Name     string   `json:"name"`
	Expected int      `json:"expected"`
	Answered int      `json:"answered"`
	Declined int      `json:"declined"`
	NotAsked int      `json:"notAsked"`
	Open     []string `json:"open"`
}

// CompletenessVersion changes when the way items are counted changes.
const CompletenessVersion = "completeness-1"

const (
	itemAnswered = "answered"
	itemDeclined = "declined"
	itemNotAsked = ""
)

func (s *CompletenessSection) add(state, label string) {
	s.Expected++
	switch state {
	case itemAnswered:
		s.Answered++
	case itemDeclined:
		s.Declined++
		s.Open = append(s.Open, "Asked, not answered: "+label)
	default:
		s.NotAsked++
		s.Open = append(s.Open, "Not asked: "+label)
	}
}

// answerState reads one reply: a "not sure" or a skip is a declined item.
func answerState(a Answer) string {
	switch evidenceDisposition(a) {
	case "unknown", "skipped":
		return itemDeclined
	}
	return itemAnswered
}

// state reports whether a required detail is answered, declined or not asked
// for one concern, by the same rules as has.
func (c coverage) state(pathway, element string) string {
	perConcern := c.several && element != "medicines"
	re := coveredByWords[element]
	declined := false
	for _, a := range c.answers {
		if perConcern && !sliceHas(a.owners, pathway) {
			continue
		}
		if sliceHas(a.elements, element) {
			if !a.declined {
				return itemAnswered
			}
			declined = true
		}
		if re != nil && a.words != "" && re.MatchString(a.words) {
			return itemAnswered
		}
	}
	if declined {
		return itemDeclined
	}
	return itemNotAsked
}

func sliceHas(values []string, v string) bool {
	for _, x := range values {
		if x == v {
			return true
		}
	}
	return false
}

func (e *Encounter) completeness() *Completeness {
	c, _ := e.measureCompleteness()
	return c
}

// Compute the gap list from the same answer states as the counters. No
// derived state survives a correction or travels to another encounter.
func (e *Encounter) measureCompleteness() (*Completeness, []Gap) {
	var gaps []Gap
	if e.ScopeReason != "" {
		return nil, nil
	}
	c := &Completeness{Version: CompletenessVersion, Full: e.appInterview(), NoChecklist: len(e.Pathways) == 0}
	latest := func(match func(Answer) bool) (Answer, bool) {
		for i := len(e.Answers) - 1; i >= 0; i-- {
			if a := e.Answers[i]; a.Active && !a.SourceOutdated && match(a) {
				return a, true
			}
		}
		return Answer{}, false
	}

	details := CompletenessSection{Name: "Details of the concern", Open: []string{}}
	safety := CompletenessSection{Name: "Safety questions", Open: []string{}}
	relatedSection := CompletenessSection{Name: "Related symptoms", Open: []string{}}
	cov := e.coverage()
	medicines := false
	for _, p := range e.Pathways {
		for _, el := range completeness[p.ID] {
			if el == "medicines" {
				if medicines {
					continue
				}
				medicines = true
			}
			label := elementLabel[el]
			if cov.several && el != "medicines" {
				label += " (" + concernName(p.ID) + ")"
			}
			state := cov.state(p.ID, el)
			details.add(state, label)
			if state == itemNotAsked {
				gaps = append(gaps, cov.gap(p.ID, el))
			}
		}
		for _, rf := range redFlags[p.ID] {
			key := "red_flag:" + p.ID + ":" + rf.key
			state := itemNotAsked
			if a, ok := latest(func(a Answer) bool { return a.QuestionSource != nil && a.QuestionSource.Key == key }); ok {
				state = answerState(a)
			}
			safety.add(state, rf.question)
		}
		for _, q := range related[p.ID] {
			key := negativePrefix + p.ID + ":" + q.key
			state := itemNotAsked
			if a, ok := latest(func(a Answer) bool { return a.QuestionSource != nil && a.QuestionSource.Key == key }); ok {
				state = answerState(a)
			}
			relatedSection.add(state, q.question)
		}
	}

	background := CompletenessSection{Name: "Background", Open: []string{}}
	for _, t := range backgroundTopics {
		if !e.applies(t, c.Full) {
			continue
		}
		state := itemNotAsked
		if a, ok := latest(t.addressedBy); ok {
			state = itemAnswered
			if a.Kind == "reply" {
				state = answerState(a)
			}
		}
		background.add(state, t.question)
	}

	c.Sections = []CompletenessSection{details, safety, relatedSection, background}
	if c.Full {
		systems := CompletenessSection{Name: "Other symptoms", Open: []string{}}
		for _, sys := range bodySystems {
			state := itemNotAsked
			if a, ok := latest(func(a Answer) bool { return systemSource(a.QuestionSource) == sys.id }); ok {
				state = answerState(a)
			}
			systems.add(state, sys.label)
		}
		c.Sections = append(c.Sections, systems)
	}
	for _, s := range c.Sections {
		c.Expected += s.Expected
		c.Answered += s.Answered
		c.Declined += s.Declined
		c.NotAsked += s.NotAsked
	}

	var b strings.Builder
	fmt.Fprintf(&b, "The app covered %d of the %d items it expects for this history.", c.Answered, c.Expected)
	if c.Declined > 0 {
		fmt.Fprintf(&b, " %s asked and not answered.", countWere(c.Declined))
	}
	if c.NotAsked > 0 {
		fmt.Fprintf(&b, " %s not asked.", countWere(c.NotAsked))
	}
	if c.NoChecklist {
		b.WriteString(" The app has no checklist for this kind of concern, so the details of the concern itself are not counted.")
	}
	if !c.Full {
		b.WriteString(" This was not a full interview, so the wider background and the check of other symptoms were left out.")
	}
	b.WriteString(" This counts questions against the app's own lists, which have not been clinically reviewed. It does not measure how good the history is.")
	c.Summary = b.String()
	return c, gaps
}

func countWere(n int) string {
	if n == 1 {
		return "1 was"
	}
	return fmt.Sprintf("%d were", n)
}
