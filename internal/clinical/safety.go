package clinical

import (
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Development policy v4. These rules have not been clinically reviewed. They
// complement the explicit emergency question and model flags. Their silence never
// means a person can wait. Scope and sources are in POLICY.md.

const (
	warningEmergency = "emergency" // interrupts the interview
	warningCheck     = "check"     // stays visible; the interview can continue
)

type urgentSign struct {
	pattern *regexp.Regexp
	level   string
	// atomic signs contain their own negation word, as in "won't stop bleeding".
	atomic bool
}

func sign(level string, atomic bool, expr string) urgentSign {
	return urgentSign{regexp.MustCompile(`(?i)\b(?:` + expr + `)\b`), level, atomic}
}

// The urgent signs live in content/urgent-signs.json; see content.go.

var yellowSkin = regexp.MustCompile(`(?i)\bskin (?:has |is |looks |seems )?(?:turned |turning |gone |become |becoming )?(?:a (?:little|bit) )?yellow(?:ish)?\b`)

type signMatch struct {
	start, end int
	level      string
	atomic     bool
}

// urgentSignMatches returns non-overlapping urgent sign matches, longest first.
func urgentSignMatches(text string) []signMatch {
	var all []signMatch
	for _, s := range urgentSigns {
		for _, m := range s.pattern.FindAllStringIndex(text, -1) {
			all = append(all, signMatch{m[0], m[1], s.level, s.atomic})
		}
	}
	sort.SliceStable(all, func(i, j int) bool {
		if all[i].start != all[j].start {
			return all[i].start < all[j].start
		}
		return all[i].end-all[i].start > all[j].end-all[j].start
	})
	var out []signMatch
	for _, m := range all {
		if n := len(out); n > 0 && m.start < out[n-1].end {
			if m.atomic {
				out[n-1].atomic = true
			}
			if m.level == warningEmergency {
				out[n-1].level = warningEmergency
			}
			continue
		}
		out = append(out, m)
	}
	return out
}

func urgentSignIn(text string) bool { return len(urgentSignMatches(text)) > 0 }

type urgentSignal struct {
	start, end  int
	level, rule string
}

// blocked reports whether context means the words don't describe a current
// concern for this user.
func (c spanContext) blocked() bool {
	return c.Negated || c.Hypothetical || c.Other || c.History == historyRemote
}

func levelFor(c spanContext, base string) string {
	if c.History == historyRecent {
		return warningCheck
	}
	return base
}

// screenText is the one safety screen for user text. Every input path calls it.
func screenText(text string, src textSource) []urgentSignal {
	var out []urgentSignal
	for _, re := range []*regexp.Regexp{yellowEyeWords, yellowSkin} {
		for _, m := range re.FindAllStringIndex(text, -1) {
			c := analyzeSpan(text, m[0], m[1], src)
			if c.blocked() || eyeDenial.MatchString(clauseAt(text, m[0])) || negatedInside(text, m[0], m[1]) {
				continue
			}
			out = append(out, urgentSignal{m[0], m[1], levelFor(c, warningEmergency), "reported_yellow_eyes"})
		}
	}
	for _, m := range urgentSignMatches(text) {
		if !m.atomic && negatedInside(text, m.start, m.end) {
			continue
		}
		c := analyzeSpan(text, m.start, m.end, src)
		if c.blocked() {
			continue
		}
		out = append(out, urgentSignal{m.start, m.end, levelFor(c, m.level), "reported_warning"})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].start < out[j].start })
	return out
}

// ScreenText exposes the screen to inputs that live outside an encounter, such
// as diary entries and dictation drafts. It returns the most serious signal.
func ScreenText(text, emergency string) (ScreenResult, bool) {
	signals := screenText(text, fromUser)
	if len(signals) == 0 {
		// Drafts and diary entries in another script were not screened either.
		if quote := otherScript(text); quote != "" {
			return ScreenResult{Level: warningCheck, Quote: quote, Message: warningMessage(unreadLanguage, warningCheck, emergency), PolicyVersion: PolicyVersion}, true
		}
		return ScreenResult{}, false
	}
	best := signals[0]
	for _, s := range signals {
		if s.level == warningEmergency && best.level != warningEmergency {
			best = s
		}
	}
	return ScreenResult{Level: best.level, Quote: text[best.start:best.end], Message: warningMessage(best.rule, best.level, emergency), PolicyVersion: PolicyVersion}, true
}

type ScreenResult struct {
	Level         string `json:"level"`
	Quote         string `json:"quote"`
	Message       string `json:"message"`
	PolicyVersion string `json:"policyVersion"`
}

