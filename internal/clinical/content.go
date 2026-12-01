package clinical

import (
	"bytes"
	"embed"
	"encoding/json"
	"fmt"
	"path"
	"regexp"
	"sort"
	"strings"
	"time"
)

// The interview checklist for each kind of concern lives in one JSON file
// under content/pathways, so a clinician can review it without reading code.
// docs/clinical-content.md is the same content as a review sheet, generated
// by ReviewSheet. The files are compiled into the program and checked when
// it starts: a file that fails a check stops the program with the reason.
//
//go:embed content/pathways/*.json content/background.json
var contentFiles embed.FS

// Review statuses a content file may carry. Only "reviewed" removes the
// development label, and it needs a named reviewer and a date.
const (
	contentDevelopment = "development"
	contentReviewed    = "reviewed"
)

type contentReview struct {
	Status     string `json:"status"`
	Reviewer   string `json:"reviewer"`
	ReviewedOn string `json:"reviewedOn"`
}

type contentPathway struct {
	ID                string        `json:"id"`
	Label             string        `json:"label"`
	Order             int           `json:"order"`
	AskAs             string        `json:"askAs"`
	Review            contentReview `json:"review"`
	RecognizedBy      string        `json:"recognizedBy"`
	InterviewGuidance []string      `json:"interviewGuidance"`
	RequiredDetails   []string      `json:"requiredDetails"`
	SafetyQuestions   []struct {
		Key      string `json:"key"`
		Question string `json:"question"`
	} `json:"safetyQuestions"`
	DangerousCauses []struct {
		Condition string `json:"condition"`
		Line      string `json:"line"`
	} `json:"dangerousCauses"`
}

var contentKey = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

// parsePathway reads one content file strictly: an unknown field is an error.
func parsePathway(name string, raw []byte) (contentPathway, error) {
	var p contentPathway
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&p); err != nil {
		return p, fmt.Errorf("%s: %w", name, err)
	}
	return p, p.check(name)
}

func (p contentPathway) check(name string) error {
	bad := func(format string, a ...any) error { return fmt.Errorf("%s: "+format, append([]any{name}, a...)...) }
	if !contentKey.MatchString(p.ID) || p.ID+".json" != path.Base(name) {
		return bad("id %q must match the file name", p.ID)
	}
	if strings.TrimSpace(p.Label) == "" || p.Order < 1 {
		return bad("label and a positive order are required")
	}
	if p.AskAs != strings.TrimSpace(p.AskAs) || !strings.HasPrefix(p.AskAs, "your ") && !strings.HasPrefix(p.AskAs, "the ") {
		return bad("askAs must name the concern as it reads inside a question, starting with \"your\" or \"the\"")
	}
	if err := p.Review.check(); err != nil {
		return bad("%v", err)
	}
	if _, err := regexp.Compile(p.RecognizedBy); err != nil || p.RecognizedBy == "" {
		return bad("recognizedBy must be a valid pattern")
	}
	seen := map[string]bool{}
	for _, d := range p.RequiredDetails {
		if _, ok := elementIntent[d]; !ok || seen[d] {
			return bad("required detail %q is unknown or repeated", d)
		}
		seen[d] = true
	}
	seen = map[string]bool{}
	for _, q := range p.SafetyQuestions {
		if !contentKey.MatchString(q.Key) || seen[q.Key] {
			return bad("safety question key %q is invalid or repeated", q.Key)
		}
		seen[q.Key] = true
		if text := strings.TrimSpace(q.Question); !strings.HasSuffix(text, "?") || strings.Count(text, "?") != 1 {
			return bad("safety question %q must be one question ending with a question mark", q.Key)
		}
	}
	for _, c := range p.DangerousCauses {
		if found, ok := findCondition(c.Condition); !ok || found.Name != c.Condition {
			return bad("dangerous cause %q is not a name on the app's condition list", c.Condition)
		}
		if strings.TrimSpace(c.Line) == "" {
			return bad("dangerous cause %q needs its line", c.Condition)
		}
	}
	return nil
}

