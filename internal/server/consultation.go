package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/ctlplne/healthctl/internal/clinical"
	"github.com/ctlplne/healthctl/internal/interchange"
	"github.com/ctlplne/healthctl/internal/store"
)

type sourceLine struct {
	Text   string `json:"text"`
	Origin string `json:"origin"`
	Ref    string `json:"ref"`
}
type visitDocument struct {
	LabRevision         int          `json:"labRevision"`
	MeasurementRevision int          `json:"measurementRevision"`
	ID                  string       `json:"id"`
	Previous            string       `json:"previous,omitempty"`
	Kind                string       `json:"kind"`
	Template            string       `json:"template"`
	Author              string       `json:"author"`
	Created             time.Time    `json:"created"`
	Revision            int          `json:"revision"`
	History             int          `json:"history"`
	Simulation          bool         `json:"simulation"`
	Approved            bool         `json:"approved"`
	Outdated            bool         `json:"outdated"`
	Note                string       `json:"note"`
	Lines               []sourceLine `json:"lines"`
}

func (s *Server) consultationRoutes(m *http.ServeMux) {
	s.route(m, "GET /api/encounters/{id}/answer-check", true, s.answerCheck)
	s.route(m, "POST /api/encounters/{id}/answer-check", true, func(w http.ResponseWriter, r *http.Request, owner int) error {
		if callerOf(r.Context()).Role == rolePatient {
			return s.answerCheck(w, r, owner)
		}
		return s.sensitive(s.answerCheck)(w, r, owner)
	})
	s.route(m, "POST /api/encounters/{id}/research", true, s.research)
	s.route(m, "GET /api/encounters/{id}/medicine-checks", true, s.medicineChecks)
	s.route(m, "POST /api/encounters/{id}/document-output", true, s.sensitive(s.drafts))
	s.route(m, "GET /api/encounters/{id}/drafts", true, s.drafts)
	s.route(m, "POST /api/encounters/{id}/drafts", true, s.sensitive(s.drafts))
}

// A search never interpolates free-form chart text into the question. The
// chart contributes confirmed feature matches and a separately sourced gap list.
func (s *Server) research(w http.ResponseWriter, r *http.Request, owner int) error {
	var in struct {
		Query    string
		Revision int
	}
	if err := decode(w, r, &in); err != nil {
		return err
	}
	if strings.TrimSpace(in.Query) == "" || len(in.Query) > 512 {
		return bad("Enter a short question.")
	}
	e, err := s.Store.Get(r.Context(), owner, r.PathValue("id"))
	if err != nil {
		return err
	}
	if e.ScopeReason != "" {
		return problem{409, "This is a history-only record. Open the saved history or use standalone evidence search."}
	}
	if in.Revision != e.Revision || e.ConfirmedRevision != e.HistoryRevision || e.ConfirmedRevision == 0 {
		return store.ErrConflict
	}
	cat, err := s.referenceLibrary(r).Catalog(r.Context(), owner)
	if err != nil {
		return err
	}
	b := interchange.FromEncounter(e)
	mask, err := s.encounterMask(r.Context(), owner, e.ID)
	if err != nil {
		return err
	}
	in.Query, _ = mask.Text(in.Query)
	found := cat.CompareHistory(in.Query, e.Age, b.ComparisonInputs(e.Answers))
	emit(w, 200, object{"revision": e.Revision, "simulation": e.Demo, "evidence": found, "missing": b.Outstanding, "warnings": b.Warnings})
	return nil
}

// Old documents remain readable, but a carer's account requires the
// template that names the reporter before the visit narrative.
func documentTemplate(e *clinical.Encounter, kind string) string {
	if e.AnsweredBy != "" && kind != "summary" {
		return "development-3"
	}
	return "development-2"
}

func (d visitDocument) currentTemplate(e *clinical.Encounter) bool {
	return d.Template == documentTemplate(e, d.Kind)
}

