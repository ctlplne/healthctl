package clinical

import "strings"

// AttributionCheck links one display-only question to the answers that need
// review. It is never a diagnosis, a warning or a finding about either person.
type AttributionCheck struct {
	AnswerIDs []string `json:"answerIds"`
	Message   string   `json:"message"`
}

// CarerFirstPerson uses the same tokens as the witness rules. "My mother"
// can name the person attending. A later "I" still needs review.
func CarerFirstPerson(text string) bool {
	words := tokenize(text)
	for i, word := range words {
		if firstPronouns[word.word] {
			return true
		}
		if word.word == "my" && (i+1 == len(words) || !relativeNouns[strings.TrimSuffix(words[i+1].word, "'s")]) {
			return true
		}
	}
	return false
}

func (e Encounter) checkAttribution() *AttributionCheck {
	var ids []string
	for _, a := range e.Answers {
		if !a.Active || a.SourceOutdated || a.By == "" || sourceOf(a) != fromWitness ||
			len(a.Entries) != 0 || evidenceDisposition(a) != "provided" {
			continue
		}
		switch a.Kind {
		case "concern", "background", "agenda", "reply":
			if CarerFirstPerson(a.Text) {
				ids = append(ids, a.ID)
			}
		}
	}
	if len(ids) == 0 {
		return nil
	}
	return &AttributionCheck{AnswerIDs: ids, Message: "Who does the carer mean by “I” or “my”? Check whether the words describe the carer or the person attending. Details may be missing from the findings."}
}
