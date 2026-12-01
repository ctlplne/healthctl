package clinical

import (
	"slices"
	"strings"
)

// Related-symptom questions are the yes/no questions a clinician asks to rule
// things in or out for one kind of concern ("pertinent negatives"). Each
// checklist lists its own in its content file. The app asks them itself after
// the safety questions and required details, and records the answer as the
// user's own: a yes as a reported finding, a no as an explicit denial, and a
// "not sure" as nothing. They are development content.
//
// Unlike a safety question, a yes here raises no warning by itself.

type relatedQuestion struct{ key, question, finding string }

const negativePrefix = "related:"

// RelatedQuestion is one of the app's related-symptom questions that is due.
type RelatedQuestion struct {
	Key      string `json:"key"`
	Pathway  string `json:"pathway"`
	Question string `json:"question"`
	finding  string
}

func relatedSource(s *QuestionSource) bool {
	return s != nil && strings.HasPrefix(s.Key, negativePrefix)
}

func dueRelated(pathways []Pathway, answers []Answer) []RelatedQuestion {
	var out []RelatedQuestion
	for _, p := range pathways {
		for _, q := range related[p.ID] {
			key := negativePrefix + p.ID + ":" + q.key
			if !askedIntent(answers, key, "") {
				out = append(out, RelatedQuestion{Key: key, Pathway: p.ID, Question: q.question, finding: q.finding})
			}
		}
	}
	return out
}

func relatedReason(pathway string) string {
	return "The app asks this for every " + pathwayLabel(pathway) + " concern. A yes or a no both help your clinician."
}

func (e *Encounter) askNextRelated() bool {
	if !e.appInterview() || len(e.Answers) >= answerLimit {
		return false
	}
	due := dueRelated(e.Pathways, e.Answers)
	if len(due) == 0 {
		return false
	}
	e.State, e.Pending = "interviewing", ""
	e.Question = due[0].Question
	e.Choices = append([]string{}, yesNoUnsure...)
	e.QuestionSource = &QuestionSource{Key: due[0].Key, Pathway: due[0].Pathway, Reason: relatedReason(due[0].Pathway), Section: "Related symptoms"}
	e.QuestionReviewIDs = nil
	return true
}

// relatedAnswer reports how a related-symptom answer reads: "yes", "no" or "".
func relatedAnswer(a Answer) string {
	if !relatedSource(a.QuestionSource) || a.Kind != "reply" {
		return ""
	}
	switch strings.ToLower(strings.TrimRight(strings.TrimSpace(a.Text), ".!")) {
	case "yes":
		return "yes"
	case "no":
		return "no"
	}
	return ""
}

// appRecorded reports whether the app itself records this answer's findings,
// so the model may not add its own.
func appRecorded(a Answer) bool {
	return tickedSystems(a) || relatedAnswer(a) != "" || len(a.Entries) > 0
}

// recordRelated turns a plain yes or no into the finding the question names.
func (e *Encounter) recordRelated(a Answer) bool {
	answer := relatedAnswer(a)
	if answer == "" {
		return false
	}
	parts := strings.SplitN(strings.TrimPrefix(a.QuestionSource.Key, negativePrefix), ":", 2)
	if len(parts) != 2 {
		return false
	}
	i := slices.IndexFunc(related[parts[0]], func(q relatedQuestion) bool { return q.key == parts[1] })
	if i < 0 {
		return false
	}
	status := "reported_present"
	if answer == "no" {
		status = "explicitly_denied"
	}
	e.recordFinding(FindingProposal{Evidence: Evidence{a.ID, a.Text}, Concept: related[parts[0]][i].finding, Status: status, Subject: "self"}, "patient_answer", "", false)
	return true
}
