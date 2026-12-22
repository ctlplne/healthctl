package clinical

import (
	"regexp"
	"strings"
)

// The concept vocabulary maps a finding to a plain term and, where one is
// well established, an ICD-10-CM code. Contradiction checks compare terms, so
// "breathlessness" and "shortness of breath" are the same finding. This is
// development content that has not been clinically reviewed.
const VocabularyVersion = "development-2"

type conceptTerm struct {
	Term     string
	Code     string
	Synonyms []string
}

// The terms live in content/vocabulary.json; see content.go.

// Qualifiers that keep a concept's meaning. Location words are not here: an
// ankle swelling and a leg swelling are different findings.
var conceptQualifiers = map[string]bool{
	"dry": true, "wet": true, "productive": true, "mild": true, "moderate": true, "severe": true, "sudden": true, "intermittent": true,
	"persistent": true, "constant": true, "new": true, "recent": true, "current": true, "ongoing": true, "occasional": true, "slight": true,
	"bad": true, "worsening": true, "chronic": true, "acute": true, "frequent": true, "self-reported": true, "reported": true, "possible": true,
}

func (t conceptTerm) names() []string { return append([]string{t.Term}, t.Synonyms...) }

// genericWords don't identify a symptom on their own.
var genericWords = map[string]bool{"pain": true, "ache": true, "my": true, "in": true, "the": true, "a": true, "of": true, "or": true, "is": true, "when": true, "feel": true, "feeling": true, "up": true, "out": true, "to": true, "at": true, "on": true, "and": true, "loss": true, "change": true, "more": true, "often": true, "can't": true, "cannot": true, "trouble": true, "difficulty": true, "hard": true, "being": true}

// mentionedIn reports whether the user's words name this symptom, exactly or
// by every distinctive word of one of its names ("my stomach hurts" names
// stomach pain).
func (t conceptTerm) mentionedIn(lower string) bool {
	for _, n := range t.names() {
		n = strings.ToLower(n)
		if wholeWord(lower, n) {
			return true
		}
		distinctive := 0
		found := true
		for _, w := range strings.Fields(n) {
			if genericWords[w] {
				continue
			}
			distinctive++
			if !wholeWord(lower, w) {
				found = false
				break
			}
		}
		if found && distinctive > 0 {
			return true
		}
	}
	return false
}

var nonWord = regexp.MustCompile(`[^a-z0-9'’-]+`)

func wholeWord(text, phrase string) bool {
	text, phrase = strings.ToLower(text), strings.ToLower(phrase)
	for i := 0; ; {
		j := strings.Index(text[i:], phrase)
		if j < 0 {
			return false
		}
		start, end := i+j, i+j+len(phrase)
		if (start == 0 || !isWordByte(text[start-1])) && (end == len(text) || !isWordByte(text[end])) {
			return true
		}
		i = start + 1
	}
}

func isWordByte(b byte) bool { return b >= 'a' && b <= 'z' || b >= '0' && b <= '9' || b == '\'' }

// lookupConcept maps a concept to a vocabulary term when it names one, alone
// or with qualifiers that keep its meaning.
func lookupConcept(concept string) (conceptTerm, bool) {
	words := strings.Fields(nonWord.ReplaceAllString(strings.ToLower(concept), " "))
	if len(words) == 0 {
		return conceptTerm{}, false
	}
	for len(words) > 0 && conceptQualifiers[words[0]] {
		words = words[1:]
	}
	core := strings.Join(words, " ")
	term, ok := conceptIndex[core]
	return term, ok
}

// Normalize only immutable vocabulary strings once. Keep the original
// first-match rule for shared aliases. No user text enters the index.
var conceptIndex = func() map[string]conceptTerm {
	result := map[string]conceptTerm{}
	for _, term := range vocabulary {
		for _, name := range term.names() {
			key := strings.Join(strings.Fields(nonWord.ReplaceAllString(strings.ToLower(name), " ")), " ")
			if _, ok := result[key]; !ok {
				result[key] = term
			}
		}
	}
	return result
}()

// sameConcept compares two findings by vocabulary term when both have one.
func sameConcept(a, b string) bool {
	if strings.EqualFold(strings.TrimSpace(a), strings.TrimSpace(b)) {
		return true
	}
	ta, okA := lookupConcept(a)
	tb, okB := lookupConcept(b)
	return okA && okB && ta.Term == tb.Term
}

var medicineConcept = regexp.MustCompile(`(?i)\b(medicines?|medications?|tablets?|pills?|capsules?|supplements?|inhalers?|doses?|prescri\w*|drugs?|antibiotics?)\b`)
var allergyConcept = regexp.MustCompile(`(?i)\ballerg(?:y|ies|ic)\b`)

// factCategory places a finding in the brief's medicines and allergies
// section from where it was recorded: the question it answered, a medicine
// entry, or a concept that names a medicine or an allergy.
func (e *Encounter) factCategory(f FindingProposal) string {
	if a := e.answer(f.AnswerID); a != nil {
		switch {
		case a.Kind == "medication_use" || a.QuestionSource != nil && a.QuestionSource.Key == "medication_start":
			return "medication"
		case a.Kind == "reply" && backgroundTopics[0].matches(a.Question):
			return "medication"
		case a.Kind == "reply" && backgroundTopics[1].matches(a.Question):
			return "allergy"
		}
	}
	switch {
	case allergyConcept.MatchString(f.Concept):
		return "allergy"
	case medicineConcept.MatchString(f.Concept):
		return "medication"
	}
	return ""
}
