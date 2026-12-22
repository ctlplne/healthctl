package clinical

import (
	"strings"
	"unicode"
)

type languageContent struct {
	Review                                                                         contentReview
	Version, Locale, Population, Owner, Reassessment, Distinctive, Markers, Notice string
	Sources                                                                        []string
}

var language, languageTokens = loadLanguage()

func loadLanguage() (languageContent, map[string]int) {
	var c languageContent
	readContentFile("language.json", &c)
	if c.Version != PolicyVersion || c.Locale == "" || c.Owner == "" || len(c.Sources) == 0 || c.Population == "" || c.Reassessment == "" || c.Notice == "" || c.Distinctive == "" || c.Markers == "" {
		contentFail("language.json", "incomplete language policy")
	}
	tags := map[string]int{}
	for _, word := range strings.Fields(c.Markers) {
		tags[word] = 1
	}
	for _, word := range strings.Fields(c.Distinctive) {
		tags[word] = 2
	}
	return c, tags
}

// A language warning is independent of negation and of every emergency rule.
// Keep original byte ranges even when a word contains an uppercase letter.
func romanized(text string) string {
	if len(text) < 3 {
		return ""
	}
	prev, start := -1, -1
	finish := func(end int) string {
		if start == -1 {
			return ""
		}
		weight := languageTokens[strings.ToLower(text[start:end])]
		if weight == 2 {
			return text[start:end]
		}
		if weight == 1 {
			if prev >= 0 && start-prev <= 40 {
				return text[prev:end]
			}
			prev = start
		}
		start = -1
		return ""
	}
	for i, r := range text {
		if unicode.IsLetter(r) {
			if start < 0 {
				start = i
			}
		} else {
			if quote := finish(i); quote != "" {
				return quote
			}
			if strings.ContainsRune(".!?;\n", r) {
				prev = -1
			}
		}
	}
	return finish(len(text))
}
