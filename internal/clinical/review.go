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
	"background.json": "Background questions and review of systems", "questions.json": "Question wordings",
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
	if _, err := ContentFiles(); err != nil {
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
	b.WriteString("For the reviewing clinician. Read each part in [the review sheet](clinical-content.md), then mark one decision per row. \"Approve\" means the content may be shown to patients at this hospital without the \"development, not clinically reviewed\" label. Write changes on the review sheet itself. A row left blank stays development content.\n\n")
	b.WriteString("The reference in the last column identifies the exact content you read. If the content changes after you sign, the app stops treating it as reviewed until it is reviewed again.\n\n")
	b.WriteString("| Content | File | Now | Decision (approve / approve with changes / not approved) | Reference |\n| --- | --- | --- | --- | --- |\n")
	for _, f := range files {
		now := "development"
		if f.Status == contentReviewed {
			now = "reviewed by " + f.Reviewer + " on " + f.ReviewedOn
		}
		fmt.Fprintf(&b, "| %s | `%s` | %s |  | `%s` |\n", f.Title, f.Path, now, f.Digest[7:19])
	}
	b.WriteString("\n## Questions for the reviewer\n\n")
	for i, q := range []string{
		"Which of the 8 to 10 most common reasons for a visit at this clinic have no checklist here, and which checklists here are not needed?",
		"Which words do your patients use for these concerns that the \"recognised by\" patterns miss?",
		"Is any urgent sign missing, and does any sign interrupt an interview that should continue?",
		"A ticked or related symptom does not start that symptom's own checklist. Should it, for any symptom?",
		"Are the child and pregnancy checklists and urgent signs safe to switch on at this clinic? (Paediatrician and obstetrician.)",
		"Which background questions should be dropped or reworded for your patients?",
	} {
		fmt.Fprintf(&b, "%d. %s\n", i+1, q)
	}
	b.WriteString("\n## Signature\n\n")
	b.WriteString("| | |\n| --- | --- |\n| Reviewer's name | |\n| Qualification and registration number | |\n| Speciality | |\n| Date of review | |\n| Signature | |\n")
	b.WriteString("\nTo record a signed row, the maintainer runs `go run ./cmd/contentreview sign -file <file> -reviewer \"<name, registration>\" -date <YYYY-MM-DD>` for that file, bumps the content version in POLICY.md, regenerates this form and the review sheet, and keeps the signed form with the hospital's records.\n")
	return b.String()
}