func warningMessage(rule, level, emergency string) string {
	message := "Seek local emergency care immediately. Do not wait to finish this interview."
	switch {
	case rule == "reported_yellow_eyes" && level != warningCheck:
		message = "If the whites of your eyes or your skin look newly yellow, seek urgent medical advice today. Do not wait to finish the interview or take a photo. If you may be having an emergency, seek local emergency care immediately."
	case rule == unreadLanguage:
		message = "Part of what you wrote is not in English, so the app could not check it for signs that need urgent care. If you think this may be urgent, tell the clinic staff or seek local emergency care now. Please write your answers in English, or ask someone to help you."
	case level == warningCheck:
		message = "Get this checked promptly by a doctor, nurse or urgent care service. If it gets worse, or you think it may be an emergency, seek local emergency care immediately."
	}
	if strings.TrimSpace(emergency) != "" {
		message += " " + strings.TrimSpace(emergency)
	}
	return message
}

func (e *Encounter) addWarning(ev Evidence, rule, level, emergency string) {
	for _, w := range e.Warnings {
		if w.Active && w.Evidence == ev {
			return
		}
	}
	factID := ""
	for _, f := range e.Facts {
		if f.Active && f.Evidence == ev && (rule == "reported_warning" || rule == "structured_finding") && (urgentSignIn(f.Concept) || f.Corrected) {
			factID = f.ID
			break
		}
	}
	stored := level
	if stored == warningEmergency {
		stored = ""
	}
	e.Warnings = append(e.Warnings, Warning{Evidence: ev, FactID: factID, ID: id("w", len(e.Warnings)), Rule: rule, Level: stored, PolicyVersion: PolicyVersion, Message: warningMessage(rule, level, emergency), Active: true, CreatedAt: time.Now().UTC()})
}

// affirmative replies to a question that names an urgent sign report that sign.
var affirmative = regexp.MustCompile(`(?i)^\s*(?:yes|yeah|yep|yup|i do|i have|i did|it is|it does|correct|sometimes|occasionally|a little|a bit|once|twice|definitely|absolutely)\b|^[^.?!]{0,30}\b(?:yes|yeah)\b`)
var secondPerson = strings.NewReplacer("yourself", "myself", "Yourself", "Myself", "your", "my", "Your", "My", "you're", "I'm", "You're", "I'm", "you", "I", "You", "I")

func (e *Encounter) screen(a Answer, emergency string) {
	if pastEvent(a) {
		return
	}
	if a.Kind == "screen" {
		if a.Text == urgentYes {
			e.addWarning(Evidence{a.ID, a.Text}, "explicit_screen", warningEmergency, emergency)
		}
		return
	}
	signals := screenText(a.Text, sourceOf(a))
	for _, s := range signals {
		if s.rule == "reported_yellow_eyes" {
			e.addWarning(Evidence{a.ID, a.Text[s.start:s.end]}, s.rule, s.level, emergency)
			continue
		}
		e.recordUrgentSign(a, s, emergency)
	}
	if len(signals) == 0 && a.Kind == "reply" && affirmative.MatchString(a.Text) {
		e.screenAffirmative(a, emergency)
	}
	// The urgent signs are English wording. Words in another script were not
	// screened at all, and the user and the clinician need to know that.
	if quote := otherScript(a.Text); quote != "" {
		e.addWarning(Evidence{a.ID, quote}, unreadLanguage, warningCheck, emergency)
	}
}

// unreadLanguage is the rule for an answer the urgent screen could not read.
const unreadLanguage = "unread_language"

// otherScript returns the first run of three or more letters written in a
// script other than Latin, such as Devanagari, Tamil or Arabic. It cannot see
// another language written in Latin letters.
func otherScript(text string) string {
	start, letters := -1, 0
	for i, r := range text {
		foreign := unicode.IsLetter(r) && !unicode.Is(unicode.Latin, r)
		// Combining marks and spaces continue a run; anything else ends it.
		if foreign {
			if start < 0 {
				start = i
			}
			letters++
			continue
		}
		if start >= 0 && (unicode.Is(unicode.M, r) || r == ' ' || r == '\u200c' || r == '\u200d') {
			continue
		}
		if letters >= 3 {
			return strings.TrimSpace(text[start:i])
		}
		start, letters = -1, 0
	}
	if letters >= 3 {
		return strings.TrimSpace(text[start:])
	}
	return ""
}

// screenAffirmative handles "Yes, this morning" in reply to "Have you fainted?".
func (e *Encounter) screenAffirmative(a Answer, emergency string) {
	question := secondPerson.Replace(a.Question)
	for _, m := range urgentSignMatches(question) {
		if !m.atomic && negatedInside(question, m.start, m.end) {
			continue
		}
		if q := analyzeSpan(question, m.start, m.end, fromUser); q.Negated || q.Hypothetical || q.Other {
			continue
		}
		answer := analyzeSpan(a.Text, 0, len(a.Text), sourceOf(a))
		if answer.History == historyRemote {
			continue
		}
		level := levelFor(answer, m.level)
		if historicalQuestion.MatchString(question) && len(spans(currentNow, a.Text, 0, len(a.Text))) == 0 {
			level = warningCheck
		}
		quote := strings.TrimSpace(a.Text)
		at := strings.Index(a.Text, quote)
		ev := Evidence{a.ID, quote}
		sourceType := "patient_answer"
		e.recordFindingAt(FindingProposal{Evidence: ev, Concept: urgentTitle(strings.ToLower(question[m.start:m.end])), Status: "reported_present", Subject: "self"}, sourceType, "", false, at)
		e.addWarning(ev, "reported_warning", level, emergency)
		return
	}
}