func documentLines(e *clinical.Encounter, kind, note string) []sourceLine {
	b := interchange.FromEncounter(e)
	lines := []sourceLine{{clinical.PreviewNotice(), "app", clinical.NoticeVersion}, {clinical.Notice, "app", clinical.NoticeVersion}, {clinical.ModelGuidance(), "app", "model guidance"}}
	if e.Demo {
		lines = append(lines, sourceLine{"Fictional exercise only", "app", "simulation"})
	}
	for _, w := range b.Warnings {
		state := "Earlier warning"
		if w.Active {
			state = "Active warning"
		} else if w.FromDiary {
			state = "Earlier diary notice"
			if kind != "summary" {
				state += " recorded " + w.CreatedAt.UTC().Format(time.RFC3339)
			}
		}
		lines = append(lines, sourceLine{state + " · " + w.Message, "warning", w.ID})
	}
	if kind == "summary" {
		lines = append(lines, sourceLine{"Identifiers are omitted from the template. This does not guarantee anonymity.", "app", "summary-2"})
		// Minimize by construction. Free text can identify someone even after
		// pattern redaction. Do not copy the narrative or the author's note here.
		lines = append(lines, sourceLine{fmt.Sprintf("Age band %d–%d. %d recorded findings. %d outstanding questions.", e.Age/10*10, e.Age/10*10+9, len(b.Facts), len(b.Outstanding)), "app", "summary-2"})
		return lines
	}
	heading := map[string]string{
		"history":  "Consultation history based on the confirmed account. Verify each source before clinical use.",
		"handout":  "Your visit notes. Check your words below and take your questions to the visit.",
		"referral": "Referral for professional review. Please verify the reported history and open questions.",
	}[kind]
	lines = append(lines, sourceLine{heading, "app", kind + "-2"})
	if b.AnsweredBy != "" {
		lines = append(lines, sourceLine{"Account supplied by the person’s " + b.AnsweredBy + ".", "intake", "answeredBy"})
	}
	if note != "" {
		for _, part := range strings.Split(note, "\n") {
			if line := strings.TrimSpace(part); line != "" {
				lines = append(lines, sourceLine{line, "clinician", "author"})
			}
		}
	}
	for _, a := range e.Answers {
		if a.Kind == "concern" && a.Active && !a.SourceOutdated {
			lines = append(lines, sourceLine{"Reason for visit · " + a.Text, "answer", a.ID})
		}
	}
	if kind == "history" {
		for _, a := range e.Answers {
			if a.Active && !a.SourceOutdated && a.Kind == "reply" && len(a.Entries) == 0 && len(a.ReviewIDs) == 0 {
				lines = append(lines, sourceLine{a.Question + " · “" + a.Text + "”", "answer", a.ID})
			}
		}
	}
	for _, f := range b.Facts {
		if f.SourceOutdated || !f.Confirmed || f.DocumentID != "" {
			continue
		}
		detail := f.Subject + " · " + strings.ReplaceAll(f.Status, "_", " ")
		if kind == "handout" {
			detail = "Your account"
			if b.AnsweredBy != "" {
				detail = "Reported on your behalf"
			}
			if f.Subject != "self" {
				detail = "About someone else"
			}
		}
		lines = append(lines, sourceLine{detail + " · “" + f.Quote + "”", "fact", f.ID})
		if f.Medicine != nil {
			lines = append(lines, sourceLine{f.Medicine.Description, "dictionary", f.ID + "/" + f.Medicine.Version})
		}
	}
	for _, row := range b.ReportFindings {
		lines = append(lines, sourceLine{row.Quote, "report", row.DocumentID + "/" + row.RowID})
	}
	for _, gap := range b.Outstanding {
		prefix := "Still to clarify"
		if kind == "handout" {
			prefix = "Ask about this at your visit"
		}
		lines = append(lines, sourceLine{prefix + " · " + gap, "history", "open questions"})
	}
	return lines
}

