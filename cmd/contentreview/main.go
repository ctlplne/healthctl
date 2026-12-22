// Command contentreview shows where the clinical review of each content file
// stands and records a clinician's signed review of one file.
//
//	go run ./cmd/contentreview status
//	go run ./cmd/contentreview inventory
//	go run ./cmd/contentreview compare PRIOR.json
//	go run ./cmd/contentreview affected PRIOR.json HISTORY.json
//
// sign is for a person who holds the clinician's signed form. It records the
// reviewer, the date and a digest of the content, so a later edit to the file
// is caught at startup. Run it from the repository root.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/ctlplne/healthctl/internal/clinical"
)

const root = "internal/clinical/content"

var reviewBlock = regexp.MustCompile(`(?s)"review"\s*:\s*\{(?:[^"{}]|"(?:[^"\\]|\\.)*")*\}`)

func main() { os.Exit(run(os.Args[1:])) }

func run(args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "usage: contentreview status | inventory | compare PRIOR | affected PRIOR HISTORY | sign -file F -reviewer R -date D | unsign -file F (both require -digest SHA -decision RECORD -history PRIVATE_DIR)")
		return 2
	}
	switch args[0] {
	case "inventory", "compare", "affected":
		if err := inspect(args, os.Stdout); err != nil {
			fmt.Fprintln(os.Stderr, "contentreview:", err)
			return 1
		}
		return 0
	case "status":
		files, err := clinical.ContentFiles()
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		reviewed := 0
		for _, f := range files {
			line := "development"
			if f.Status == "reviewed" {
				line = "reviewed by " + f.Reviewer + " on " + f.ReviewedOn
				reviewed++
			}
			fmt.Printf("%-36s %s  %s\n", f.Path, f.Digest[7:19], line)
		}
		fmt.Printf("%d of %d files reviewed. This lists the content compiled into this build.\n", reviewed, len(files))
		return 0
	case "sign", "unsign":
		flags := flag.NewFlagSet(args[0], flag.ContinueOnError)
		file := flags.String("file", "", "content file, relative to "+root)
		reviewer := flags.String("reviewer", "", "the clinician's name and registration, as on the signed form")
		date := flags.String("date", "", "date of the review, YYYY-MM-DD")
		digest := flags.String("digest", "", "full content digest from the review form")
		evidence := flags.String("decision", "", "private signed scope or withdrawal record")
		history := flags.String("history", "", "private directory for preserving prior decisions")
		if flags.Parse(args[1:]) != nil || flags.NArg() != 0 {
			return 2
		}
		if err := recordDecision(*file, *reviewer, *date, args[0] == "sign", decision{*digest, *evidence, *history}, clinical.Inventory()); err != nil {
			fmt.Fprintln(os.Stderr, "contentreview:", err)
			return 1
		}
		fmt.Println("Recorded. Now bump the content version in internal/clinical and POLICY.md, then run:")
		fmt.Println("  UPDATE_REVIEW_SHEET=1 go test ./internal/clinical/ -run TestReviewSheet")
		return 0
	}
	fmt.Fprintln(os.Stderr, "unknown command", args[0])
	return 2
}

func recordDecision(file, reviewer, date string, sign bool, d decision, inventory clinical.ContentEdition) error {
	if file == "" || strings.Contains(file, "..") || filepath.IsAbs(file) || !strings.HasSuffix(file, ".json") {
		return fmt.Errorf("name a content file such as pathways/fever.json")
	}
	path := filepath.Join(root, filepath.FromSlash(file))
	raw, err := localFile(path, 1<<20)
	if err != nil {
		return err
	}
	review := map[string]string{"status": "development", "reviewer": "", "reviewedOn": ""}
	if sign {
		reviewer = strings.TrimSpace(reviewer)
		if len(strings.Fields(reviewer)) < 2 {
			return fmt.Errorf("give the reviewer's full name and registration, as on the signed form")
		}
		day, err := time.Parse(time.DateOnly, date)
		if err != nil || day.After(time.Now()) {
			return fmt.Errorf("give the date of the review as YYYY-MM-DD, not in the future")
		}
		digest, err := clinical.ContentDigest(raw)
		if err != nil {
			return err
		}
		review = map[string]string{"status": "reviewed", "reviewer": reviewer, "reviewedOn": date, "contentDigest": digest}
	}
	var doc struct{ Review struct{ Status string } }
	if err := json.Unmarshal(raw, &doc); err != nil {
		return err
	}
	if sign && doc.Review.Status != "development" || !sign && doc.Review.Status != "reviewed" {
		return fmt.Errorf("withdraw an existing review before changing its decision")
	}
	evidence, err := d.check(file, raw, inventory)
	if err != nil {
		return err
	}
	if sign {
		review["decisionDigest"] = evidence
	}
	if len(reviewBlock.FindAll(raw, -1)) != 1 {
		return fmt.Errorf("%s: expected exactly one review block", file)
	}
	keys := []string{"status", "reviewer", "reviewedOn", "contentDigest", "decisionDigest"}
	var b strings.Builder
	b.WriteString("\"review\": {")
	first := true
	for _, k := range keys {
		v, ok := review[k]
		if !ok {
			continue
		}
		quoted, _ := json.Marshal(v)
		if !first {
			b.WriteString(",")
		}
		first = false
		fmt.Fprintf(&b, "\n    %q: %s", k, quoted)
	}
	b.WriteString("\n  }")
	out := reviewBlock.ReplaceAllLiteral(raw, []byte(b.String()))
	if err := clinical.CheckReview(out); err != nil {
		return err
	}
	if err := d.preserve(file, evidence, raw, out, inventory.Digest); err != nil {
		return err
	}
	return replaceContent(path, raw, out)
}
