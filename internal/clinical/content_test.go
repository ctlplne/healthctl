package clinical

import (
	"os"
	"strings"
	"testing"
)

func TestContentFilesLoadInOrder(t *testing.T) {
	want := []string{"nail_change", "eye_appearance", "bowel_change", "respiratory", "headache", "abdominal", "dizziness",
		"fever", "chest_pain", "joint_pain", "back_pain", "urinary", "skin_rash", "fatigue", "diabetes_followup", "blood_pressure_followup",
		"child_fever", "child_breathing", "child_gut", "pregnancy_concern"}
	if len(pathways) != len(want) {
		t.Fatalf("loaded %d pathways, want %d", len(pathways), len(want))
	}
	for i, p := range pathways {
		if p.id != want[i] {
			t.Fatalf("pathway %d is %q, want %q", i, p.id, want[i])
		}
		if len(completeness[p.id]) == 0 {
			t.Fatalf("%s lost its required details", p.id)
		}
	}
	if len(redFlags["respiratory"]) != 2 || len(dontMiss["headache"]) != 2 {
		t.Fatal("safety questions or dangerous causes were not loaded")
	}
	// Every checklist has safety questions, related-symptom questions and
	// dangerous causes, except nail changes, which have no urgent cause.
	for _, p := range pathways {
		if len(related[p.id]) == 0 {
			t.Errorf("%s has no related-symptom questions", p.id)
		}
		if p.id != "nail_change" && (len(redFlags[p.id]) == 0 || len(dontMiss[p.id]) == 0) {
			t.Errorf("%s has no safety questions or dangerous causes", p.id)
		}
	}
}

