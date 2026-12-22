package clinical

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io/fs"
	"regexp"
	"slices"
	"strings"
	"sync"
)

// ContentEdition identifies the compiled JSON and its review state. It is
// independent of the software revision and never authorizes deployment.
type ContentEdition struct {
	Schema string        `json:"schema"`
	Policy string        `json:"policy"`
	Scope  string        `json:"scope"`
	Files  []EditionFile `json:"files"`
	Digest string        `json:"digest"`
}

type EditionFile struct {
	Path          string `json:"path"`
	Version       string `json:"version"`
	Population    string `json:"population"`
	Locale        string `json:"locale"`
	Sources       string `json:"sources"`
	Owner         string `json:"owner"`
	Reassessment  string `json:"reassessment"`
	Status        string `json:"status"`
	ReviewedOn    string `json:"reviewedOn,omitempty"`
	ContentDigest string `json:"contentDigest"`
	FileDigest    string `json:"fileDigest"`
}

const editionSchema = "healthctl/clinical-content/1"

func editionEntry(f ContentFile, raw []byte) (EditionFile, error) {
	var meta struct {
		Audience, Version, Population, Locale, Owner, Reassessment, Source string
		Sources                                                            []string
		Pack                                                               struct{ Version string }
	}
	if err := json.Unmarshal(raw, &meta); err != nil {
		return EditionFile{}, err
	}
	row := EditionFile{Path: f.Path, Version: meta.Version, Population: meta.Population, Locale: meta.Locale, Sources: meta.Source,
		Owner: meta.Owner, Reassessment: meta.Reassessment, Status: f.Status, ReviewedOn: f.ReviewedOn, ContentDigest: f.Digest,
		FileDigest: fmt.Sprintf("sha256:%x", sha256.Sum256(raw))}
	if len(meta.Sources) > 0 {
		row.Sources = strings.Join(meta.Sources, " ")
	}
	switch {
	case strings.HasPrefix(f.Path, "pathways/"):
		row.Version = PathwayVersion
		row.Population = map[string]string{"": "Adult histories", "adult": "Adult histories", "child": "Child histories when enabled", "pregnancy": "Pregnancy-related histories when enabled"}[meta.Audience]
		if row.Population == "" {
			return row, fmt.Errorf("unknown audience for %s", f.Path)
		}
	case f.Path == "in-guidance.json":
		row.Version = meta.Pack.Version
		row.Locale = "en-IN"
		row.Population = "India directory users, subject to each publisher's limits"
		row.Sources = "Publisher and URL in each pack.links entry. Links only."
	case f.Path == "calculators.json":
		row.Sources = "Source listed per registry entry. Software exercises only."
	case f.Path == "urgent-signs.json" || f.Path == "questions.json":
		row.Version = PolicyVersion
	}
	if row.Version == "" {
		return row, fmt.Errorf("missing version for %s", f.Path)
	}
	if row.Population == "" {
		row.Population = "Fictional histories across enabled groups"
	}
	if row.Locale == "" {
		row.Locale = "en"
	}
	if row.Owner == "" {
		row.Owner = "Clinical lead, unassigned"
	}
	if row.Sources == "" {
		row.Sources = "Local development material in this file. Independent source verification pending."
	}
	if row.Reassessment == "" {
		row.Reassessment = "Before any use beyond rehearsal and on changes to scope, source, wording or rules."
	}
	return row, nil
}

func (c ContentEdition) fingerprint() string {
	c.Digest = ""
	raw, err := json.Marshal(c)
	if err != nil {
		panic(err)
	}
	return fmt.Sprintf("sha256:%x", sha256.Sum256(raw))
}

var compiledContent = sync.OnceValue(func() ContentEdition {
	files, err := ContentFiles()
	if err != nil {
		panic(err)
	}
	c := ContentEdition{Schema: editionSchema, Policy: PolicyVersion, Scope: "Fictional exercises only. No authorization for care."}
	for _, f := range files {
		raw, err := contentFiles.ReadFile("content/" + f.Path)
		if err != nil {
			panic(err)
		}
		row, err := editionEntry(f, raw)
		if err != nil {
			panic(err)
		}
		c.Files = append(c.Files, row)
	}
	c.Digest = c.fingerprint()
	return c
})

func ContentFingerprint() string { return compiledContent().Digest }

func Inventory() ContentEdition {
	c := compiledContent()
	c.Files = slices.Clone(c.Files)
	return c
}

var inventoryPath = regexp.MustCompile(`^[a-z0-9_./-]+\.json$`)
var fullDigest = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)

func ValidContentFingerprint(s string) bool { return fullDigest.MatchString(s) }

// Validate checks internal consistency for a comparison. Trust in a previous
// release and its inventory must be established separately.
func (c ContentEdition) Validate() error {
	if c.Schema != editionSchema || c.Policy == "" || c.Scope == "" || len(c.Files) == 0 || c.Digest != c.fingerprint() {
		return fmt.Errorf("invalid inventory schema, scope or fingerprint")
	}
	seen := map[string]bool{}
	for _, f := range c.Files {
		if !fs.ValidPath(f.Path) || !inventoryPath.MatchString(f.Path) || seen[f.Path] || f.Version == "" || f.Locale == "" || f.Sources == "" || f.Owner == "" || f.Population == "" || f.Reassessment == "" || !fullDigest.MatchString(f.ContentDigest) || !fullDigest.MatchString(f.FileDigest) {
			return fmt.Errorf("missing, invalid or duplicate inventory entry")
		}
		if f.Status != contentDevelopment && f.Status != contentReviewed || (f.Status == contentReviewed) != (f.ReviewedOn != "") {
			return fmt.Errorf("invalid review state")
		}
		seen[f.Path] = true
	}
	return nil
}

type EditionChange struct {
	Path     string       `json:"path"`
	Reason   string       `json:"reason"`
	Previous *EditionFile `json:"previous,omitempty"`
	Current  *EditionFile `json:"current,omitempty"`
}

// Compare identifies changes relative to the supplied old edition. A
// policy or scope change requires reassessment even of byte-identical files.
func (c ContentEdition) Compare(old ContentEdition) ([]EditionChange, error) {
	if err := c.Validate(); err != nil {
		return nil, err
	}
	if err := old.Validate(); err != nil {
		return nil, err
	}
	byPath := map[string]EditionFile{}
	for _, f := range old.Files {
		byPath[f.Path] = f
	}
	changes := []EditionChange{}
	for _, now := range c.Files {
		then, ok := byPath[now.Path]
		if !ok {
			changes = append(changes, EditionChange{now.Path, "added", nil, &now})
			continue
		}
		delete(byPath, now.Path)
		reason := ""
		switch {
		case then.Status == contentReviewed && now.Status != contentReviewed:
			reason = "review withdrawn"
		case then.ContentDigest != now.ContentDigest:
			reason = "content changed"
		case then.Status != now.Status || then.ReviewedOn != now.ReviewedOn:
			reason = "review changed"
		case then != now:
			reason = "file or scope changed"
		case c.Policy != old.Policy || c.Scope != old.Scope:
			reason = "policy or scope changed"
		default:
			continue
		}
		changes = append(changes, EditionChange{now.Path, reason, &then, &now})
	}
	for _, f := range old.Files {
		if _, ok := byPath[f.Path]; ok {
			changes = append(changes, EditionChange{f.Path, "removed", &f, nil})
		}
	}
	return changes, nil
}
