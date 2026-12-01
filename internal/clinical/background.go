package clinical

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// A background topic is one routine question the app asks in every guided
// history. The topics live in content/background.json; see content.go.
type backgroundTopic struct {
	id, section                                       string
	question, reason, entryLabel, hint, none, concept string
	aliases, denials                                  []string
	// extended topics are asked only in a full interview, not in a short,
	// return, report-first or demonstration visit.
	extended bool
	// family topics are about relatives: answers are read as someone else's.
	family bool
}

// subject is whose history an answer to this topic describes.
func (t backgroundTopic) subject() string {
	if t.family {
		return "family"
	}
	return "self"
}

func sameQuestion(a, b string) bool {
	clean := func(s string) string { return strings.TrimRight(strings.Join(strings.Fields(s), " "), "?.!") }
	return strings.EqualFold(clean(a), clean(b))
}

func backgroundFor(question string) *backgroundTopic {
	for i := range backgroundTopics {
		if backgroundTopics[i].matches(question) {
			return &backgroundTopics[i]
		}
	}
	return nil
}

func (t backgroundTopic) matches(question string) bool {
	return sameQuestion(t.question, question) || slices.ContainsFunc(t.aliases, func(s string) bool { return sameQuestion(s, question) })
}

func (t backgroundTopic) addressedBy(a Answer) bool {
	if a.Kind == "reply" && t.matches(a.Question) {
		return true
	}
	// Recognize a complete statement volunteered in the user's opening.
	// A partial medication list or a family member's history still needs clarification.
	if a.Kind != "concern" && a.Kind != "background" || thirdParty.MatchString(a.Text) {
		return false
	}
	for _, sentence := range strings.FieldsFunc(a.Text, func(r rune) bool { return r == '.' || r == '\n' }) {
		if strings.EqualFold(strings.TrimSpace(sentence), strings.TrimSuffix(t.none, ".")) {
			return true
		}
	}
	return false
}

func (t backgroundTopic) acceptsDenial(concept string) bool {
	return strings.EqualFold(t.concept, strings.TrimSpace(concept)) || slices.Contains(t.denials, strings.ToLower(strings.TrimSpace(concept)))
}

func (e *Encounter) remainingBackground() []backgroundTopic {
	if !e.GuidedHistory {
		return nil
	}
	var remaining []backgroundTopic
	allowed := e.disclosed()
	full := e.appInterview()
	for _, topic := range backgroundTopics {
		if topic.extended && !full {
			continue
		}
		addressed := slices.ContainsFunc(e.Answers, func(a Answer) bool {
			return a.Active && !a.SourceOutdated && allApproved(a.ReviewIDs, allowed) &&
				topic.addressedBy(a)
		})
		if !addressed && e.ReturnSource != "" {
			addressed = slices.ContainsFunc(e.Facts, func(f Fact) bool {
				return f.Active && !f.SourceOutdated && f.Status == "explicitly_denied" && f.Origin != nil && f.Origin.ReconciliationStatus == "still_applies" && topic.acceptsDenial(f.Concept)
			})
		}
		if !addressed {
			remaining = append(remaining, topic)
		}
	}
	return remaining
}

// backgroundSection says where a topic sits among the ones this visit asks.
func (e *Encounter) backgroundSection(t backgroundTopic) string {
	full := e.appInterview()
	at, total := 0, 0
	for _, topic := range backgroundTopics {
		if topic.extended && !full {
			continue
		}
		total++
		if topic.id == t.id {
			at = total
		}
	}
	if at == 0 {
		return "Background · " + t.section
	}
	return fmt.Sprintf("Background · %s (%d of %d)", t.section, at, total)
}

func (e *Encounter) askBackground(t backgroundTopic) {
	e.State, e.Pending = "interviewing", ""
	e.Question = t.question
	e.Choices = []string{t.none}
	e.QuestionSource = &QuestionSource{Key: "background", Reason: t.reason, EntryLabel: t.entryLabel, AnswerHint: t.hint, Section: e.backgroundSection(t)}
}

// If the provider offers routine review on a terse symptom alone, elicit one
// concrete detail first. Report-first visits and user-requested review have
// their own flows. Any prior symptom question, including a skip, counts.
var openingTiming = regexp.MustCompile(`(?i)\b(today|yesterday|tonight|since|ago|morning|afternoon|evening|last|minutes?|hours?|days?|weeks?|months?|years?|monday|tuesday|wednesday|thursday|friday|saturday|sunday)\b`)