// A content file is checked when the program starts. Each of these mistakes
// must stop it instead of silently weakening the interview.
func TestContentFileChecks(t *testing.T) {
	good := `{"id":"x","label":"X","order":1,"askAs":"your x","review":{"status":"development","reviewer":"","reviewedOn":""},"recognizedBy":"(?i)\\bx\\b","interviewGuidance":[],"requiredDetails":["onset"],"safetyQuestions":[{"key":"a","question":"Is it severe?"}],"dangerousCauses":[{"condition":"Pneumonia","line":"Ask your clinician."}]}`
	if _, err := parsePathway("x.json", []byte(good)); err != nil {
		t.Fatalf("valid file rejected: %v", err)
	}
	cases := map[string][2]string{
		"unknown field":                         {`"label":"X"`, `"label":"X","extra":1`},
		"id differs from file name":             {`"id":"x"`, `"id":"y"`},
		"concern name not usable in a question": {`"askAs":"your x"`, `"askAs":"x"`},
		"unknown status":                        {`"status":"development"`, `"status":"approved"`},
		"reviewed without reviewer":             {`"status":"development"`, `"status":"reviewed"`},
		"development with reviewer":             {`"reviewer":""`, `"reviewer":"Dr Example"`},
		"bad pattern":                           {`(?i)\\bx\\b`, `(`},
		"unknown required detail":               {`["onset"]`, `["shoe size"]`},
		"safety question not asked":             {`Is it severe?`, `It is severe.`},
		"two questions in one":                  {`Is it severe?`, `Is it severe? Is it new?`},
		"cause not on condition list":           {`"condition":"Pneumonia"`, `"condition":"Made-up illness"`},
		"cause without a line":                  {`"line":"Ask your clinician."`, `"line":" "`},
	}
	for name, c := range cases {
		if !strings.Contains(good, c[0]) {
			t.Fatalf("%s: test setup does not apply", name)
		}
		if _, err := parsePathway("x.json", []byte(strings.Replace(good, c[0], c[1], 1))); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	reviewed := strings.Replace(good, `"status":"development","reviewer":"","reviewedOn":""`, `"status":"reviewed","reviewer":"Dr Example","reviewedOn":"2026-12-01"`, 1)
	p, err := parsePathway("x.json", []byte(reviewed))
	if err != nil || pathwayReviewStatus(p.Review.Status) != "clinically_reviewed" {
		t.Fatalf("a named, dated review must be accepted: %v", err)
	}
	if pathwayReviewStatus(contentDevelopment) != "unvalidated_development" {
		t.Fatal("development content must keep its unvalidated label")
	}
}

// The review sheet clinicians read must match the content the app runs.
func TestReviewSheet(t *testing.T) {
	const path = "../../docs/clinical-content.md"
	want := ReviewSheet()
	if !strings.Contains(want, arithmetic.Rights) || !strings.Contains(want, arithmetic.Registry[0].Source) {
		t.Fatal("calculator review missing")
	}
	if !strings.Contains(want, checkRules.Source) || !strings.Contains(want, checkRules.Pairs[0].Quote) {
		t.Fatal("missing medicine review")
	}
	if os.Getenv("UPDATE_REVIEW_SHEET") != "" {
		if err := os.WriteFile(path, []byte(want), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	got, err := os.ReadFile(path)
	if err != nil || string(got) != want {
		t.Fatal("docs/clinical-content.md is out of date: run UPDATE_REVIEW_SHEET=1 go test ./internal/clinical/ -run TestReviewSheet")
	}
	const formPath = "../../docs/clinical-review-form.md"
	form := ReviewForm()
	if os.Getenv("UPDATE_REVIEW_SHEET") != "" {
		if err := os.WriteFile(formPath, []byte(form), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if got, err := os.ReadFile(formPath); err != nil || string(got) != form {
		t.Fatal("docs/clinical-review-form.md is out of date: run UPDATE_REVIEW_SHEET=1 go test ./internal/clinical/ -run TestReviewSheet")
	}
	files, err := ContentFiles()
	if err != nil || len(files) != len(content)+10 {
		t.Fatalf("content files: %d %v", len(files), err)
	}
	if !strings.Contains(form, "`language.json`") || !strings.Contains(want, language.Notice) {
		t.Fatal("language policy missing from review materials")
	}
	for _, f := range files {
		if !strings.Contains(form, "`"+f.Path+"`") || !strings.Contains(form, f.Digest[7:19]) {
			t.Fatalf("the sign-off form is missing %s", f.Path)
		}
	}
	for _, p := range content {
		if !strings.Contains(want, "## "+p.Label) {
			t.Fatalf("review sheet is missing %s", p.Label)
		}
	}
	if !strings.Contains(want, "development, not clinically reviewed") {
		t.Fatal("review sheet must show the development label")
	}
}

// With two concerns, each one gets its own required details, and the app
// names the concern in its question instead of saying "this".
func TestEachConcernGetsItsOwnDetails(t *testing.T) {
	e := guided(t, "I have a cough and a headache.")
	if len(e.Pathways) != 2 {
		t.Fatalf("want two concerns, got %+v", e.Pathways)
	}
	count := func(el string) (n int) {
		for _, g := range e.MissingElements() {
			if g.Element == el {
				n++
			}
		}
		return
	}
	if count("onset") != 2 || count("course") != 2 {
		t.Fatalf("onset and course must be expected once per concern: %+v", e.MissingElements())
	}
	for _, g := range e.MissingElements() {
		if !strings.Contains(g.Note, concernName(g.Pathway)) {
			t.Fatalf("a gap must name its concern: %q", g.Note)
		}
	}
	// An answer about one concern covers that concern only.
	e.Answers = append(e.Answers, Answer{ID: "t1", Kind: "reply", Active: true, Question: "When did your headache start?", Text: "Two days ago"})
	if !e.covered("headache", "onset") || e.covered("respiratory", "onset") {
		t.Fatal("the headache's onset must not count as the cough's onset")
	}
	// The app's own question names the concern it is about.
	if !e.askNextGap() {
		t.Fatal("a gap question is due")
	}
	q := e.QuestionSource
	if q == nil || q.Pathway == "" || !strings.Contains(e.Question, concernName(q.Pathway)) || strings.Contains(e.Question, " this ") {
		t.Fatalf("with two concerns the question must name one: %q %+v", e.Question, q)
	}
}

// With one concern nothing changes: every answer counts and "this" is used.
func TestOneConcernKeepsPlainWording(t *testing.T) {
	e := guided(t, "I have a headache.")
	for _, g := range e.MissingElements() {
		if strings.Contains(g.Note, "about") {
			t.Fatalf("a single concern needs no name: %q", g.Note)
		}
	}
	e.Answers = append(e.Answers, Answer{ID: "t1", Kind: "reply", Active: true, Question: "Tell me more.", Text: "It began yesterday and it is 7/10."})
	if !e.covered("headache", "onset") || !e.covered("headache", "intensity") {
		t.Fatal("the user's own words must cover onset and the 0 to 10 rating")
	}
}

func TestNewQuestionTypes(t *testing.T) {
	for key, el := range map[string]string{"radiation": "radiation", "intensity": "intensity", "duration": "duration", "frequency": "frequency"} {
		it, ok := intentCatalog[key]
		if !ok || it.element != el || elementIntent[el] != key || elementLabel[el] == "" {
			t.Fatalf("%s is not wired as a question type", key)
		}
		if got := questionElement(strings.ReplaceAll(it.question, "{topic}", "this")); got != el {
			t.Fatalf("the app's own %s question is classified as %q", key, got)
		}
	}
	for text, el := range map[string]string{
		"It spreads to my back.": "radiation", "About 6 out of 10.": "intensity",
		"Each one lasts about 20 minutes.": "duration", "It happens three times a week.": "frequency",
	} {
		if !coveredByWords[el].MatchString(text) {
			t.Errorf("%q should cover %s", text, el)
		}
	}
	for text, el := range map[string]string{"I have a headache.": "radiation", "My stomach hurts.": "intensity", "I feel dizzy.": "duration", "I have a cough.": "frequency"} {
		if coveredByWords[el].MatchString(text) {
			t.Errorf("%q must not cover %s", text, el)
		}
	}
}

// Each content file is checked at startup; these mistakes must be refused.
func TestOtherContentFileChecks(t *testing.T) {
	q := questionContent
	if err := q.check(); err != nil {
		t.Fatalf("shipped questions rejected: %v", err)
	}
	bad := q
	bad.Details = append(append(bad.Details[:0:0], q.Details...), bad.Details[0])
	if bad.check() == nil {
		t.Error("a repeated detail was accepted")
	}
	bad = q
	bad.QuestionTypes = append(bad.QuestionTypes[:0:0], q.QuestionTypes...)
	bad.QuestionTypes[0].Question = "Tell me."
	if bad.check() == nil {
		t.Error("a question type that is not a question was accepted")
	}
	c := conditionContent
	if err := c.check(); err != nil {
		t.Fatalf("shipped conditions rejected: %v", err)
	}
	wrong := c
	wrong.Version = "other"
	if wrong.check() == nil {
		t.Error("a condition list with the wrong version was accepted")
	}
	clash := c
	clash.Conditions = append(append(clash.Conditions[:0:0], c.Conditions...), c.Conditions[0])
	clash.Conditions[len(clash.Conditions)-1].Name = "A second name"
	if clash.check() == nil {
		t.Error("two conditions sharing a synonym were accepted")
	}
	v := vocabularyContent
	if err := v.check(); err != nil {
		t.Fatalf("shipped vocabulary rejected: %v", err)
	}
	dup := v
	dup.Terms = append(append(dup.Terms[:0:0], v.Terms...), v.Terms[0])
	dup.Terms[len(dup.Terms)-1].Term = "Second term"
	if dup.check() == nil {
		t.Error("two terms sharing a synonym were accepted")
	}
	s := signContent
	if err := s.check(); err != nil {
		t.Fatalf("shipped urgent signs rejected: %v", err)
	}
	broken := s
	broken.Signs = append(broken.Signs[:0:0], s.Signs...)
	broken.Signs[0].Pattern = "("
	if broken.check() == nil {
		t.Error("an urgent sign with a broken pattern was accepted")
	}
	broken.Signs[0].Pattern, broken.Signs[0].Level = s.Signs[0].Pattern, "maybe"
	if broken.check() == nil {
		t.Error("an urgent sign with an unknown level was accepted")
	}
	empty := s
	empty.Signs = nil
	if empty.check() == nil {
		t.Error("an empty urgent screen was accepted")
	}
	sheet := ReviewSheet()
	for _, want := range []string{"## Question wordings", "## Condition list", "## Symptom vocabulary", "## Urgent signs", "**Chest**"} {
		if !strings.Contains(sheet, want) {
			t.Errorf("review sheet is missing %q", want)
		}
	}
}

// A review covers the content as it read on the day. A reviewed file must
// carry the digest of what was reviewed, and any later edit to its content
// stops it counting as reviewed.
func TestReviewIsTiedToTheContentReviewed(t *testing.T) {
	const development = `{"version":"x","review":{"status":"development","reviewer":"","reviewedOn":""},"items":["a","b"]}`
	if err := CheckReview([]byte(development)); err != nil {
		t.Fatal(err)
	}
	digest, err := ContentDigest([]byte(development))
	if err != nil || !strings.HasPrefix(digest, "sha256:") || len(digest) != 71 {
		t.Fatalf("digest %q %v", digest, err)
	}
	signed := func(d string) string {
		return strings.Replace(development, `"status":"development","reviewer":"","reviewedOn":""`, `"status":"reviewed","reviewer":"Dr Example","reviewedOn":"2026-12-01"`+d, 1)
	}
	good := signed(`,"contentDigest":"` + digest + `"`)
	if err := CheckReview([]byte(good)); err != nil {
		t.Fatalf("a review of unchanged content was refused: %v", err)
	}
	// The digest ignores the review block and formatting, and nothing else.
	if spaced, _ := ContentDigest([]byte(strings.ReplaceAll(good, `,"items"`, `, "items"`))); spaced != digest {
		t.Fatal("recording a review, or reformatting, changed the content digest")
	}
	for name, raw := range map[string]string{
		"reviewed with no digest":           signed(""),
		"content edited after review":       strings.Replace(good, `"b"`, `"c"`, 1),
		"content added after review":        strings.Replace(good, `["a","b"]`, `["a","b","c"]`, 1),
		"version changed after review":      strings.Replace(good, `"version":"x"`, `"version":"y"`, 1),
		"development content with a digest": strings.Replace(development, `"reviewedOn":""`, `"reviewedOn":"","contentDigest":"`+digest+`"`, 1),
	} {
		if CheckReview([]byte(raw)) == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	// Nothing shipped is marked reviewed until a clinician has signed for it.
	files, err := ContentFiles()
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		if f.Status != contentDevelopment || f.Reviewer != "" {
			t.Errorf("%s is marked %s by %q: a signed form must exist for it", f.Path, f.Status, f.Reviewer)
		}
	}
}