// readContent parses and checks every embedded file, in display order.
func readContent() ([]contentPathway, error) {
	names, err := contentFiles.ReadDir("content/pathways")
	if err != nil {
		return nil, err
	}
	var out []contentPathway
	orders := map[int]string{}
	for _, n := range names {
		raw, err := contentFiles.ReadFile("content/pathways/" + n.Name())
		if err != nil {
			return nil, err
		}
		p, err := parsePathway(n.Name(), raw)
		if err != nil {
			return nil, err
		}
		if other, ok := orders[p.Order]; ok {
			return nil, fmt.Errorf("%s: order %d is already used by %s", n.Name(), p.Order, other)
		}
		orders[p.Order] = n.Name()
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Order < out[j].Order })
	return out, nil
}

// contentBackground is content/background.json: the routine background
// questions and the tick-box review of systems.
type contentBackground struct {
	Version string        `json:"version"`
	Review  contentReview `json:"review"`
	Topics  []struct {
		ID         string   `json:"id"`
		Section    string   `json:"section"`
		Extended   bool     `json:"extended"`
		Subject    string   `json:"subject"`
		Question   string   `json:"question"`
		Reason     string   `json:"reason"`
		EntryLabel string   `json:"entryLabel"`
		Hint       string   `json:"hint"`
		None       string   `json:"none"`
		Concept    string   `json:"concept"`
		Aliases    []string `json:"aliases"`
		Denials    []string `json:"denials"`
	} `json:"topics"`
	SystemsQuestion string `json:"systemsQuestion"`
	SystemsReason   string `json:"systemsReason"`
	SystemsNone     string `json:"systemsNone"`
	Systems         []struct {
		ID    string   `json:"id"`
		Label string   `json:"label"`
		Items []string `json:"items"`
	} `json:"systems"`
}

func (r contentReview) check() error {
	switch r.Status {
	case contentDevelopment:
		if r.Reviewer != "" || r.ReviewedOn != "" {
			return fmt.Errorf("development content must not name a reviewer or date")
		}
	case contentReviewed:
		if strings.TrimSpace(r.Reviewer) == "" {
			return fmt.Errorf("reviewed content must name its reviewer")
		}
		if _, err := time.Parse("2006-01-02", r.ReviewedOn); err != nil {
			return fmt.Errorf("reviewed content needs a reviewedOn date as YYYY-MM-DD")
		}
	default:
		return fmt.Errorf("review status must be %q or %q", contentDevelopment, contentReviewed)
	}
	return nil
}

func parseBackground(raw []byte) (contentBackground, error) {
	var b contentBackground
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&b); err != nil {
		return b, fmt.Errorf("background.json: %w", err)
	}
	bad := func(format string, a ...any) error { return fmt.Errorf("background.json: "+format, a...) }
	if b.Version == "" {
		return b, bad("a version is required")
	}
	if err := b.Review.check(); err != nil {
		return b, bad("%v", err)
	}
	// The app refers to the first two topics by position.
	if len(b.Topics) < 2 || b.Topics[0].ID != "medicines" || b.Topics[1].ID != "allergies" {
		return b, bad("the first two topics must be medicines and allergies")
	}
	seen := map[string]bool{}
	for _, t := range b.Topics {
		if !contentKey.MatchString(t.ID) || seen[t.ID] {
			return b, bad("topic id %q is invalid or repeated", t.ID)
		}
		seen[t.ID] = true
		if t.Subject != "self" && t.Subject != "family" {
			return b, bad("topic %s: subject must be self or family", t.ID)
		}
		for name, v := range map[string]string{"section": t.Section, "reason": t.Reason, "entryLabel": t.EntryLabel, "hint": t.Hint, "concept": t.Concept} {
			if strings.TrimSpace(v) == "" {
				return b, bad("topic %s needs its %s", t.ID, name)
			}
		}
		if q := strings.TrimSpace(t.Question); !strings.HasSuffix(q, "?") || strings.Count(q, "?") != 1 {
			return b, bad("topic %s must be one question ending with a question mark", t.ID)
		}
		if !strings.HasSuffix(t.None, ".") {
			return b, bad("topic %s needs a \"none\" answer that is a full sentence", t.ID)
		}
	}
	if !strings.HasSuffix(b.SystemsQuestion, ".") && !strings.HasSuffix(b.SystemsQuestion, "?") || strings.TrimSpace(b.SystemsReason) == "" || strings.TrimSpace(b.SystemsNone) == "" {
		return b, bad("the review of systems needs its question, reason and \"none\" answer")
	}
	seen = map[string]bool{}
	for _, sys := range b.Systems {
		if !contentKey.MatchString(sys.ID) || seen[sys.ID] || strings.TrimSpace(sys.Label) == "" || len(sys.Items) == 0 {
			return b, bad("body system %q needs a unique id, a label and at least one symptom", sys.ID)
		}
		seen[sys.ID] = true
		items := map[string]bool{}
		for _, item := range sys.Items {
			// A comma would be read as two ticked symptoms.
			if item != strings.TrimSpace(item) || item == "" || strings.Contains(item, ",") || item == b.SystemsNone || items[item] {
				return b, bad("body system %s: symptom %q is empty, repeated or contains a comma", sys.ID, item)
			}
			items[item] = true
		}
	}
	return b, nil
}

