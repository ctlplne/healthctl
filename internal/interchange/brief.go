// Package interchange produces bounded handoffs from the current encounter revision.
package interchange

import (
	"fmt"
	"time"

	"github.com/ctlplne/healthctl/internal/clinical"
	"github.com/ctlplne/healthctl/internal/evidence"
	"github.com/ctlplne/healthctl/internal/evidence/contextual"
)

type Brief struct {
	ReportFirst       bool                         `json:"reportFirst,omitempty"`
	Guidance          *clinical.Guidance           `json:"guidance,omitempty"`
	Agenda            string                       `json:"agenda,omitempty"`
	Changes           []clinical.Answer            `json:"changes,omitempty"`
	Feedback          []clinical.ClinicianFeedback `json:"feedback,omitempty"`
	Format            string                       `json:"format"`
	ID                string                       `json:"id"`
	HistoryRevision   int                          `json:"historyRevision"`
	AssessmentVersion int                          `json:"assessmentVersion"`
	Confirmed         bool                         `json:"confirmed"`
	Concern           string                       `json:"concern"`
	Age               int                          `json:"age"`
	UpdatedAt         time.Time                    `json:"updatedAt"`
	Notice            string                       `json:"notice"`
	PreviewNotice     string                       `json:"previewNotice"`
	ModelGuidance     string                       `json:"modelGuidance"`
	ReviewStatus      string                       `json:"reviewStatus"`
	Demo              bool                         `json:"demo"`
	Warnings          []clinical.Warning           `json:"warnings"`
	Facts             []clinical.Fact              `json:"facts"`
	ReportFindings    []clinical.ReportExtract     `json:"reportFindings"`
	Outstanding       []string                     `json:"outstanding"`
	Contradictions    []clinical.Contradiction     `json:"contradictions"`
	Assessment        *clinical.Assessment         `json:"assessment,omitempty"`
	Outcomes          []clinical.VisitOutcome      `json:"outcomes"`
	Priorities        []string                     `json:"priorities"`
	ScopeReason       string                       `json:"scopeReason"`
	Completeness      *clinical.Completeness       `json:"completeness,omitempty"`
	AnsweredBy        string                       `json:"answeredBy,omitempty"`
}

func FromEncounter(source *clinical.Encounter) Brief {
	e := source.ForDisplay()
	b := Brief{
		ReportFirst: e.ReportFirst, Agenda: e.Agenda, Feedback: e.Feedback, Format: "clinical-history/brief-1", ID: e.ID, HistoryRevision: e.HistoryRevision,
		Confirmed: e.ConfirmedRevision == e.HistoryRevision, Concern: e.Concern, Age: e.Age, UpdatedAt: e.UpdatedAt,
		Notice: e.Notice, PreviewNotice: clinical.PreviewNotice(), ModelGuidance: clinical.ModelGuidance(), ReviewStatus: e.ReviewStatus, Demo: e.Demo, Warnings: e.HandoffWarnings(),
		Facts: []clinical.Fact{}, ReportFindings: []clinical.ReportExtract{},
		Outstanding: e.Outstanding, Contradictions: e.Contradictions, ScopeReason: e.ScopeReason, Completeness: e.Completeness, AnsweredBy: e.AnsweredBy,
		Outcomes: append([]clinical.VisitOutcome{}, e.Outcomes...), Priorities: []string{},
	}
	if c := e.AttributionCheck; c != nil {
		b.Outstanding = append([]string{c.Message}, b.Outstanding...)
	}
	for _, a := range e.Answers {
		if !a.Active || a.SourceOutdated {
			continue
		}
		if a.Detail != nil || a.Kind == "reconciliation" || a.QuestionSource != nil && a.QuestionSource.Key == "return_change" {
			b.Changes = append(b.Changes, a)
		}
	}
	for _, f := range e.Facts {
		if f.Active {
			b.Facts = append(b.Facts, f)
		}
	}
	for _, d := range e.Documents {
		if d.BelongsTo == "self" && d.Priority != "" {
			b.Priorities = append(b.Priorities, d.Priority)
		}
	}
	for _, review := range e.ReportReviews {
		if !review.Active || review.Withdrawn {
			continue
		}
		row := review.Row
		quote := row.Excerpt
		if quote == "" && !row.Manual {
			quote = row.Original
		}
		b.ReportFindings = append(b.ReportFindings, clinical.ReportExtract{FactID: review.FactID, DocumentID: review.DocumentID, RowID: review.RowID, ReviewID: review.ID, Quote: quote, Name: row.Name, Value: row.Value, Units: row.Units, ReferenceRange: row.ReferenceRange, Flag: row.Flag, CollectionDate: row.CollectionDate, IssueDate: row.IssueDate, Subject: row.Subject, Note: row.Note, Locator: row.Locator, Uncertain: row.Uncertain})
	}
	for i := len(e.Assessments) - 1; i >= 0; i-- {
		if e.ScopeReason == "" && e.Assessments[i].HistoryRevision == e.HistoryRevision {
			b.Assessment = &e.Assessments[i]
			b.AssessmentVersion = b.Assessment.Version
			break
		}
	}
	return b
}

// FactsForSearch keeps original wording in the history. Only confirmed
// active concepts are eligible for exact links to published features.
func (b Brief) FactsForSearch() map[string]string {
	matching := map[string]string{}
	if !b.Confirmed || b.ScopeReason != "" {
		return matching
	}
	for _, f := range b.Facts {
		if contextual.CurrentSelfReport(f) {
			matching[f.ID] = f.Concept
		}
	}
	return matching
}

// ComparisonInputs is restricted to a confirmed, in-scope brief. The
// consultation handler also checks authorization and the current revision.
func (b Brief) ComparisonInputs(answers []clinical.Answer) evidence.ChartInputs {
	if !b.Confirmed || b.ScopeReason != "" {
		return evidence.ChartInputs{}
	}
	return contextual.ForComparison(b.Facts, b.Contradictions, answers)
}

func warningState(w clinical.Warning) string {
	if w.Active {
		return "ACTIVE"
	}
	if w.FromDiary {
		return "Earlier diary notice recorded " + w.CreatedAt.UTC().Format(time.RFC3339) + " · " + w.PolicyVersion
	}
	return "Previously shown"
}

// Preserve the message even when an older record lacks policy metadata.
// Never include the private supporting quote in a narrative export.
func warningLine(w clinical.Warning, separator string) string {
	line := warningState(w) + separator + w.Message
	if w.Level == "" {
		line += " | " + w.DisplayKind()
	} else {
		line += " | " + w.Level
	}
	if w.DisplayKind() == "language" {
		line += " | Language assistance needed"
	}
	if !w.FromDiary || w.Active {
		if !w.CreatedAt.IsZero() {
			line += " | " + w.CreatedAt.UTC().Format(time.RFC3339)
		}
		if w.PolicyVersion != "" {
			line += " | " + w.PolicyVersion
		}
	}
	if !w.Active && w.ResolvedRevision > 0 {
		line += fmt.Sprintf(" | Resolved at revision %d", w.ResolvedRevision)
	}
	return line
}
