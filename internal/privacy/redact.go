// Package privacy minimizes a copy of outbound text. Locations refer to
// original UTF-8 bytes and never leave the process.
package privacy

import (
	"bytes"
	"encoding/json"
	"regexp"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

const Version = "identifiers-2"
const Placeholder = "⟦private⟧"

type Span struct{ Start, End int }
type Masker struct{ personal []*regexp.Regexp }

// A normalized gap may span horizontal OCR spacing but must not join
// two separate rows of a report.
const gap = `(?: | ?- ?)`
const dateGap = `(?: | ?[./-] ?)`
const month = `(?:jan(?:uary)?|feb(?:ruary)?|mar(?:ch)?|apr(?:il)?|may|jun(?:e)?|jul(?:y)?|aug(?:ust)?|sep(?:t(?:ember)?)?|oct(?:ober)?|nov(?:ember)?|dec(?:ember)?)`

var common = []*regexp.Regexp{
	// With whitespace alone, five letters, four digits and one letter
	// also describe quantities such as "Total 1000 g". Require the
	// explicit label in that case. The compact pattern below is separate.
	regexp.MustCompile(`\b[a-z]{5} ?- ?[0-9]{4} ?- ?[a-z]\b`),
	regexp.MustCompile(`\bpan(?: (?:card|number|no\.?))? *[:=#-]? *[a-z]{5}(?:` + gap + `[0-9]{4}` + gap + `?|[0-9]{4}` + gap + `)[a-z]\b`),
	regexp.MustCompile(`\b(?:abha(?: (?:number|id|no\.?))? *[:=#-]? *)?[0-9]{2}(?:` + gap + `[0-9]{4}){3}\b`),
	regexp.MustCompile(`\b(?:aadhaar(?: (?:number|id|no\.?))? *[:=#-]? *)?[0-9]{4}(?:` + gap + `[0-9]{4}){2}\b`),
	regexp.MustCompile(`\b(?:mobile|tel(?:ephone)?|phone)(?: (?:number|no\.?))? *[:=#-]? *(?:\+?(?:91|1)` + gap + `?)?(?:[0-9]{5}` + gap + `?[0-9]{5}|\(?[0-9]{3}\)?` + gap + `?[0-9]{3}` + gap + `?[0-9]{4})\b`),
	regexp.MustCompile(`\b(?:dob|d\.o\.b\.?|date of birth|born on|birth date) *[:=-]? *(?:[0-9]{1,4}(?:st|nd|rd|th)?` + dateGap + `(?:` + month + `|[0-9]{1,2})\.?,?` + dateGap + `[0-9]{1,4}|` + month + `\.? [0-9]{1,2}(?:st|nd|rd|th)?,? [0-9]{2,4})\b`),
	regexp.MustCompile(`(?i)[\pL\pN._%+\-]+@[\pL\pN.\-]+`),
	regexp.MustCompile(`(?i)\b[a-z]{5}[0-9]{4}[a-z]\b`),
	regexp.MustCompile(`\b(?:[0-9]{14}|[0-9]{2}[ -][0-9]{4}[ -][0-9]{4}[ -][0-9]{4}|[0-9]{4}[ -]?[0-9]{4}[ -]?[0-9]{4})\b`),
	regexp.MustCompile(`(?:\+?(?:91|1)[ -]?)?(?:\(?[0-9]{3}\)?[ .-]?[0-9]{3}[ .-]?[0-9]{4}|[0-9]{5}[ -]?[0-9]{5}|[0-9]{4}[ -][0-9]{3}[ -][0-9]{3})\b`),
	regexp.MustCompile(`\b(?:dob|d\.o\.b\.?|date of birth|born on|birth date)\s*[:=-]?\s*[0-9]{1,4}[ ./-](?:[a-z]{3,9}|[0-9]{1,2})[ ./-][0-9]{1,4}\b`),
	regexp.MustCompile(`\b(?:pin(?: ?code)?|postal code|zip(?: code)?)\s*[:=-]?\s*[0-9]{3} ?[0-9]{2,3}\b`),
	regexp.MustCompile(`\b(?:mrn|uhid|record (?:number|no\.?)|patient id|abha(?: (?:number|id|address))?|aadhaar|tel(?:ephone)?|phone|mobile)\s*[:=#-]?\s*(?:\+?\d{1,3}[- .]?)?(?:\(?\d{3}\)?[ -]?\d{3}[ -]?\d{4}|[a-z0-9][a-z0-9._@-]{2,})`),
}
var address = regexp.MustCompile(`\b(?:address|residence|street|road|district|village|nagar|sector|lane|house no)\b[^;\n]{0,96}?([0-9]{3} ?[0-9]{3})\b`)

func New(registered ...string) Masker {
	m := Masker{}
	for _, raw := range registered {
		name, _, _ := fold(strings.TrimSpace(raw))
		if name == "" {
			continue
		}
		pieces := strings.Fields(name)
		for i := range pieces {
			pieces[i] = regexp.QuoteMeta(pieces[i])
		}
		if len(pieces) > 0 {
			m.personal = append(m.personal, regexp.MustCompile(strings.Join(pieces, `\s+`)))
		}
	}
	return m
}

// Unicode decimal digit ranges consist of consecutive zero-through-nine
// blocks. Do not convert fractions or numeral words to decimal sequences.
func decimal(r rune) rune {
	if r < utf8.RuneSelf || !unicode.IsDigit(r) {
		return r
	}
	if r <= 0xffff {
		for _, block := range unicode.Digit.R16 {
			if r >= rune(block.Lo) && r <= rune(block.Hi) {
				return '0' + (r-rune(block.Lo))/rune(block.Stride)%10
			}
		}
	} else {
		for _, block := range unicode.Digit.R32 {
			if r >= rune(block.Lo) && r <= rune(block.Hi) {
				return '0' + (r-rune(block.Lo))/rune(block.Stride)%10
			}
		}
	}
	return r
}

// Normalize for matching only. Retain the full source location of every
// normalized byte, including when a single grapheme expands or contracts.
func fold(s string) (string, []int, []int) {
	var it norm.Iter
	it.InitString(norm.NFKC, s)
	var b strings.Builder
	starts, ends := make([]int, 0, len(s)), make([]int, 0, len(s))
	space := false
	for !it.Done() {
		start := it.Pos()
		piece := it.Next()
		for _, r := range string(piece) {
			if unicode.Is(unicode.Cf, r) {
				continue
			}
			r = decimal(r)
			if r == '\t' || unicode.Is(unicode.Zs, r) {
				if space {
					ends[len(ends)-1] = it.Pos()
					continue
				}
				r = ' '
			}
			space = r == ' '
			if unicode.Is(unicode.Pd, r) {
				r = '-'
			}
			size, _ := b.WriteRune(unicode.ToLower(r))
			for range size {
				starts = append(starts, start)
				ends = append(ends, it.Pos())
			}
		}
	}
	return b.String(), starts, ends
}
func alnum(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }

func (m Masker) Text(s string) (string, []Span) {
	if s == "" {
		return s, nil
	}
	normed, starts, ends := fold(s)
	var hits []Span
	add := func(i, j int) {
		if i < j {
			hits = append(hits, Span{starts[i], ends[j-1]})
		}
	}
	for _, rx := range common {
		for _, loc := range rx.FindAllStringIndex(normed, -1) {
			add(loc[0], loc[1])
		}
	}
	for _, loc := range address.FindAllStringSubmatchIndex(normed, -1) {
		add(loc[2], loc[3])
	}
	for _, rx := range m.personal {
		for _, loc := range rx.FindAllStringIndex(normed, -1) {
			left, _ := utf8.DecodeLastRuneInString(normed[:loc[0]])
			right, _ := utf8.DecodeRuneInString(normed[loc[1]:])
			if !alnum(left) && !alnum(right) {
				add(loc[0], loc[1])
			}
		}
	}
	if len(hits) == 0 {
		return s, nil
	}
	sort.Slice(hits, func(i, j int) bool { return hits[i].Start < hits[j].Start })
	merged := hits[:0]
	for _, h := range hits {
		if n := len(merged); n > 0 && h.Start <= merged[n-1].End {
			merged[n-1].End = max(merged[n-1].End, h.End)
		} else {
			merged = append(merged, h)
		}
	}
	var out strings.Builder
	last := 0
	for _, h := range merged {
		out.WriteString(s[last:h.Start])
		out.WriteString(Placeholder)
		last = h.End
	}
	out.WriteString(s[last:])
	return out.String(), merged
}

// JSON works on the serialized copy so a nested string cannot bypass the
// same checks applied to the chief concern. Keys are application schema keys.
func (m Masker) JSON(raw []byte) ([]byte, int, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var data any
	if err := dec.Decode(&data); err != nil {
		return nil, 0, err
	}
	count := 0
	var walk func(any) any
	walk = func(v any) any {
		switch x := v.(type) {
		case string:
			safe, spans := m.Text(x)
			count += len(spans)
			return safe
		case []any:
			for i, value := range x {
				x[i] = walk(value)
			}
		case map[string]any:
			for key, value := range x {
				x[key] = walk(value)
			}
		}
		return v
	}
	safe := walk(data)
	if count == 0 {
		return raw, 0, nil
	}
	dataBytes, err := json.Marshal(safe)
	return dataBytes, count, err
}
