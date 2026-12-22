package interchange

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"time"

	"github.com/ctlplne/healthctl/internal/clinical"
)

const History2 = "clinical-history/2"

type History struct {
	clinical.Report
	OriginProfile string           `json:"originProfile,omitempty"`
	Origins       []SentenceOrigin `json:"sentenceOrigins"`
	Mapping       []string         `json:"mappingNotes"`
}

// Pointer identifies the actual field in the exported object. Ranges are byte
// offsets into an original field, never into a normalized or translated value.
type SentenceOrigin struct {
	Pointer         string     `json:"pointer"`
	SpanPointer     string     `json:"spanPointer,omitempty"`
	Kind            string     `json:"kind"`
	SourceID        string     `json:"sourceId"`
	Reporter        string     `json:"reporter,omitempty"`
	Subject         string     `json:"subject,omitempty"`
	RecordedAt      *time.Time `json:"recordedAt,omitempty"`
	Event           string     `json:"event,omitempty"`
	HistoryRevision int        `json:"historyRevision,omitempty"`
	Current         bool       `json:"current"`
	DependsOn       []string   `json:"dependsOn,omitempty"`
	Start           int        `json:"startByte"`
	End             int        `json:"endByte"`
	Locator         string     `json:"locator,omitempty"`
	Policy          string     `json:"policy,omitempty"`
}

func recorded(t time.Time) *time.Time {
	if t.IsZero() {
		return nil
	}
	return &t
}

func (h *History) sentences(o SentenceOrigin, text string) {
	// Keep abbreviations, decimals and joined punctuation in the same span.
	start := -1
	for i, r := range text {
		if start < 0 {
			if strings.ContainsRune(" \t\n\r", r) {
				continue
			}
			start = i
		}
		if r == '\n' || (strings.ContainsRune(".!?", r) && (i+1 == len(text) || strings.ContainsAny(text[i+1:i+2], " \n\t\r"))) {
			o.Start, o.End = start, i+1
			if r == '\n' {
				o.End--
			}
			h.Origins = append(h.Origins, o)
			start = -1
		}
	}
	if start >= 0 {
		o.Start, o.End = start, len(text)
		h.Origins = append(h.Origins, o)
	}
}