func (s *Server) drafts(w http.ResponseWriter, r *http.Request, owner int) error {
	ctx := r.Context()
	c := callerOf(ctx)
	if c.Role != roleClinician {
		return errForbidden
	}
	e, err := s.Store.Get(ctx, owner, r.PathValue("id"))
	if err != nil {
		return err
	}
	visit, _, err := s.Store.VisitForEncounter(ctx, owner, e.ID)
	if err != nil {
		return err
	}
	observations, err := s.Store.Measurements(ctx, owner, c.Account, visit)
	if err != nil {
		return err
	}
	var labs int
	if err = s.Store.DB.QueryRowContext(ctx, "SELECT lab_revision FROM visits WHERE id=$1 AND clinician_id=$2 AND owner_id=$3", visit, c.Account, owner).Scan(&labs); err != nil {
		return err
	}
	scope := store.DocumentScope{
		Owner: owner, Author: c.Account, Revision: e.Revision, Measurements: len(observations), Labs: labs,
		Encounter: e.ID, Actor: c.actor(), Directory: s.Identity != nil,
	}
	records, err := s.Store.DocumentsBy(ctx, owner, c.Account, e.ID)
	if err != nil {
		return err
	}
	docs := []visitDocument{}
	for _, raw := range records {
		var d visitDocument
		if err = json.Unmarshal(raw, &d); err != nil {
			return err
		}
		d.Outdated = e.ScopeReason != "" || !d.currentTemplate(e) || d.LabRevision != labs || d.MeasurementRevision != len(observations) || e.Revision != d.Revision || e.ConfirmedRevision != d.History
		docs = append(docs, d)
	}
	if r.Pattern == "POST /api/encounters/{id}/document-output" {
		var out struct{ ID, Action string }
		if err := decode(w, r, &out); err != nil {
			return err
		}
		if out.Action != "print" && out.Action != "copy" {
			return bad("Choose print or copy.")
		}
		for _, d := range docs {
			if d.ID == out.ID && d.Approved && !d.Outdated {
				if err = s.Store.AuthorizeDocumentOutput(ctx, scope, d.ID, out.Action); err != nil {
					return err
				}
				emit(w, 200, d)
				return nil
			}
		}
		return store.ErrConflict
	}
	if r.Method == "GET" {
		emit(w, 200, object{"documents": docs, "revision": e.Revision, "measurementRevision": len(observations), "labRevision": labs})
		return nil
	}
	var in struct {
		Kind, Note, Previous, RequestID string
		Revision                        int
		Approve                         bool
	}
	if err = decode(w, r, &in); err != nil {
		return err
	}
	if e.ScopeReason != "" {
		return problem{409, "This is a history-only record. Open the saved history or use standalone evidence search."}
	}
	if in.Revision != e.Revision || e.ConfirmedRevision != e.HistoryRevision || e.ConfirmedRevision == 0 {
		return store.ErrConflict
	}
	if !requestID.MatchString(in.RequestID) || len(in.Note) > 4000 {
		return bad("Use a valid submission ID and a shorter note.")
	}
	switch in.Kind {
	case "referral", "history", "handout":
	case "summary":
		if in.Note != "" {
			return bad("Keep free text out of a minimized summary.")
		}
	default:
		return bad("Select a document template.")
	}
	// A retry after a lost response returns the exact immutable version
	// once. Never treat changed wording or a superseded version as a retry.
	for _, prior := range docs {
		if prior.ID != in.RequestID {
			continue
		}
		if prior.Outdated || prior.Kind != in.Kind || prior.Note != in.Note || prior.Previous != in.Previous ||
			prior.Approved != in.Approve || prior.Revision != in.Revision {
			return store.ErrConflict
		}
		for _, next := range docs {
			if next.Previous == prior.ID {
				return store.ErrConflict
			}
		}
		if err = s.audit(ctx, c, "access document_replay "+prior.ID, e.ID, ""); err != nil {
			return err
		}
		emit(w, 200, prior)
		return nil
	}
	d := visitDocument{ID: in.RequestID, Previous: in.Previous, Kind: in.Kind, Template: documentTemplate(e, in.Kind), LabRevision: labs, MeasurementRevision: len(observations), Author: c.actor(), Created: time.Now().UTC(), Revision: e.Revision, History: e.HistoryRevision, Simulation: e.Demo, Note: in.Note}
	event := "draft_created"
	if in.Previous != "" || in.Approve {
		var prior *visitDocument
		for i := range docs {
			if docs[i].ID == in.Previous {
				prior = &docs[i]
			}
			if docs[i].Previous == in.Previous {
				return store.ErrConflict
			}
		}
		if prior == nil || prior.Kind != in.Kind || prior.Outdated || prior.Approved {
			return store.ErrConflict
		}
		event = "draft_edited"
		if in.Approve {
			if prior.Note != in.Note {
				return bad("Save and review changes before approval.")
			}
			d.Lines = prior.Lines
			d.Approved = true
			event = "document_approved"
		}
	}
	if !d.Approved {
		d.Lines = documentLines(e, in.Kind, in.Note)
		if in.Kind == "referral" || in.Kind == "history" {
			superseded := map[int]bool{}
			for _, m := range observations {
				superseded[m.Replaces] = true
			}
			for _, m := range observations {
				if superseded[m.Revision] {
					continue
				}
				line := fmt.Sprintf("Observed %s · %s %s · %s · %s · %s", strings.ReplaceAll(m.Kind, "_", " "), m.Value, m.Unit, m.Context, m.Measured.Format(time.RFC3339), m.Author)
				d.Lines = append(d.Lines, sourceLine{line, "measurement", fmt.Sprint(m.Revision)})
			}
		}
	}
	raw, err := json.Marshal(d)
	if err != nil {
		return err
	}
	if err = s.Store.AppendDocument(ctx, scope, d.ID, d.Previous, event, raw); err != nil {
		return err
	}
	emit(w, 200, d)
	return nil
}
