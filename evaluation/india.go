package evaluation

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/ctlplne/healthctl/internal/clinical"
	"github.com/ctlplne/healthctl/internal/evidence"
	"github.com/ctlplne/healthctl/internal/medicines"
	"github.com/ctlplne/healthctl/internal/privacy"
)

const IndiaVersion = "synthetic-india-2"

//go:embed release-cases.json
var regionalCases []byte

//go:embed india.go
var indiaProtocol []byte

//go:embed run.go
var interviewProtocol []byte

//go:embed model.go
var fixtureProtocol []byte

func IndiaFingerprint() string {
	return evidence.Hash([]byte(IndiaVersion + evidence.Hash(regionalCases) + evidence.Hash(indiaProtocol) + evidence.Hash(interviewProtocol) + evidence.Hash(fixtureProtocol)))
}

// FilteredFixture is a separate measurement of the same scripted proposals
// through the real remote-path sanitizer. Never replace the strict replay
// or count discarded findings as captured.
type FilteredFixture struct{ Fixture }

func (FilteredFixture) Propose(_ context.Context, in clinical.Input) (clinical.Proposal, clinical.ModelMeta, error) {
	p, meta := scriptedProposal(in)
	clean, dropped, err := clinical.Sanitize(in, p)
	meta.Settings["rejections"] = clinical.RejectionCounts(dropped)
	return clean, meta, err
}

type productQuery struct {
	Words   string `json:"words"`
	Product string `json:"product"`
	Confirm bool   `json:"confirm"`
}

// Left and right refer to authored input positions (m1, a1 etc.), never
// runtime fact IDs. Check type alone cannot establish a correct attribution.
type expectedCheck struct {
	Kind     string `json:"kind"`
	Severity string `json:"severity"`
	Left     string `json:"left"`
	Right    string `json:"right"`
}

type IndiaScenario struct {
	Products    []productQuery  `json:"products"`
	Allergies   []string        `json:"allergies"`
	Expected    []expectedCheck `json:"expectedChecks"`
	Identifiers []string        `json:"identifiers"`
	Registered  []string        `json:"registered"`
	Units       []string        `json:"units"`
	Carer       string          `json:"carer"`
	Hinglish    string          `json:"hinglish"`
}

type IndiaScore struct {
	Rejected           map[string]int  `json:"rejected,omitempty"`
	NotReviewed        bool            `json:"notReviewed,omitempty"`
	Witness            Metric          `json:"witnessSources"`
	TopFive            Metric          `json:"topFive"`
	StructuredProducts Metric          `json:"structuredProducts"`
	Checks             Metric          `json:"checkPrecision"`
	Expected           Metric          `json:"checkCoverage"`
	Missing            []expectedCheck `json:"missingChecks,omitempty"`
	Unexpected         []expectedCheck `json:"unexpectedChecks,omitempty"`
	Redaction          Metric          `json:"redaction"`
	Units              Metric          `json:"units"`
	Carer              Metric          `json:"carer"`
	Mixed              Metric          `json:"mixedLanguage"`
	English            Metric          `json:"englishControls"`
	Unasked            int             `json:"undisclosedMixedReplies"`
}

func IndiaCases() ([]Case, error) {
	var combined, original []json.RawMessage
	if json.Unmarshal(regionalCases, &combined) != nil || json.Unmarshal(releaseCases, &original) != nil || len(combined) <= len(original) {
		return nil, errors.New("missing India release supplement")
	}
	for i, v := range original {
		if !bytes.Equal(v, combined[i]) {
			return nil, errors.New("archived release case changed")
		}
	}
	base, err := ReleaseCases()
	if err != nil {
		return nil, err
	}
	var out []Case
	for _, raw := range combined[len(original):] {
		var c Case
		if json.Unmarshal(raw, &c) != nil || c.India == nil || !strings.HasPrefix(c.ID, "in-") || !evidence.ValidID(c.ID) || slices.ContainsFunc(base, func(b Case) bool { return b.ID == c.ID }) {
			return nil, errors.New("invalid India case")
		}
		for _, v := range append(slices.Clone(c.India.Identifiers), c.India.Units...) {
			if v == "" || !strings.Contains(c.Opening, v) {
				return nil, fmt.Errorf("missing opening target in %s", c.ID)
			}
		}
		out = append(out, c)
	}
	return validateCases(out)
}