func loadBackground() (contentBackground, []backgroundTopic, []bodySystem, string, string, string) {
	raw, err := contentFiles.ReadFile("content/background.json")
	if err != nil {
		panic("clinical content: " + err.Error())
	}
	b, err := parseBackground(raw)
	if err != nil {
		panic("clinical content: " + err.Error())
	}
	var topics []backgroundTopic
	for _, t := range b.Topics {
		topics = append(topics, backgroundTopic{
			id: t.ID, section: t.Section, question: t.Question, reason: t.Reason, entryLabel: t.EntryLabel, hint: t.Hint,
			none: t.None, concept: t.Concept, aliases: t.Aliases, denials: t.Denials, extended: t.Extended, family: t.Subject == "family",
		})
	}
	var systems []bodySystem
	for _, sys := range b.Systems {
		systems = append(systems, bodySystem{id: sys.ID, label: sys.Label, items: sys.Items})
	}
	return b, topics, systems, b.SystemsQuestion, b.SystemsReason, b.SystemsNone
}

var backgroundContent, backgroundTopics, bodySystems, systemsQuestion, systemsReason, systemsNone = loadBackground()

// BackgroundVersion identifies the background and review-of-systems content.
var BackgroundVersion = backgroundContent.Version

type dangerousCause struct{ condition, line string }

// The interview reads these four tables. They are filled from the content
// files before anything else in the package runs.
var content, pathways, completeness, redFlags, dontMiss = loadContent()

func loadContent() ([]contentPathway, []pathwayDefinition, map[string][]string, map[string][]redFlag, map[string][]dangerousCause) {
	all, err := readContent()
	if err != nil {
		panic("clinical content: " + err.Error())
	}
	var defs []pathwayDefinition
	details, flags, causes := map[string][]string{}, map[string][]redFlag{}, map[string][]dangerousCause{}
	for _, p := range all {
		defs = append(defs, pathwayDefinition{id: p.ID, concern: regexp.MustCompile(p.RecognizedBy), context: p.InterviewGuidance, review: p.Review.Status, askAs: p.AskAs})
		details[p.ID] = p.RequiredDetails
		for _, q := range p.SafetyQuestions {
			flags[p.ID] = append(flags[p.ID], redFlag{q.Key, q.Question})
		}
		for _, c := range p.DangerousCauses {
			causes[p.ID] = append(causes[p.ID], dangerousCause{c.Condition, c.Line})
		}
	}
	return all, defs, details, flags, causes
}

func pathwayByID(id string) *pathwayDefinition {
	for i := range pathways {
		if pathways[i].id == id {
			return &pathways[i]
		}
	}
	return nil
}

// concernName is how the app names a concern inside its own questions when
// the user has more than one.
func concernName(id string) string {
	if d := pathwayByID(id); d != nil {
		return d.askAs
	}
	return "this"
}

// pathwayReviewStatus is the status stored with an encounter's pathway.
func pathwayReviewStatus(status string) string {
	if status == contentReviewed {
		return "clinically_reviewed"
	}
	return "unvalidated_development"
}

