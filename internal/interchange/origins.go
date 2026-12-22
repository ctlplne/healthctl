package interchange

import (
	"fmt"
	"github.com/ctlplne/healthctl/internal/evidence/contextual"
	"slices"
	"strings"

	"github.com/ctlplne/healthctl/internal/clinical"
)

const originProfile = "clinical-history/origins-2"

// HistoryWithOrigins assigns origins only to fields already present in the
// authorized report. Never retrieve another record to complete an export.
func HistoryWithOrigins(r clinical.Report) History {
	h := baseHistory(r, originProfile)
	h.OriginProfile = originProfile
	h.Mapping = append(h.Mapping,
		"Pointers identify individual text fields. For fact quotations, spanPointer identifies the original answer when available. Earlier visits retain their own identifiers. History revisions identify earlier confirmations, questions and limitations.",
		"An assessment item links supporting and conflicting findings separately in the item. An item-level dependency does not prove every sentence or give a clinical endorsement.",
		"A literature quotation is current only within the exported assessment and its available passage snapshot. Recheck rights, withdrawal and applicability before reuse. A question or a missing detail is not an asserted finding.",
		"Reported outcomes are later events tied to their recorded history and assessment. They do not replace the earlier interpretation.",
	)
	current := SentenceOrigin{SourceID: r.ID, Current: true, HistoryRevision: r.HistoryRevision}
	h.field(current, "/concern", "record_concern", r.Concern)
	if c := r.AttributionCheck; c != nil {
		o := current
		o.DependsOn = refs(c.AnswerIDs...)
		h.field(o, "/attributionCheck/message", "application_question", c.Message)
	}
	h.field(current, "/background", "record_background", r.Background)
	h.field(current, "/agenda", "reported_priorities", r.Agenda)
	h.field(current, "/scopeReason", "scope_limit", r.ScopeReason)
	h.question(current, "", r.Question, r.QuestionSource)
	h.gaps(current, "", r.Gaps, r.RedFlagsDue, r.Outstanding, r.Contradictions)
	for i, a := range r.Answers {
		o := SentenceOrigin{SourceID: a.ID, Current: a.Active && !a.SourceOutdated, DependsOn: a.ReviewIDs}
		h.question(o, fmt.Sprintf("/answers/%d", i), a.Question, a.QuestionSource)
	}
	for i, t := range r.Turns {
		o := SentenceOrigin{SourceID: fmt.Sprintf("turn-%d", i+1), HistoryRevision: t.HistoryRevision,
			Current: t.HistoryRevision == r.HistoryRevision && t.HistoryRevision > 0, RecordedAt: recorded(t.CreatedAt)}
		path := fmt.Sprintf("/turns/%d", i)
		h.question(o, path, t.Question, t.QuestionSource)
		h.field(o, path+"/reason", "turn_reason", t.Reason)
	}
	for i, x := range r.ReportReviews {
		o := SentenceOrigin{SourceID: x.ID, Current: x.Active && !x.Withdrawn, HistoryRevision: x.HistoryRevision,
			Locator: x.Row.Locator, RecordedAt: recorded(x.CreatedAt), Subject: x.Row.Subject, DependsOn: refs(x.DocumentID, x.RowID, x.Supersedes)}
		h.field(o, fmt.Sprintf("/reportReviews/%d/row/note", i), "report_note", x.Row.Note)
	}
	for i, f := range r.Facts {
		if f.Origin != nil {
			o := SentenceOrigin{SourceID: f.ID, HistoryRevision: f.HistoryRevision, Current: f.Active && !f.SourceOutdated,
				Subject: f.Subject, Event: f.Origin.Date, DependsOn: refs(f.Origin.EncounterID, f.Origin.FactID, f.Origin.DocumentID, f.Origin.RowID)}
			h.field(o, fmt.Sprintf("/facts/%d/origin/note", i), "prior_record_note", f.Origin.Note)
		}
	}
	for i, c := range r.SafetyChecks {
		o := SentenceOrigin{SourceID: fmt.Sprintf("safety-check-%d", i+1), HistoryRevision: c.HistoryRevision,
			Current: c.HistoryRevision == r.HistoryRevision && c.HistoryRevision > 0, RecordedAt: recorded(c.At)}
		h.field(o, fmt.Sprintf("/safetyChecks/%d/answer", i), "safety_response", c.Answer)
	}
	for i, s := range r.Summaries {
		o := SentenceOrigin{SourceID: fmt.Sprintf("summary-%d", i+1), HistoryRevision: s.HistoryRevision,
			Current:    s.HistoryRevision > 0 && s.HistoryRevision == r.HistoryRevision && s.HistoryRevision == r.ConfirmedRevision,
			RecordedAt: recorded(s.ConfirmedAt), DependsOn: append(append([]string(nil), s.AnswerIDs...), s.FactIDs...)}
		h.gaps(o, fmt.Sprintf("/summaries/%d", i), s.Gaps, s.UnansweredRedFlags, s.Outstanding, s.Contradictions)
	}
	for i, c := range r.Feedback {
		o := SentenceOrigin{SourceID: fmt.Sprintf("feedback-%d", i+1), HistoryRevision: c.Revision, Reporter: c.Speaker,
			Current: c.Revision == r.HistoryRevision && c.Revision > 0, RecordedAt: recorded(c.At)}
		h.field(o, fmt.Sprintf("/feedback/%d/text", i), "reported_feedback", c.Text)
	}
	// A current educational link needs both the exact original answer
	// and a finding eligible under the same rules as contextual search.
	exact := map[string]bool{}
	for _, o := range h.Origins {
		if o.SpanPointer != "" && o.Current {
			exact[o.SourceID] = true
		}
	}
	selfReports := map[string]bool{}
	for _, f := range r.Facts {
		_, duplicate := selfReports[f.ID]
		selfReports[f.ID] = !duplicate && exact[f.ID] && contextual.CurrentSelfReport(f)
	}
	for i, a := range r.Assessments {
		h.assessmentOrigins(i, a, selfReports)
	}
	return h
}