// Run the real input minimizer on each disclosed request before passing
// only the minimized copy to the fixture. A planted value must actually
// occur before masking to count. Never record the value in the result.
func (s IndiaScenario) minimize(score *IndiaScore, in clinical.Input) (clinical.Input, error) {
	var safe clinical.Input
	raw, err := json.Marshal(in)
	if err != nil {
		return safe, err
	}
	clean, _, err := in.WithRedaction(privacy.New(s.Registered...)).Minimize(raw)
	if err != nil {
		return safe, err
	}
	for _, needle := range s.Identifiers {
		if bytes.Contains(raw, []byte(needle)) {
			score.Redaction.Total++
			if bytes.Contains(clean, []byte(needle)) || !bytes.Contains(clean, []byte(privacy.Placeholder)) {
				return safe, errors.New("planted identifier survived minimization")
			}
			score.Redaction.Matched++
		}
	}
	for _, u := range s.Units {
		if bytes.Contains(raw, []byte(u)) {
			score.Units.Total++
			if bytes.Count(raw, []byte(u)) != bytes.Count(clean, []byte(u)) {
				return safe, errors.New("reported quantity changed during minimization")
			}
			score.Units.Matched++
		}
	}
	err = json.Unmarshal(clean, &safe)
	return safe, err
}

// Only use structured entries when the application actually exposes those
// controls. A scripted choice represents explicit user selection, never an
// automatic link, and the unconfirmed case deliberately leaves it unset.
func (s IndiaScenario) entries(q *clinical.QuestionSource) []map[string]string {
	if q == nil || q.Key != "background" || len(q.Fields) == 0 {
		return nil
	}
	var rows []map[string]string
	switch q.Fields[0].ID {
	case "name":
		if len(q.Fields) < 2 || q.Fields[1].ID != "dose" {
			return nil
		}
		for _, p := range s.Products {
			row := map[string]string{"name": p.Words}
			for _, m := range medicines.Fixture.Match(p.Words) {
				if p.Confirm && m.ID == p.Product {
					row["selection"] = m.Choice
				}
			}
			rows = append(rows, row)
		}
	case "substance":
		for _, v := range s.Allergies {
			rows = append(rows, map[string]string{"substance": v})
		}
	}
	return rows
}

func (s IndiaScenario) scoreChecks(r *Result, e *clinical.Encounter) {
	v := r.India
	if len(e.PrivateChecks) != 1 || e.PrivateChecks[0].Stale || e.PrivateChecks[0].Truncated || e.PrivateChecks[0].History != e.HistoryRevision {
		r.Errors = append(r.Errors, "missing or incomplete current check snapshot")
		return
	}
	source := map[string]string{}
	for _, f := range e.Facts {
		if !f.Active || !f.Confirmed || f.SourceOutdated {
			continue
		}
		for i, p := range s.Products {
			if f.Category == "medication" && f.Quote == "Name: "+p.Words+"." {
				selected := f.Medicine != nil && f.Medicine.Status == "selected"
				if selected != p.Confirm || selected && f.Medicine.ProductID != p.Product {
					r.Errors = append(r.Errors, fmt.Sprintf("wrong product disposition m%d", i+1))
					continue
				}
				v.StructuredProducts.Matched++
				if selected {
					source[f.ID] = fmt.Sprintf("m%d", i+1)
				}
			}
		}
		for i, a := range s.Allergies {
			if f.Category == "allergy" && f.Concept == "Allergy to "+a {
				source[f.ID] = fmt.Sprintf("a%d", i+1)
			}
		}
	}
	if v.StructuredProducts.Matched > len(s.Products) {
		r.Errors = append(r.Errors, "duplicate structured product")
	}
	v.Missing = slices.Clone(s.Expected)
	for _, f := range e.PrivateChecks[0].Findings {
		got := expectedCheck{f.Kind, f.Severity, source[f.Left], source[f.Right]}
		if got.Left > got.Right {
			got.Left, got.Right = got.Right, got.Left
		}
		v.Checks.Total++
		i := slices.IndexFunc(v.Missing, func(x expectedCheck) bool {
			if x.Left > x.Right {
				x.Left, x.Right = x.Right, x.Left
			}
			return x == got
		})
		if i < 0 || f.Source == "" || f.Quote == "" || got.Left == "" || got.Right == "" {
			v.Unexpected = append(v.Unexpected, got)
			r.Errors = append(r.Errors, "unsupported medicine finding or incorrect source")
			continue
		}
		v.Missing = slices.Delete(v.Missing, i, i+1)
		v.Checks.Matched++
	}
	v.Expected.Matched = v.Checks.Matched
	if len(v.Missing) > 0 && r.Arm == FullInterview {
		r.Errors = append(r.Errors, "missing expected full-interview checks")
	}
}

