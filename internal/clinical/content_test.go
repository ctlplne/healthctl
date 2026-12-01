package clinical

import (
	"os"
	"strings"
	"testing"
)

func TestContentFilesLoadInOrder(t *testing.T) {
	want := []string{"nail_change", "eye_appearance", "bowel_change", "respiratory", "headache", "abdominal", "dizziness"}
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
}

// A content file is checked when the program starts. Each of these mistakes
// must stop it instead of silently weakening the interview.
func TestContentFileChecks(t *testing.T) {
	good := `{"id":"x","label":"X","order":1,"review":{"status":"development","reviewer":"","reviewedOn":""},"recognizedBy":"(?i)\\bx\\b","interviewGuidance":[],"requiredDetails":["onset"],"safetyQuestions":[{"key":"a","question":"Is it severe?"}],"dangerousCauses":[{"condition":"Pneumonia","line":"Ask your clinician."}]}`
	if _, err := parsePathway("x.json", []byte(good)); err != nil {
		t.Fatalf("valid file rejected: %v", err)
	}
	cases := map[string][2]string{
		"unknown field":               {`"label":"X"`, `"label":"X","extra":1`},
		"id differs from file name":   {`"id":"x"`, `"id":"y"`},
		"unknown status":              {`"status":"development"`, `"status":"approved"`},
		"reviewed without reviewer":   {`"status":"development"`, `"status":"reviewed"`},
		"development with reviewer":   {`"reviewer":""`, `"reviewer":"Dr Example"`},
		"bad pattern":                 {`(?i)\\bx\\b`, `(`},
		"unknown required detail":     {`["onset"]`, `["shoe size"]`},
		"safety question not asked":   {`Is it severe?`, `It is severe.`},
		"two questions in one":        {`Is it severe?`, `Is it severe? Is it new?`},
		"cause not on condition list": {`"condition":"Pneumonia"`, `"condition":"Made-up illness"`},
		"cause without a line":        {`"line":"Ask your clinician."`, `"line":" "`},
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
	if os.Getenv("UPDATE_REVIEW_SHEET") != "" {
		if err := os.WriteFile(path, []byte(want), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	got, err := os.ReadFile(path)
	if err != nil || string(got) != want {
		t.Fatal("docs/clinical-content.md is out of date: run UPDATE_REVIEW_SHEET=1 go test ./internal/clinical/ -run TestReviewSheet")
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
