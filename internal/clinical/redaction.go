package clinical

import (
	"strings"

	"github.com/ctlplne/healthctl/internal/privacy"
)

// WithRedaction binds local registration data only for the lifetime of a
// request. The mask and source ranges must never enter the wire contract.
func (in Input) WithRedaction(m privacy.Masker) Input {
	in.redaction = m
	return in
}

func (in Input) Minimize(raw []byte) ([]byte, int, error) {
	return in.redaction.JSON(raw)
}

// Providers cite literal text rather than indices. Only allow an unchanged,
// uniquely attributable substring. The normal validator checks uniqueness,
// active status, attribution and content against the original after this.
func (in Input) hidden(ev Evidence) bool {
	if strings.ContainsAny(ev.Quote, "⟦⟧") {
		return true
	}
	if ev.Quote == "" {
		return false
	}
	for _, a := range in.Answers {
		if a.ID != ev.AnswerID || !a.Active {
			continue
		}
		start := strings.Index(a.Text, ev.Quote)
		if start < 0 {
			return false
		}
		_, spans := in.redaction.Text(a.Text)
		for _, span := range spans {
			if span.Start < start+len(ev.Quote) && span.End > start {
				return true
			}
		}
	}
	return false
}