func (e *Encounter) recordUrgentSign(a Answer, s urgentSignal, emergency string) {
	quote := a.Text[s.start:s.end]
	ev := Evidence{a.ID, quote}
	status := "reported_present"
	if uncertainAt(a.Text, s.start) {
		status = "uncertain"
	}
	sourceType := "patient_answer"
	if a.Kind == "witness" {
		sourceType = "witness_observation"
	}
	e.recordFindingAt(FindingProposal{Evidence: ev, Concept: urgentTitle(quote), Status: status, Subject: "self"}, sourceType, "", false, s.start)
	e.addWarning(ev, "reported_warning", s.level, emergency)
}

// urgentTitle names an urgent sign the app recorded as a finding. It uses the
// vocabulary term when the reported words have one that the urgent-sign rules
// still recognize ("face drooped" becomes "Facial droop"), and otherwise the
// reported words with a capital letter. The title always contains an urgent
// sign, so correcting the finding still clears its warning.
func urgentTitle(words string) string {
	words = strings.TrimSpace(words)
	if t, ok := lookupConcept(words); ok && urgentSignIn(t.Term) {
		return t.Term
	}
	r, size := utf8.DecodeRuneInString(words)
	return string(unicode.ToUpper(r)) + words[size:]
}

func firstPersonIn(text string) bool {
	for _, t := range tokenize(text) {
		if firstPronouns[t.word] || t.word == "my" {
			return true
		}
	}
	return false
}

// The structured correction wins for its primary topic. An additional clause may
// independently report a new symptom, even when the corrected finding is family
// history, denied or historical.
func (e *Encounter) screenCorrection(a Answer, f FindingProposal, emergency string) {
	active := isCurrentPersonalFinding(f)
	primarySign := false
	for _, s := range screenText(a.Text, sourceOf(a)) {
		if s.rule != "reported_warning" {
			continue
		}
		cs, ce := clauseRange(a.Text, s.start)
		clause := a.Text[cs:ce]
		separate := cs > 0 && strings.TrimSpace(a.Text[:cs]) != "" && (firstPersonIn(clause) || f.Subject == "self" && strings.Contains(strings.ToLower(clause), "now"))
		if separate {
			e.recordUrgentSign(a, s, emergency)
			continue
		}
		if active {
			primarySign = true
		}
	}
	if active && (primarySign || urgentSignIn(f.Concept) && !analyzeSpan(f.Quote, 0, len(f.Quote), fromUser).blocked()) {
		e.addWarning(f.Evidence, "structured_finding", warningEmergency, emergency)
	}
}

// hasWarning reports an active warning that interrupts the interview.
func (e *Encounter) hasWarning() bool {
	for _, w := range e.Warnings {
		if w.Active && w.Level != warningCheck {
			return true
		}
	}
	return false
}

// urgentWarnings counts the active warnings that interrupt the interview.
func (e *Encounter) urgentWarnings() int {
	n := 0
	for _, w := range e.Warnings {
		if w.Active && w.Level != warningCheck {
			n++
		}
	}
	return n
}

// hasAnyWarning includes "check this" warnings that don't interrupt.
func (e *Encounter) hasAnyWarning() bool {
	for _, w := range e.Warnings {
		if w.Active {
			return true
		}
	}
	return false
}

func (e *Encounter) resolveSource(aid string) {
	for i := range e.Warnings {
		w := &e.Warnings[i]
		if w.Active && w.AnswerID == aid {
			w.Active = false
			w.ResolvedRevision = e.HistoryRevision
		}
	}
}

func isHistoricalTime(s string) bool {
	return remoteHistory.MatchString(s) || strings.EqualFold(s, "historical") || strings.EqualFold(s, "past")
}

func isCurrentPersonalFinding(f FindingProposal) bool {
	return f.Subject == "self" && (f.Status == "reported_present" || f.Status == "uncertain") && !isHistoricalTime(f.TimeContext)
}

func pastEvent(a Answer) bool {
	d, err := time.Parse(time.DateOnly, a.EventDate)
	return err == nil && time.Since(d) > 48*time.Hour
}

// personalCurrent reports whether a matched term describes the user now.
func personalCurrent(text string, start, end int, src textSource) bool {
	return !analyzeSpan(text, start, end, src).blocked()
}

// thirdParty recognizes an explicit mention of someone else. It is used to decide
// whether an opening statement fully answers a background question.
