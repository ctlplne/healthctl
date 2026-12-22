package clinical

import (
	"regexp"
	"strings"
)

// Treat horizontal separators in a warning phrase as a single blank. Never
// join lines. Preserve the original byte boundaries for evidence, including
// tabs, non-breaking spaces and UTF-8 text before or after the match.
var warningBlanks = regexp.MustCompile(`[\t\p{Zs}]+`)

func warningText(text string) (string, []int) {
	// Ordinary ASCII spaces are already canonical.
	if !strings.Contains(text, "  ") && !strings.ContainsRune(text, '\t') && strings.IndexFunc(text, func(r rune) bool { return r > 127 }) < 0 {
		return text, nil
	}
	var b strings.Builder
	var offsets []int
	last := 0
	copyBytes := func(end int) {
		b.WriteString(text[last:end])
		for i := last; i < end; i++ {
			offsets = append(offsets, i)
		}
	}
	for _, span := range warningBlanks.FindAllStringIndex(text, -1) {
		if text[span[0]:span[1]] == " " {
			continue
		}
		copyBytes(span[0])
		b.WriteByte(' ')
		offsets = append(offsets, span[0])
		last = span[1]
	}
	if last == 0 {
		return text, nil
	}
	copyBytes(len(text))
	return b.String(), append(offsets, len(text))
}

// A finding and its warning are deduplicated by answer and exact quote.
// If a repeated quote describes both an earlier and a current event, keep
// the interrupting occurrence and its source position, in either order.
func strongestOccurrences(text string, signals []urgentSignal) []urgentSignal {
	if len(signals) < 2 {
		return signals
	}
	priority := make(map[string]bool)
	for _, s := range signals {
		if s.level == warningEmergency {
			priority[text[s.start:s.end]] = true
		}
	}
	out := signals[:0]
	for _, s := range signals {
		if s.level != warningCheck || !priority[text[s.start:s.end]] {
			out = append(out, s)
		}
	}
	return out
}
