package clinical

import (
	"fmt"
	"slices"
	"strings"
)

// The review of systems is a short tick-box check of other parts of the body,
// asked by the app at the end of a full interview. The lists live in
// content/background.json. They are development content that has not been
// clinically reviewed.
//
// A ticked answer is the user's own report: it goes through the same urgent
// screen as typed words, and the app records each ticked symptom as a
// finding itself. A ticked symptom does not open that symptom's checklist.

type bodySystem struct {
	id, label string
	items     []string
}

const systemsPrefix = "systems:"

// systemSource returns the body system an app question is about, or "".
func systemSource(s *QuestionSource) string {
	if s == nil || !strings.HasPrefix(s.Key, systemsPrefix) {
		return ""
	}
	return strings.TrimPrefix(s.Key, systemsPrefix)
}

func systemByID(id string) *bodySystem {
	for i := range bodySystems {
		if bodySystems[i].id == id {
			return &bodySystems[i]
		}
	}
	return nil
}

// tickedItems returns the listed symptoms an answer ticked. An answer in the
// user's own words returns nil and is read like any other reply.
func tickedItems(a Answer) []string {
	sys := systemByID(systemSource(a.QuestionSource))
	if sys == nil || a.Kind != "reply" {
		return nil
	}
	parts := strings.Split(a.Text, ", ")
	for _, p := range parts {
		if !slices.Contains(sys.items, p) {
			return nil
		}
	}
	return parts
}

// tickedSystems reports whether the app itself records this answer's findings.
func tickedSystems(a Answer) bool {
	if systemSource(a.QuestionSource) == "" || a.Kind != "reply" {
		return false
	}
	return len(tickedItems(a)) > 0 || a.Text == systemsNone
}

// recordSystems turns a ticked review-of-systems answer into findings: one
// for each ticked symptom, or one "none of these" for the whole list.
func (e *Encounter) recordSystems(a Answer) bool {
	sys := systemByID(systemSource(a.QuestionSource))
	if sys == nil {
		return false
	}
	if a.Text == systemsNone {
		concept := sys.label + ": none of " + strings.ToLower(strings.Join(sys.items, ", "))
		e.recordFinding(FindingProposal{Evidence: Evidence{a.ID, a.Text}, Concept: concept, Status: "explicitly_denied", Subject: "self"}, "patient_answer", "", false)
		return true
	}
	items := tickedItems(a)
	for _, item := range items {
		e.recordFinding(FindingProposal{Evidence: Evidence{a.ID, item}, Concept: item, Status: "reported_present", Subject: "self", TimeContext: "in the past month"}, "patient_answer", "", false)
	}
	return len(items) > 0
}

func (e *Encounter) systemAsked(id string) bool {
	return slices.ContainsFunc(e.Answers, func(a Answer) bool {
		return a.Active && systemSource(a.QuestionSource) == id
	})
}

// askNextSystem asks the next body system that has no answer yet.
func (e *Encounter) askNextSystem() bool {
	if !e.appInterview() || len(e.Answers) >= answerLimit {
		return false
	}
	for i, sys := range bodySystems {
		if e.systemAsked(sys.id) {
			continue
		}
		e.State, e.Pending = "interviewing", ""
		e.Question = systemsQuestion
		e.Choices = append(append([]string{}, sys.items...), systemsNone)
		e.QuestionSource = &QuestionSource{
			Key: systemsPrefix + sys.id, Reason: systemsReason, Multiple: true,
			Section: fmt.Sprintf("Other symptoms · %s (%d of %d)", sys.label, i+1, len(bodySystems)),
		}
		e.QuestionReviewIDs = nil
		return true
	}
	return false
}