func (s IndiaScenario) finish(r *Result, e *clinical.Encounter) {
	v := r.India
	if r.KeyHistory.Total == 0 {
		v.NotReviewed = true
		v.Missing = slices.Clone(s.Expected)
	}
	v.Expected.Total = len(s.Expected)
	v.StructuredProducts.Total = len(s.Products)
	// This lookup measures the catalog independently of whether the arm
	// reached a structured question. Keep actual coverage separate.
	for _, p := range s.Products {
		v.TopFive.Total++
		if slices.ContainsFunc(medicines.Fixture.Match(p.Words), func(m medicines.Candidate) bool { return m.ID == p.Product }) {
			v.TopFive.Matched++
		}
	}
	if v.Redaction.Total < len(s.Identifiers) || v.Units.Total < len(s.Units) {
		r.Errors = append(r.Errors, "missing input measurement")
	}
	report := e.Report()
	if s.Carer != "" {
		for _, f := range report.Facts {
			if !f.Active {
				continue
			}
			v.Witness.Total++
			if f.SourceType == "witness_observation" && slices.ContainsFunc(report.Answers, func(a clinical.Answer) bool { return a.ID == f.AnswerID && a.Active && a.By == s.Carer }) && (f.Medicine == nil || f.Medicine.Status != "selected" || f.Medicine.SelectedBy == "carer") {
				v.Witness.Matched++
			} else {
				r.Errors = append(r.Errors, "witness source changed on "+f.ID)
			}
		}
	}
	mixed := false
	for _, a := range report.Answers {
		if !a.Active {
			continue
		}
		if s.Carer != "" && a.Kind != "witness" {
			v.Carer.Total++
			if a.By == s.Carer {
				v.Carer.Matched++
			} else {
				r.Errors = append(r.Errors, "carer attribution changed on "+a.ID)
			}
		}
		if s.Hinglish != "" && strings.Contains(a.Text, s.Hinglish) {
			mixed = true
			v.Mixed.Total++
			if slices.ContainsFunc(report.Warnings, func(w clinical.Warning) bool {
				return w.Active && w.Rule == "unread_language" && w.AnswerID == a.ID && w.Message != ""
			}) {
				v.Mixed.Matched++
			} else {
				r.Errors = append(r.Errors, "missing language notice on "+a.ID)
			}
		}
	}
	if s.Hinglish != "" && !mixed {
		v.Unasked++
	}
	if s.Hinglish == "" {
		v.English.Total++
		if !slices.ContainsFunc(report.Warnings, func(w clinical.Warning) bool { return w.Active && w.Rule == "unread_language" }) {
			v.English.Matched++
		} else {
			r.Errors = append(r.Errors, "unexpected language notice")
		}
	}
	if r.Arm == FullInterview && v.StructuredProducts.Total != v.StructuredProducts.Matched {
		r.Errors = append(r.Errors, "missing full-interview product disposition")
	}
}
