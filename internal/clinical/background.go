package clinical

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/ctlplne/healthctl/internal/medicines"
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
	// choices are one-tap answers besides "none"; the first one opens the
	// topics that require this one.
	choices []string
	// requires names the topic whose first choice opens this one.
	requires string
	// fields give each entry separate fields; findingPrefix starts its finding.
	fields        []EntryField
	findingPrefix string
	// minAge leaves the topic out for younger patients.
	minAge int
}

// EntryField is one field of a structured background entry.
type EntryField struct {
	ID       string `json:"id"`
	Label    string `json:"label"`
	Required bool   `json:"required"`
}

func backgroundByID(id string) *backgroundTopic {
	for i := range backgroundTopics {
		if backgroundTopics[i].id == id {
			return &backgroundTopics[i]
		}
	}
	return nil
}

// applies reports whether this visit asks a topic: an extended topic needs a
// full interview, and a topic that requires another needs that one's first
// choice ("Yes, they apply to me").
func (e *Encounter) applies(t backgroundTopic, full bool) bool {
	if t.extended && !full || e.Age < t.minAge {
		return false
	}
	if t.requires == "" {
		return true
	}
	gate := backgroundByID(t.requires)
	if gate == nil || len(gate.choices) == 0 {
		return false
	}
	for i := len(e.Answers) - 1; i >= 0; i-- {
		if a := e.Answers[i]; a.Active && !a.SourceOutdated && a.Kind == "reply" && gate.matches(a.Question) {
			return a.Text == gate.choices[0]
		}
	}
	return false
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
		if !e.applies(topic, full) {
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
		if !e.applies(topic, full) {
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
	e.Choices = append(append([]string{}, t.choices...), t.none)
	e.QuestionSource = &QuestionSource{Key: "background", Reason: t.reason, EntryLabel: t.entryLabel, AnswerHint: t.hint, Section: e.backgroundSection(t), Fields: t.fields}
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

// Structured entries: a topic with fields takes its answer as a list of
// entries, each with separate fields. The app writes the entries out as the
// answer's text, so they are screened like typed words, keeps the fields with
// the answer, and records one finding per entry itself.

const maxEntries, maxEntryValue = 20, 200

func entryLine(t backgroundTopic, entry map[string]string) string {
	var parts []string
	for _, f := range t.fields {
		if v := strings.TrimSpace(entry[f.ID]); v != "" {
			parts = append(parts, f.Label+": "+v)
		}
	}
	return strings.Join(parts, ". ") + "."
}

func entryConcept(t backgroundTopic, entry map[string]string) string {
	parts := []string{t.findingPrefix + strings.TrimSpace(entry[t.fields[0].ID])}
	for _, f := range t.fields[1:] {
		if v := strings.TrimSpace(entry[f.ID]); v != "" {
			parts = append(parts, strings.ToLower(f.Label)+": "+v)
		}
	}
	return strings.Join(parts, " · ")
}

// entriesText checks a list of entries against the topic being asked and
// returns the answer text.
func (e *Encounter) entriesText(entries []map[string]string) (backgroundTopic, string, error) {
	t := backgroundFor(e.Question)
	if e.QuestionSource == nil || e.QuestionSource.Key != "background" || t == nil || len(t.fields) == 0 {
		return backgroundTopic{}, "", errors.New("This question does not take separate fields")
	}
	if len(entries) > maxEntries {
		return *t, "", fmt.Errorf("Add up to %d entries", maxEntries)
	}
	var lines []string
	choices := map[string]string{}
	for _, entry := range entries {
		if t.id == "medicines" {
			name, selection := entry["name"], entry["selection"]
			if _, err := medicines.Fixture.Choose(name, selection, "user"); err != nil {
				return *t, "", err
			}
			// Repeated identical answers collapse into one finding. Refuse
			// incompatible links to its single source.
			line := entryLine(*t, entry)
			if earlier, ok := choices[line]; ok && earlier != selection {
				return *t, "", errors.New("Check the compositions on the repeated entry")
			}
			choices[line] = selection
		}
		for key, v := range entry {
			if t.id == "medicines" && key == "selection" {
				continue
			}
			if !slices.ContainsFunc(t.fields, func(f EntryField) bool { return f.ID == key }) {
				return *t, "", errors.New("An entry has a field this question does not use")
			}
			if len(v) > maxEntryValue || strings.ContainsAny(v, "\n\r") || !utf8.ValidString(v) {
				return *t, "", fmt.Errorf("Keep each field under %d characters on one line", maxEntryValue)
			}
		}
		for _, f := range t.fields {
			if f.Required && strings.TrimSpace(entry[f.ID]) == "" {
				return *t, "", fmt.Errorf("Fill in “%s” for each entry", f.Label)
			}
		}
		lines = append(lines, entryLine(*t, entry))
	}
	return *t, strings.Join(lines, "\n"), nil
}

// recordEntries keeps the fields with the answer and records one finding per entry.
func (e *Encounter) recordEntries(t backgroundTopic, entries []map[string]string) {
	a := &e.Answers[len(e.Answers)-1]
	a.Entries = make([]map[string]string, 0, len(entries))
	for _, entry := range entries {
		words := map[string]string{}
		for k, v := range entry {
			if k != "selection" {
				words[k] = v
			}
		}
		a.Entries = append(a.Entries, words)
		before := len(e.Facts)
		e.recordFinding(FindingProposal{
			Evidence: Evidence{a.ID, entryLine(t, entry)}, Concept: entryConcept(t, entry), Status: "reported_present", Subject: t.subject(),
		}, "patient_answer", "", false)
		if t.id == "medicines" && len(e.Facts) > before {
			by := "user"
			if a.By != "" {
				by = "carer"
			}
			if link, err := medicines.Fixture.Choose(words["name"], entry["selection"], by); err == nil {
				e.Facts[before].Medicine = &link
			}
		}
	}
}
