package clinical

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io/fs"
	"sort"
	"strings"
)

// A clinical review signs off one content file as it read on the day of the
// review. The file records a digest of everything in it except the review
// block, and the app refuses to start if a file marked reviewed no longer
// matches its digest. Editing reviewed content therefore needs either a new
// review or a return to development status; it can never stay "reviewed" by
// accident.

// ContentDigest is the digest a review of this file's content records.
func ContentDigest(raw []byte) (string, error) {
	var doc map[string]any
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if err := dec.Decode(&doc); err != nil {
		return "", err
	}
	delete(doc, "review")
	canonical, err := json.Marshal(doc) // map keys are written in sorted order
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("sha256:%x", sha256.Sum256(canonical)), nil
}

// CheckReview reports a file whose review does not match its content.
func CheckReview(raw []byte) error {
	var doc struct {
		Review contentReview `json:"review"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		return err
	}
	if err := doc.Review.check(); err != nil {
		return err
	}
	if doc.Review.DecisionDigest != "" && (doc.Review.Status != contentReviewed || !ValidContentFingerprint(doc.Review.DecisionDigest)) {
		return fmt.Errorf("invalid decision reference")
	}
	if doc.Review.Status != contentReviewed {
		if doc.Review.ContentDigest != "" {
			return fmt.Errorf("development content must not carry a review digest")
		}
		return nil
	}
	want, err := ContentDigest(raw)
	if err != nil {
		return err
	}
	if doc.Review.ContentDigest == "" {
		return fmt.Errorf("reviewed content must record the digest of what was reviewed (%s)", want)
	}
	if doc.Review.ContentDigest != want {
		return fmt.Errorf("the content changed after it was reviewed: have it reviewed again, or set its status back to %q", contentDevelopment)
	}
	return nil
}

// ContentFile describes one content file and where its review stands.
type ContentFile struct {
	Path       string // relative to internal/clinical/content
	Title      string
	Status     string
	Reviewer   string
	ReviewedOn string
	Digest     string // of the content as it is now
}

var contentTitles = map[string]string{
	"report-aliases.json":  "Report comparison labels",
	"in-guidance.json":     "Indian publisher links and checklist mapping",
	"calculators.json":     "Arithmetic exercises",
	"medicine-checks.json": "Fictional medicine checks",
	"language.json":        "Language limitations and Romanized Hindi",
	"background.json":      "Background questions and review of systems", "questions.json": "Question wordings",
	"conditions.json": "Condition list", "vocabulary.json": "Symptom vocabulary", "urgent-signs.json": "Urgent signs",
}

// ContentFiles lists every embedded content file, checklists first.
func ContentFiles() ([]ContentFile, error) {
	var out []ContentFile
	err := fs.WalkDir(contentFiles, "content", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".json") {
			return err
		}
		raw, err := contentFiles.ReadFile(path)
		if err != nil {
			return err
		}
		if err = CheckReview(raw); err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
		var doc struct {
			Label  string        `json:"label"`
			Review contentReview `json:"review"`
		}
		if err = json.Unmarshal(raw, &doc); err != nil {
			return err
		}
		if doc.Review.Status == contentReviewed && !ValidContentFingerprint(doc.Review.DecisionDigest) {
			return fmt.Errorf("%s: missing scoped decision reference", path)
		}
		digest, err := ContentDigest(raw)
		if err != nil {
			return err
		}
		rel := strings.TrimPrefix(path, "content/")
		title := contentTitles[rel]
		if title == "" {
			title = "Checklist: " + doc.Label
		}
		out = append(out, ContentFile{Path: rel, Title: title, Status: doc.Review.Status, Reviewer: doc.Review.Reviewer, ReviewedOn: doc.Review.ReviewedOn, Digest: digest})
		return nil
	})
	sort.SliceStable(out, func(i, j int) bool {
		return strings.HasPrefix(out[i].Path, "pathways/") && !strings.HasPrefix(out[j].Path, "pathways/")
	})
	return out, err
}

func init() {
	if err := compiledContent().Validate(); err != nil {
		panic("clinical content: " + err.Error())
	}
}

// ReviewForm renders the sign-off form a reviewing clinician fills in: one row
// per content file, with the digest that ties a signature to what was read.
func ReviewForm() string {
	files, err := ContentFiles()
	if err != nil {
		panic("clinical content: " + err.Error())
	}
	var b strings.Builder
	b.WriteString("# Clinical review sign-off form\n\n")
	b.WriteString("Generated from the content files. Do not edit by hand: run `UPDATE_REVIEW_SHEET=1 go test ./internal/clinical/ -run TestReviewSheet`.\n\n")
	b.WriteString("Read [the review sheet](clinical-content.md) and retain a separate signed copy of this form with the exact inventory and software revision. Mark one decision per row. Blank, conditional and declined rows stay in development. Record withdrawals separately. Never replace the previous decision. A file review cannot authorize clinical use, change the blocked deployment state or remove product warnings.\n\n")
	fmt.Fprintf(&b, "Policy `%s` · compiled inventory `%s`. Each reference below is the full content digest before review.\n\n", PolicyVersion, ContentFingerprint())
	b.WriteString("## Scope of this decision\n\n| Required detail | Reviewer entry |\n| --- | --- |\n| Site, jurisdiction and intended use | |\n| Software revision, roles and permitted workflows | |\n| Population, exclusions, language and region | |\n| Sources, rights, safety cases and unresolved errors | |\n| Accountable owner and incident contact | |\n| Effective date, expiry and triggers for earlier review | |\n| Prior decision, reason for change or withdrawal | |\n\n")
	b.WriteString("## File decisions\n\n| Content | File | Now | Decision (approve / changes required / decline / withdraw) | Reference |\n| --- | --- | --- | --- | --- |\n")
	for _, f := range files {
		now := "development"
		if f.Status == contentReviewed {
			now = "reviewed by " + f.Reviewer + " on " + f.ReviewedOn
		}
		fmt.Fprintf(&b, "| %s | `%s` | %s |  | `%s` |\n", f.Title, f.Path, now, f.Digest)
	}
	b.WriteString("\n## Questions for the reviewer\n\n")
	for i, q := range []string{
		"Which of the 8 to 10 most common reasons for a visit at this clinic have no checklist here, and which checklists here are not needed?",
		"Which words do people in your clinic use for these concerns that the \"recognised by\" patterns miss?",
		"Is any urgent sign missing, and does any sign interrupt an interview that should continue?",
		"A ticked or related symptom does not start that symptom's own checklist. Should it, for any symptom?",
		"Are the child and pregnancy checklists and urgent signs safe to switch on at this clinic? (Paediatrician and obstetrician.)",
		"Which background questions should be dropped or reworded for people in your clinic?",
	} {
		fmt.Fprintf(&b, "%d. %s\n", i+1, q)
	}
	b.WriteString("\n## Signature\n\n")
	b.WriteString("| | |\n| --- | --- |\n| Reviewer's name | |\n| Qualification and registration number | |\n| Speciality | |\n| Date of review | |\n| Signature | |\n")
	b.WriteString("\nThe maintainer must verify the signature, scope, dates and each digest. Follow the [decision and withdrawal procedure](v1/content.md) for a signed row. A change to content or scope requires fresh review. Keep every original and a protected inventory outside the application.\n")
	return b.String()
}