// ReviewSheet renders every content file as one document for clinical review.
func ReviewSheet() string {
	var b strings.Builder
	b.WriteString("# Clinical content review sheet\n\n")
	b.WriteString("Generated from `internal/clinical/content/pathways/`. Do not edit this page: change the content file and regenerate it with `UPDATE_REVIEW_SHEET=1 go test ./internal/clinical/ -run TestReviewSheet`.\n\n")
	b.WriteString("Each section is the checklist the app applies when a user's own words match that kind of concern. Content marked **development** has not been clinically reviewed. To record a review, set `review.status` to `reviewed` and fill in `reviewer` and `reviewedOn` in the file.\n\n")
	fmt.Fprintf(&b, "Pathway version: `%s`.\n", PathwayVersion)
	for _, p := range content {
		fmt.Fprintf(&b, "\n## %s\n\n", p.Label)
		fmt.Fprintf(&b, "File: `%s.json`. ", p.ID)
		if p.Review.Status == contentReviewed {
			fmt.Fprintf(&b, "Review: **reviewed** by %s on %s.\n", p.Review.Reviewer, p.Review.ReviewedOn)
		} else {
			b.WriteString("Review: **development, not clinically reviewed**.\n")
		}
		fmt.Fprintf(&b, "\nWhen a user has more than one concern, the app names this one as “%s”, for example “%s”\n", p.AskAs, strings.ReplaceAll(intentCatalog["onset"].question, "{topic}", p.AskAs))
		b.WriteString("\n**Details the app requires before review**\n\n")
		for _, d := range p.RequiredDetails {
			it := intentCatalog[elementIntent[d]]
			fmt.Fprintf(&b, "- %s. Asked as: “%s”\n", upperFirst(elementLabel[d]), strings.ReplaceAll(it.question, "{topic}", "this"))
		}
		b.WriteString("\n**Safety questions the app asks (a yes raises an urgent warning)**\n\n")
		if len(p.SafetyQuestions) == 0 {
			b.WriteString("- None.\n")
		}
		for _, q := range p.SafetyQuestions {
			fmt.Fprintf(&b, "- %s\n", q.Question)
		}
		b.WriteString("\n**Dangerous causes the app tells the user to raise**\n\n")
		if len(p.DangerousCauses) == 0 {
			b.WriteString("- None.\n")
		}
		for _, c := range p.DangerousCauses {
			fmt.Fprintf(&b, "- %s: “%s”\n", c.Condition, c.Line)
		}
		b.WriteString("\n**Guidance given to the model for its own questions**\n\n")
		for _, g := range p.InterviewGuidance {
			fmt.Fprintf(&b, "- %s\n", g)
		}
		fmt.Fprintf(&b, "\n**Words that select this checklist** (technical pattern)\n\n`%s`\n", p.RecognizedBy)
	}
	reviewLine := "Review: **development, not clinically reviewed**."
	if backgroundContent.Review.Status == contentReviewed {
		reviewLine = fmt.Sprintf("Review: **reviewed** by %s on %s.", backgroundContent.Review.Reviewer, backgroundContent.Review.ReviewedOn)
	}
	fmt.Fprintf(&b, "\n## Background questions\n\nFile: `background.json`, version `%s`. %s\n\nThe app asks these in every guided history. Each can be answered with the listed \"none\" answer, in the user's own words, or skipped. Topics marked *full interview only* are left out of short, return, report-first and demonstration visits.\n", backgroundContent.Version, reviewLine)
	for _, t := range backgroundTopics {
		fmt.Fprintf(&b, "\n**%s: %s**", t.section, t.question)
		if t.extended {
			b.WriteString(" *(full interview only)*")
		}
		fmt.Fprintf(&b, "\n\n- Prompt shown with the answer box: “%s”\n- One-tap answer: “%s”\n- Why the app says it asks: “%s”\n", t.hint, t.none, t.reason)
		if t.family {
			b.WriteString("- Answers are read as being about relatives, not the user, unless the user writes “I” or “my”.\n")
		}
	}
	fmt.Fprintf(&b, "\n## Review of systems\n\nFile: `background.json`. %s\n\nAsked at the end of a full interview, one body system at a time, as tick boxes: “%s” Each list ends with “%s”. A ticked symptom is recorded as the user's own report for the past month and goes through the urgent screen like typed words. It does not start that symptom's checklist.\n\n", reviewLine, systemsQuestion, systemsNone)
	for _, sys := range bodySystems {
		fmt.Fprintf(&b, "- **%s:** %s\n", sys.label, strings.Join(sys.items, "; "))
	}
	return b.String()
}

func upperFirst(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}