var openingCourse = regexp.MustCompile(`(?i)\b(better|worse|worsen(?:ed|ing)?|improv(?:ed|ing)|unchanged|same|comes and goes)\b`)
var openingImpact = regexp.MustCompile(`(?i)\b(can't|cannot|can't do|hard to|harder to|unable to|stopped|usual activities|limits my|affects my)\b`)

// The local scope and urgency checks have already run. The first answer and
// opening reach the plan together, or review requests extraction immediately.
func (e *Encounter) askPlanOpening() {
	e.setStoryQuestion()
	if !openingTiming.MatchString(e.Concern) {
		return
	}
	if !openingCourse.MatchString(e.Concern) {
		e.Question = "How has this changed since you first noticed it?"
		e.Choices = []string{"Getting better", "About the same", "Getting worse", "It comes and goes"}
		e.QuestionSource.Reason = "The way this is changing helps guide the next question."
	} else if openingImpact.MatchString(e.Concern) {
		e.Question = "What concerns you most about this change?"
		e.Choices = []string{"How it feels", "How long it has lasted", "How it affects my day"}
		e.QuestionSource.Reason = "Your main concern helps focus the interview."
	}
}

func (e *Encounter) askOpeningDetail(in Input) bool {
	if !e.GuidedHistory || e.ReportFirst || e.DemoPractice || (e.Demo && len(in.Pathways) == 0) || len(in.ReportEntries) > 0 || len(strings.Fields(in.Concern)) > 12 {
		return false
	}
	for _, a := range in.Answers {
		if a.Kind != "screen" && a.Kind != "concern" && !(a.Kind == "reply" && backgroundFor(a.Question) != nil) {
			return false
		}
	}
	e.setStoryQuestion()
	return true
}

func (e *Encounter) setStoryQuestion() {
	q := QuestionSource{Key: "symptom_story", Reason: "When this first changed helps establish the course of your symptoms."}
	e.Question = "When did you first notice this change?"
	e.Choices = []string{"Today", "Yesterday", "2 to 7 days ago", "More than a week ago"}
	if openingTiming.MatchString(e.Concern) {
		q.Reason = "How this affects your usual activities helps describe its impact."
		e.Question = "How is this affecting what you can usually do?"
		e.Choices = []string{"I can do my usual activities", "Some activities are harder", "I have stopped my usual activities"}
	}
	e.QuestionSource = &q
	e.QuestionReviewIDs = nil
	e.State, e.Pending = "interviewing", ""
}

func (e *Encounter) askNextBackground() bool {
	topics := e.remainingBackground()
	if len(topics) == 0 {
		return false
	}
	e.QuestionReviewIDs = nil
	e.askBackground(topics[0])
	return true
}

// Classify only whole responses. An uncertain phrase alongside a symptom or
// medication name must keep its original detail and still go through screening.
func responseDisposition(text, question string) string {
	value := strings.ToLower(strings.TrimRight(strings.TrimSpace(text), ".!?"))
	switch value {
	case "skip", "skip this question", "skip for now", "prefer not to answer", "i prefer not to answer", "i'd rather not answer", "i’d rather not answer":
		return "skipped"
	case "not applicable", "not applicable to me", "not needed", "does not apply to me", "doesn't apply to me", "doesn’t apply to me", "doesn't apply", "doesn’t apply", "does not apply", "n/a", "na":
		return "not_applicable"
	case "unknown", "not sure", "i'm not sure", "i’m not sure", "i am not sure", "unsure", "i don't know", "i don’t know", "i do not know", "i can't remember", "i cannot remember":
		return "unknown"
	case "none", "no", "nope":
		return "none"
	}
	if strings.EqualFold(value, strings.TrimRight(systemsNone, ".")) {
		return "none"
	}
	if t := backgroundFor(question); t != nil && strings.EqualFold(value, strings.TrimSuffix(t.none, ".")) {
		return "none"
	}
	return "provided"
}

func evidenceDisposition(a Answer) string {
	if a.Disposition != "" {
		return a.Disposition
	}
	if a.Kind != "reply" {
		return "provided"
	}
	return responseDisposition(a.Text, a.Question)
}

// Only the fixed, non-substantive background choices fit the authored demo.
// Any new user detail needs a real provider to interpret it.
func fixtureBackground(a Answer) bool {
	t := backgroundFor(a.Question)
	if a.Kind != "reply" || t == nil {
		return false
	}
	switch evidenceDisposition(a) {
	case "unknown", "skipped", "not_applicable":
		return true
	case "none":
		return a.Text == t.none
	}
	return false
}