// baseHistory must retain the mapping used by the original unprofiled
// version 2 files. Validate those exactly before returning them to a reader.
func baseHistory(r clinical.Report, profile string) History {
	r.ExportVersion = History2
	h := History{Report: r, Origins: []SentenceOrigin{}, Mapping: []string{
		"Version 1 report fields are retained. Pointers address fields in this file. Ranges use UTF-8 bytes, end exclusive.",
		"Fact ranges refer to the linked original answer. A zero-length range means no exact span was established. Report entries use their document and row locator.",
		"Current indicates an active source or current revision. Confirmation, authorship and clinical review are separate fields. Missing dates and reporters remain unknown.",
	}}
	for i, w := range r.Warnings {
		h.sentences(SentenceOrigin{Pointer: fmt.Sprintf("/warnings/%d/message", i), Kind: "application_warning", SourceID: w.ID, Policy: w.PolicyVersion, Current: w.Active, RecordedAt: recorded(w.CreatedAt), DependsOn: refs(w.AnswerID, w.FactID, w.DocumentID, w.RowID)}, w.Message)
	}
	answers := map[string]clinical.Answer{}
	positions := make(map[string]string)
	duplicates := make(map[string]bool)
	for i, a := range r.Answers {
		if _, ok := answers[a.ID]; ok {
			duplicates[a.ID] = true
		}
		answers[a.ID] = a
		positions[a.ID] = fmt.Sprintf("/answers/%d/text", i)
		by := a.By
		if a.Detail != nil && a.Detail.Speaker != "" {
			by = a.Detail.Speaker
		}
		h.sentences(SentenceOrigin{Pointer: fmt.Sprintf("/answers/%d/text", i), Kind: "quotation", SourceID: a.ID, Reporter: by, Current: a.Active && !a.SourceOutdated, RecordedAt: recorded(a.CreatedAt), Event: a.EventDate, DependsOn: refs(a.Supersedes)}, a.Text)
	}
	reviews := map[string]clinical.ReportReview{}
	for i, v := range r.ReportReviews {
		reviews[v.ID] = v
		h.sentences(SentenceOrigin{Pointer: fmt.Sprintf("/reportReviews/%d/row/original", i), Kind: "report", SourceID: v.ID, Current: v.Active && !v.Withdrawn, HistoryRevision: v.HistoryRevision, RecordedAt: recorded(v.CreatedAt), Event: v.Row.CollectionDate, Subject: v.Row.Subject, DependsOn: refs(v.DocumentID, v.RowID, v.Supersedes), Locator: v.Row.Locator}, v.Row.Original)
	}
	for i, f := range r.Facts {
		o := SentenceOrigin{Pointer: fmt.Sprintf("/facts/%d/quote", i), Kind: f.SourceType, SourceID: f.ID, HistoryRevision: f.HistoryRevision, Subject: f.Subject, Current: f.Active && !f.SourceOutdated, Event: f.TimeContext, DependsOn: refs(f.AnswerID, f.DocumentID, f.RowID, f.ReviewID, f.Supersedes)}
		if profile == originProfile && f.Origin != nil {
			// A reconciled finding can carry an old review ID and byte
			// offsets. Never resolve them in this encounter's namespace.
			o.DependsOn = refs(f.Origin.EncounterID, f.Origin.FactID, f.Origin.DocumentID, f.Origin.RowID, f.Supersedes)
			o.Current = o.Current && f.Origin.EncounterID != "" && f.Origin.FactID != ""
			h.Origins = append(h.Origins, o)
			continue
		}
		if a, ok := answers[f.AnswerID]; ok {
			o.Reporter = a.By
			if a.Detail != nil && a.Detail.Speaker != "" {
				o.Reporter = a.Detail.Speaker
			}
			o.RecordedAt = recorded(a.CreatedAt)
			o.Current = o.Current && a.Active && !a.SourceOutdated
			if f.StartByte >= 0 && f.EndByte > f.StartByte && f.EndByte <= len(a.Text) && a.Text[f.StartByte:f.EndByte] == f.Quote {
				o.Start, o.End = f.StartByte, f.EndByte
			}
		}
		if v, ok := reviews[f.ReviewID]; ok {
			o.Locator = v.Row.Locator
			o.RecordedAt = recorded(v.CreatedAt)
			o.Current = o.Current && v.Active && !v.Withdrawn
		}
		if profile == originProfile {
			switch {
			case f.AnswerID != "" && f.ReviewID == "" && !duplicates[f.AnswerID] && o.End > o.Start:
				o.SpanPointer = positions[f.AnswerID]
			case f.AnswerID == "" && f.ReviewID != "":
				v, ok := reviews[f.ReviewID]
				o.Current = o.Current && ok && v.FactID == f.ID && v.DocumentID == f.DocumentID && v.RowID == f.RowID
			default:
				o.Start, o.End, o.Current = 0, 0, false
			}
		}
		if o.Kind == "" {
			o.Kind = "unspecified"
		}
		h.Origins = append(h.Origins, o)
	}
	for i, a := range r.Assessments {
		o := SentenceOrigin{Kind: "hypothesis", SourceID: fmt.Sprintf("assessment-%d", a.Version), HistoryRevision: a.HistoryRevision, RecordedAt: recorded(a.CreatedAt), Policy: a.PolicyVersion, Current: a.Version == r.CurrentAssessmentVersion && a.HistoryRevision == r.HistoryRevision && r.HistoryRevision == r.ConfirmedRevision}
		if profile == originProfile {
			o.Current = o.Current && a.Version > 0 && a.HistoryRevision > 0
		}
		for j, x := range a.Items {
			o.DependsOn = append(append([]string(nil), x.Supporting...), x.Conflicting...)
			o.Pointer = fmt.Sprintf("/assessments/%d/items/%d/explanation", i, j)
			h.sentences(o, x.Explanation)
		}
	}
	for i, x := range r.Outcomes {
		o := SentenceOrigin{Pointer: fmt.Sprintf("/outcomes/%d/text", i), SourceID: x.ID, Kind: "reported_outcome", Event: x.Date, Reporter: x.Source, Current: true, DependsOn: refs(x.DocumentID, x.RowID), Locator: x.Locator}
		if profile == originProfile {
			o.HistoryRevision, o.RecordedAt = x.HistoryRevision, recorded(x.CreatedAt)
			if x.AssessmentVersion > 0 {
				o.DependsOn = append(o.DependsOn, fmt.Sprintf("assessment-%d", x.AssessmentVersion))
			}
		}
		h.sentences(o, x.Text)
	}
	return h
}
func refs(values ...string) []string {
	var ids []string
	for _, id := range values {
		if id != "" {
			ids = append(ids, id)
		}
	}
	return ids
}

// ReadHistory is a local reader, never an authorization to import or merge.
func ReadHistory(raw []byte) (History, error) {
	var h History
	if json.Unmarshal(raw, &h) != nil || h.ID == "" || h.HistoryRevision < 1 {
		return History{}, errors.New("invalid history")
	}
	switch h.ExportVersion {
	case "clinical-history/1":
		if h.OriginProfile != "" || h.Origins != nil || h.Mapping != nil {
			return History{}, errors.New("unexpected version 2 fields in legacy history")
		}
		return HistoryWithOrigins(h.Report), nil
	case History2:
		var expected History
		switch h.OriginProfile {
		case "":
			expected = baseHistory(h.Report, "")
		case originProfile:
			expected = HistoryWithOrigins(h.Report)
		default:
			return History{}, errors.New("unsupported origin profile")
		}
		if !reflect.DeepEqual(h.Origins, expected.Origins) || !reflect.DeepEqual(h.Mapping, expected.Mapping) {
			return History{}, errors.New("inconsistent history origins")
		}
		return expected, nil
	}
	return History{}, errors.New("unsupported history format")
}
