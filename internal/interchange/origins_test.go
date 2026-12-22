package interchange

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/ctlplne/healthctl/internal/clinical"
	"github.com/ctlplne/healthctl/internal/evidence"
)

func TestReviewedHistoryOrigins(t *testing.T) {
	clock := time.Date(2025, 1, 1, 12, 0, 0, 0, time.UTC)
	e := clinical.Encounter{}
	e.ID = "synthetic"
	e.HistoryRevision, e.ConfirmedRevision = 3, 3
	e.Concern = "One concern. A second."
	e.Question = "What changed?"
	e.QuestionSource = &clinical.QuestionSource{Reason: "Check this.", ModelNote: "Suggestion.", ReviewID: "review"}
	e.Answers = []clinical.Answer{{ID: "answer", Text: "My observation", Active: true, ReviewIDs: []string{}}}
	e.Facts = []clinical.Fact{{ID: "f1", SourceType: "patient_answer", Active: true, Confirmed: true, EndByte: len("My observation"),
		FindingProposal: clinical.FindingProposal{Evidence: clinical.Evidence{AnswerID: "answer", Quote: "My observation"}, Status: "reported_present", Subject: "self"}}}
	e.Summaries = []clinical.Summary{{HistoryRevision: 2, ConfirmedAt: clock, AnswerIDs: []string{"answer"}, Gaps: []clinical.Gap{{Note: "Still unclear."}}, UnansweredRedFlags: []clinical.RedFlagQuestion{{Question: "Any change?"}}}}
	e.Outcomes = []clinical.VisitOutcome{{ID: "result", Text: "A later outcome.", HistoryRevision: 2, AssessmentVersion: 1, CreatedAt: clock}}
	e.Feedback = []clinical.ClinicianFeedback{{Speaker: "Fictional reviewer", Text: "Reported later.", Revision: 2, At: clock}}
	e.Assessments = []clinical.Assessment{{HistoryRevision: 3, Version: 2, CreatedAt: clock,
		Items: []clinical.Item{{Name: "Example", Explanation: "Proposed explanation.", Limitations: []string{"5.4 units. फिर ?"}, Supporting: []string{"f1"}, Conflicting: []string{"f2"}}},
		Literature: []evidence.Support{{Relation: "supported_context", ClaimLinks: []evidence.ClaimLink{
			{PassageID: "demo/1/p1", Quote: "Fictional excerpt.", FactIDs: []string{"f1"}},
			{PassageID: "demo/1/p1", Quote: "Unmatched excerpt."}},
			Result: evidence.Result{Passages: []evidence.Passage{{ID: "p1", Collection: "demo", Version: "1", Text: "Fictional excerpt.", Status: "active", Population: "Fictional only."}}}}}}}
	r := e.Report()
	h := HistoryWithOrigins(r)
	if r.ExportVersion != "clinical-history/1" || h.OriginProfile != originProfile {
		t.Fatal("modified input or missing origin profile")
	}
	read := func(item History, ok bool) {
		t.Helper()
		b, err := json.Marshal(item)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = ReadHistory(b); (err == nil) != ok {
			t.Fatalf("unexpected read outcome %v", err)
		}
	}
	read(h, true)
	read(baseHistory(r, ""), true)
	locations := map[string][]SentenceOrigin{}
	for _, o := range h.Origins {
		locations[o.Pointer] = append(locations[o.Pointer], o)
	}
	for pointer, current := range map[string]bool{
		"/questionSource/modelNote": true, "/outcomes/0/text": true,
		"/feedback/0/text": false, "/summaries/0/gaps/0/note": false,
		"/summaries/0/unansweredRedFlags/0/question":     false,
		"/assessments/0/literature/0/claimLinks/0/quote": true,
		"/assessments/0/literature/0/claimLinks/1/quote": false,
	} {
		if list := locations[pointer]; len(list) != 1 || list[0].Current != current {
			t.Fatalf("invalid %s %+v", pointer, list)
		}
	}
	limits := locations["/assessments/0/items/0/limitations/0"]
	if len(limits) != 2 || limits[0].End != len("5.4 units.") || limits[1].End != len("5.4 units. फिर ?") || strings.Join(limits[0].DependsOn, ",") != "f1,f2" {
		t.Fatalf("invalid spans %+v", limits)
	}
	out := locations["/outcomes/0/text"][0]
	if out.HistoryRevision != 2 || !clock.Equal(*out.RecordedAt) || strings.Join(out.DependsOn, ",") != "assessment-1" {
		t.Fatal(out)
	}
	h.Origins[len(h.Origins)-1].Current = true
	read(h, false)
	h = HistoryWithOrigins(r)
	h.OriginProfile = ""
	read(h, false)
	h.OriginProfile = "later"
	read(h, false)
	h.ExportVersion = "clinical-history/1"
	read(h, false)
	if locations["/facts/0/quote"][0].SpanPointer != "/answers/0/text" {
		t.Fatal("missing original answer pointer")
	}
	for _, edit := range []func(*clinical.Report){
		func(q *clinical.Report) { q.Answers = nil },
		func(q *clinical.Report) { q.Answers[0].Active = false },
		func(q *clinical.Report) { q.Answers = append(q.Answers, q.Answers[0]) },
		func(q *clinical.Report) { q.Facts[0].SourceOutdated = true },
		func(q *clinical.Report) { q.Facts[0].EndByte-- },
		func(q *clinical.Report) { q.Facts[0].Confirmed = false },
		func(q *clinical.Report) { q.Assessments[0].Literature[0].ClaimLinks[0].FactIDs = nil },
		func(q *clinical.Report) { q.Assessments[0].Literature[0].ItemIndex = 99 },
		func(q *clinical.Report) { q.Assessments[0].Items[0].Supporting = []string{"other"} },
	} {
		var q clinical.Report
		b, err := json.Marshal(r)
		if err != nil || json.Unmarshal(b, &q) != nil {
			t.Fatal("fixture")
		}
		edit(&q)
		changed := HistoryWithOrigins(q)
		read(changed, true)
		for _, o := range changed.Origins {
			if o.Kind == "literature_quotation" && o.Current {
				t.Fatal("unsupported quotation marked current")
			}
		}
	}
	r.Assessments[0].Literature[0].Passages[0].Status = "withdrawn"
	for _, o := range HistoryWithOrigins(r).Origins {
		if strings.HasPrefix(o.Kind, "literature_") && o.Current {
			t.Fatal("withdrawn source marked current")
		}
	}
}
