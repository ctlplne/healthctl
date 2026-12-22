package clinical

import (
	"strings"
	"testing"
	"time"
)

func TestWarningSpacing(t *testing.T) {
	for name, gap := range map[string]string{"repeated": "   ", "tab": "\t", "nbsp": "\u00a0", "narrow": "\u202f", "mixed": " \u2009\t "} {
		t.Run(name, func(t *testing.T) {
			quote := "chest" + gap + "pain"
			text := "Café." + gap + "I have " + quote + " now."
			diary, ok := ScreenText(text, "")
			e := intake(t, text, false)
			if !ok || diary.Quote != quote || diary.Level != warningEmergency || !e.hasWarning() || len(e.Warnings) != 1 {
				t.Fatalf("missed or duplicated warning for %q", gap)
			}
			w := e.Warnings[0]
			f := e.fact(w.FactID)
			if f == nil || w.Quote != quote || f.Quote != quote || text[f.StartByte:f.EndByte] != quote || f.StartByte != strings.Index(text, quote) || !urgentSignIn(f.Concept) {
				t.Fatal("wrong quote, offset, concept or warning link")
			}
			apply(t, e, Command{Action: "correct_fact", FactID: f.ID, Text: "I did not have chest pain.", Concept: "Chest pain", Status: "explicitly_denied", Subject: "self"})
			if e.hasAnyWarning() || len(e.Warnings) != 1 || e.Warnings[0].ResolvedRevision != e.HistoryRevision {
				t.Fatal("correction did not retain and resolve the original warning")
			}
			for _, s := range []string{"I have no " + quote + ".", "My father has " + quote + ".", "If I get " + quote + ".", "I had " + quote + " years ago."} {
				if len(screenText(s, fromUser)) != 0 {
					t.Errorf("context lost for %q", s)
				}
			}
			if len(screenText("She has "+quote+" now.", fromWitness)) != 1 || len(screenText("She has "+quote+" now.", aboutFamily)) != 0 {
				t.Error("witness and family contexts crossed")
			}
		})
	}
	if len(screenText("My chest\nPain score", fromUser)) != 0 {
		t.Error("joined two lines")
	}
}

func TestRepeatedWarningPriority(t *testing.T) {
	for _, text := range []string{"I had chest pain last week. I have chest pain now.", "I have chest pain now. I had chest pain last week."} {
		e := intake(t, text, false)
		got := screenText(text, fromUser)
		if len(got) != 2 || got[0].level == got[1].level {
			t.Fatalf("bad fixture %v", got)
		}
		if e.urgentWarnings() != 1 || len(e.Warnings) != 1 {
			t.Errorf("missing or duplicated interruption for %q: %v", text, e.Warnings)
			continue
		}
		f := e.fact(e.Warnings[0].FactID)
		if f == nil || f.StartByte != strings.Index(text, "chest pain now") {
			t.Errorf("wrong source occurrence for %q", text)
		}
	}
}

func TestYellowWarningPropagation(t *testing.T) {
	const text = "My eyes are yellow now."
	const rule = "reported_yellow_eyes"
	if s := screenText(text, fromUser); len(s) != 1 || s[0].rule != rule {
		t.Fatal("bad fixture")
	}
	t.Run("correction", func(t *testing.T) {
		e := intake(t, "My nose is runny", false)
		turn(t, e, Proposal{Action: "review", Findings: []FindingProposal{find(e.Answers[0], "nose is runny", "Runny nose", "reported_present")}})
		apply(t, e, Command{Action: "correct_fact", FactID: e.Facts[0].ID, Text: "I had no runny nose. " + text, Concept: "Runny nose", Status: "explicitly_denied", Subject: "self"})
		if !e.hasWarning() || len(e.Warnings) != 1 || e.Warnings[0].Rule != rule || e.Warnings[0].Quote != "My eyes are yellow" {
			t.Error("lost independent correction warning")
		}
	})
	t.Run("document", func(t *testing.T) {
		d := SourceDocument{ID: "d1", BelongsTo: "self", IssueDate: time.Now().UTC().Format(time.DateOnly)}
		r := ReportRow{ID: "r1", Original: text}
		d.Rows = []ReportRow{r}
		var e Encounter
		e.screenDocument(d, "")
		if !e.hasWarning() || len(e.Warnings) != 1 || e.Warnings[0].RowID != r.ID || e.Warnings[0].Quote != text {
			t.Error("lost current report sign")
		}
		r.Subject = "family"
		if documentUrgentSign(d, r) {
			t.Fatal("family report attributed to user")
		}
		r.Subject = "self"
		d.IssueDate = "2001-01-01"
		if documentUrgentSign(d, r) {
			t.Fatal("old report raised current sign")
		}
	})
	t.Run("review", func(t *testing.T) {
		var e Encounter
		d, r := SourceDocument{ID: "d1"}, ReportRow{ID: "r1", Note: text}
		e.screenReviewComment(d, r, "")
		if !e.hasWarning() || len(e.Warnings) != 1 || e.Warnings[0].Rule != "report_review_comment" || e.Warnings[0].Quote != text {
			t.Error("lost review warning")
		}
		r.Note = "My eyes are not yellow."
		e.screenReviewComment(d, r, "")
		if e.hasWarning() {
			t.Error("correction still active")
		}
	})
}