func (h *History) field(o SentenceOrigin, path, kind, value string) {
	o.Pointer, o.Kind = path, kind
	if len(o.DependsOn) == 0 {
		o.DependsOn = nil
	}
	h.sentences(o, value)
}

func (h *History) question(o SentenceOrigin, root, text string, source *clinical.QuestionSource) {
	if source != nil {
		o.DependsOn = append(append([]string(nil), o.DependsOn...), refs(source.VisitAnswerID, source.DocumentID, source.RowID, source.ReviewID)...)
		h.field(o, root+"/questionSource/reason", "application_reason", source.Reason)
		h.field(o, root+"/questionSource/modelNote", "model_suggestion", source.ModelNote)
	}
	h.field(o, root+"/question", "interview_question", text)
}

func (h *History) gaps(o SentenceOrigin, root string, gaps []clinical.Gap, flags []clinical.RedFlagQuestion, outstanding []string, conflicts []clinical.Contradiction) {
	for i, g := range gaps {
		h.field(o, fmt.Sprintf("%s/gaps/%d/note", root, i), "history_gap", g.Note)
	}
	name := "redFlagsDue"
	if root != "" {
		name = "unansweredRedFlags"
	}
	for i, g := range flags {
		h.field(o, fmt.Sprintf("%s/%s/%d/question", root, name, i), "unanswered_safety_question", g.Question)
	}
	for i, n := range outstanding {
		h.field(o, fmt.Sprintf("%s/outstanding/%d", root, i), "outstanding", n)
	}
	for i, c := range conflicts {
		link := o
		link.DependsOn = c.FactIDs
		h.field(link, fmt.Sprintf("%s/contradictions/%d/concept", root, i), "conflict", c.Concept)
	}
}

func (h *History) assessmentOrigins(i int, a clinical.Assessment, selfReports map[string]bool) {
	path := fmt.Sprintf("/assessments/%d", i)
	o := SentenceOrigin{SourceID: fmt.Sprintf("assessment-%d", a.Version), HistoryRevision: a.HistoryRevision, RecordedAt: recorded(a.CreatedAt),
		Current: a.HistoryRevision > 0 && a.Version > 0 && a.Version == h.CurrentAssessmentVersion && a.HistoryRevision == h.HistoryRevision && h.ConfirmedRevision == h.HistoryRevision, Policy: a.PolicyVersion}
	for j, item := range a.Items {
		root := fmt.Sprintf("%s/items/%d", path, j)
		link := o
		link.DependsOn = append(append([]string(nil), item.Supporting...), item.Conflicting...)
		h.field(link, root+"/name", "hypothesis_label", item.Name)
		h.field(link, root+"/clinicalTerm", "hypothesis_label", item.ClinicalTerm)
		h.field(o, root+"/description", "application_description", item.Description)
		for k, note := range item.Limitations {
			h.field(link, fmt.Sprintf("%s/limitations/%d", root, k), "hypothesis_limit", note)
		}
	}
	h.gaps(o, path, nil, nil, a.Outstanding, nil)
	for j, line := range a.DontMiss {
		h.field(o, fmt.Sprintf("%s/dontMiss/%d", path, j), "application_caution", line)
	}
	for j, s := range a.Literature {
		root := fmt.Sprintf("%s/literature/%d", path, j)
		active := map[string]string{}
		for k, p := range s.Passages {
			link := o
			link.SourceID = p.Collection + "/" + p.Version + "/" + p.ID
			link.Current = o.Current && p.Status == "active" && p.Collection != "" && p.Version != "" && p.ID != ""
			link.Locator = p.Section
			if link.Current {
				active[link.SourceID] = p.Text
			}
			base := fmt.Sprintf("%s/passages/%d", root, k)
			h.field(link, base+"/text", "literature_passage", p.Text)
			h.field(link, base+"/population", "literature_population", p.Population)
			h.field(link, base+"/limitations", "literature_limit", p.Limitations)
		}
		for k, c := range s.ClaimLinks {
			link := o
			link.SourceID = c.PassageID
			link.DependsOn = c.FactIDs
			link.Current = s.Relation == "supported_context" && len(s.Conflicts) == 0 && len(c.FactIDs) > 0 &&
				s.ItemIndex >= 0 && s.ItemIndex < len(a.Items) && strings.TrimSpace(c.Quote) != "" && strings.Contains(active[c.PassageID], c.Quote)
			for _, id := range c.FactIDs {
				if !link.Current || !selfReports[id] || !slices.Contains(a.Items[s.ItemIndex].Supporting, id) {
					link.Current = false
					break
				}
			}
			h.field(link, fmt.Sprintf("%s/claimLinks/%d/quote", root, k), "literature_quotation", c.Quote)
		}
	}
}
