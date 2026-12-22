package clinical

import (
	"strings"
	"unicode"
)

// ComparisonReviews excludes narrative, original uploads, borrowed rows,
// uncertain readings and anything that no longer belongs to this revision.
// Distinct printed labels remain separate unless alias review is available.
func (e *Encounter) ComparisonReviews() []ReportReview {
	if e.HistoryRevision == 0 || e.ConfirmedRevision != e.HistoryRevision {
		return nil
	}
	var out []ReportReview
	for _, v := range e.ReportReviews {
		d := e.document(v.DocumentID)
		if !v.Active || v.Withdrawn || v.Row.Uncertain || v.Row.Subject != "self" || v.Row.Name == "" || v.Row.Value == "" || d == nil || d.BelongsTo != "self" || d.PriorEncounter != "" {
			continue
		}
		for _, f := range e.Facts {
			if f.ID == v.FactID && f.ReviewID == v.ID && f.Active && f.Confirmed && !f.SourceOutdated && f.Subject == "self" {
				v.ApprovedFor = nil
				v.Row.Original = ""
				v.Row.Excerpt = ""
				v.Row.Note = ""
				out = append(out, v)
				break
			}
		}
	}
	return out
}

type aliasFile struct {
	Version string        `json:"version"`
	Review  contentReview `json:"review"`
	Rights  string        `json:"rights"`
	Groups  []struct {
		Label   string   `json:"label"`
		Aliases []string `json:"aliases"`
	} `json:"groups"`
}

var reportAliases = func() aliasFile {
	var f aliasFile
	readContentFile("report-aliases.json", &f)
	if !f.valid() {
		contentFail("report-aliases.json", "invalid report aliases")
	}
	return f
}()

func (f aliasFile) valid() bool {
	if f.Version == "" || f.Rights == "" || len(f.Groups) == 0 {
		return false
	}
	seen := map[string]bool{}
	for _, g := range f.Groups {
		if len(g.Aliases) == 0 {
			return false
		}
		for _, label := range append([]string{g.Label}, g.Aliases...) {
			if label == "" || len(label) > 100 || label != strings.TrimSpace(label) || seen[label] || strings.IndexFunc(label, unicode.IsControl) >= 0 {
				return false
			}
			seen[label] = true
		}
	}
	return true
}

// CheckReview rejects missing and mismatched digests at startup. Only
// reviewed content can affect comparison. Never infer unit equivalence.
func ComparisonAliases() map[string]string {
	if reportAliases.Review.Status != contentReviewed {
		return nil
	}
	out := map[string]string{}
	for _, group := range reportAliases.Groups {
		for _, name := range group.Aliases {
			out[name] = group.Label
		}
	}
	return out
}