func TestReportWarningTransitions(t *testing.T) {
	makeReview := func(t *testing.T) (*Encounter, SourceDocument, ReportRow) {
		t.Helper()
		e := reportCase(t, "Synthetic review", false)
		d := docFixture()
		d.IssueDate = time.Now().UTC().Format(time.DateOnly)
		r := d.Rows[1]
		r.Original = "I have chest pain now."
		d.Rows = []ReportRow{r}
		attach(t, e, d)
		if len(e.Warnings) != 1 || !e.hasWarning() {
			t.Fatal("invalid fixture")
		}
		return e, d, r
	}
	review := func(t *testing.T, e *Encounter, d SourceDocument, r ReportRow) {
		t.Helper()
		apply(t, e, Command{Action: "review_report_row", DocumentID: d.ID, RowID: r.ID, Row: r})
	}
	t.Run("reattribution", func(t *testing.T) {
		e, d, r := makeReview(t)
		r.Subject = "family"
		review(t, e, d, r)
		if e.hasWarning() || e.Warnings[0].ResolvedRevision == 0 {
			t.Fatal("original still attributed")
		}
		r.Subject = "self"
		review(t, e, d, r)
		if !e.hasWarning() || len(e.Warnings) != 2 || e.Warnings[0].Active || e.Warnings[1].Rule != "report_possible_current_symptom" {
			t.Error("self attribution did not restore warning")
		}
	})
	t.Run("identity", func(t *testing.T) {
		e, d, r := makeReview(t)
		r.Note = "I cannot breathe now."
		review(t, e, d, r)
		if len(e.Warnings) != 2 {
			t.Fatal("comment missing")
		}
		apply(t, e, Command{Action: "report_identity", DocumentID: d.ID, BelongsTo: "other"})
		if e.Warnings[0].Active || !e.Warnings[1].Active || e.Warnings[1].ResolvedRevision != 0 {
			t.Error("owner change resolved a personal comment")
		}
		shown := e.HandoffWarnings()
		if strings.Contains(shown[1].Quote, "breathe") || !shown[1].Active {
			t.Error("handoff must retain alert but withhold quote")
		}
	})
	t.Run("withdrawn note", func(t *testing.T) {
		e, d, r := makeReview(t)
		r.Note = "I cannot breathe now."
		review(t, e, d, r)
		apply(t, e, Command{Action: "withdraw_report_row", DocumentID: d.ID, RowID: r.ID})
		r.Note = ""
		review(t, e, d, r)
		if len(e.Warnings) != 2 || !e.Warnings[1].Active {
			t.Error("blank note ended a withdrawn comment's warning")
		}
		approve(t, e, r.ID)
		apply(t, e, Command{Action: "review"})
		if body := modelJSON(t, e); strings.Contains(body, "report_review_comment") || strings.Contains(body, "cannot breathe") {
			t.Error("detached warning sent with a new row")
		}
	})
	t.Run("prior citation", func(t *testing.T) {
		e, d, r := makeReview(t)
		r.Note = "I cannot breathe now."
		review(t, e, d, r)
		r.Note = "That was my father in 1998."
		review(t, e, d, r)
		shown := e.HandoffWarnings()
		if len(shown) != 2 || shown[1].Active || !shown[0].Active {
			t.Fatal("comment correction failed")
		}
		if strings.Contains(shown[1].Quote, "1998") || strings.Contains(shown[1].Quote, "breathe") {
			t.Error("historical citation replaced with new wording or retained withdrawn text")
		}
		if !strings.Contains(e.Warnings[1].Quote, "breathe") {
			t.Fatal("lost private evidence")
		}
	})
	t.Run("corrected flag", func(t *testing.T) {
		e, d, r := makeReview(t)
		r.Flag = "Critical"
		review(t, e, d, r)
		r.Flag = ""
		review(t, e, d, r)
		if e.urgentWarnings() != 1 || !e.Warnings[0].Active || len(e.Warnings) != 2 || e.Warnings[1].Active {
			t.Error("independent rule and flag merged or flag correction ignored")
		}
	})
}
