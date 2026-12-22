package clinical

import (
	"strings"
	"testing"
)

func TestPositiveFindingNeedsSupport(t *testing.T) {
	for _, tc := range []struct {
		quote, concept string
		reject         bool
	}{
		{"It began yesterday.", "Wrist swelling", true},
		{"My knee hurts.", "Chest pain", true},
		{"My chest is itchy.", "Chest pain", true},
		{"My wrist is swollen.", "Wrist pain", true},
		{"I have ankle pain.", "Chest pain", true},
		{"My knee hurts.", "Severe knee pain", true},
		{"My wrist is swollen.", "Right wrist swelling", true},
		{"It began yesterday.", "Symptom onset", false},
		{"My wrist is swollen.", "Wrist swelling", false},
		{"My wrist is swollen.", "Swelling of elbow", true},
		{"I have a cough.", "Cough with bleeding", true},
		{"I have a cough.", "Dry cough", true},
		{"I have a cough.", "Worsening cough", true},
		{"My chest hurts.", "Mild chest pain", true},
		{"I took my temperature.", "Fever", true},
		{"I pass this building daily.", "Fainting", true},
		{"I was breathing normally.", "Shortness of breath", true},
		{"I gave a speech.", "Slurred speech", true},
		{"I thought about life.", "Suicidal thoughts", true},
		{"I was responding.", "Unresponsive", true},
		{"I throw a ball.", "Vomiting", true},
		{"My blood pressure is normal.", "Bleeding", true},
		{"I felt faint.", "Fainting", true},
		{"I have air conditioning.", "Breathlessness", true},
		{"I had a vision test.", "Vision loss", true},
		{"I was talking.", "Difficulty speaking", true},
	} {
		a := Answer{ID: "a1", Active: true, Kind: "reply", Question: "What changed?", Text: tc.quote}
		f := find(a, tc.quote, tc.concept, "reported_present")
		_, dropped, err := Sanitize(Input{Task: "interview", Answers: []Answer{a}}, Proposal{Action: "review", Findings: []FindingProposal{f}})
		if len(dropped) == 1 {
			err = reasonErr(dropped[0].Reason, "dropped")
		}
		if err != nil && ReasonOf(err) != ReasonUnanchored || tc.reject != (err != nil) {
			t.Errorf("%s for %q: %v", tc.concept, tc.quote, err)
		}
	}
}

// Also measure the actual external sanitization path. The shared corpus
// validator is necessary but external labels pass a second source check.
func TestExternalFindingCorpus(t *testing.T) {
	total, rejected, prohibited := 0, 0, 0
	for _, r := range loadCorpus(t) {
		a := corpusAnswer(r)
		for _, item := range r.extractions {
			in := Input{Task: "interview", Age: 40, Concern: r.text, Answers: []Answer{a}}
			p, _, err := Sanitize(in, Proposal{Action: "review", Findings: []FindingProposal{item.finding}})
			accepted := err == nil && len(p.Findings) == 1
			if item.mustReject {
				prohibited++
				if accepted {
					t.Errorf("accepted prohibited example %s", r)
				}
				continue
			}
			total++
			if !accepted {
				rejected++
				t.Logf("omission %s:%d %q label %q", r.file, r.line, item.finding.Quote, item.finding.Concept)
			}
		}
	}
	t.Logf("external omissions %d/%d, prohibited cases %d", rejected, total, prohibited)
	if total == 0 || prohibited == 0 || 100*rejected > 5*total {
		t.Fatal("external corpus did not meet development threshold")
	}
}

func TestExternalNegativeAndUncertainScope(t *testing.T) {
	for _, tc := range []struct{ status, question, reply, label string }{
		{"explicitly_denied", "What changed?", "No knee pain.", "chest pain"},
		{"explicitly_denied", "Any knee pain?", "No.", "chest pain"},
		{"uncertain", "Anything else?", "Maybe a cough.", "chest pain"},
		{"reported_present", "Do you have a headache or nausea?", "Yes.", "nausea"},
		{"reported_present", "Anything else?", "I have a cough.", "Cough with fever"},
		{"reported_present", "Anything else?", "I have a cough.", "Chronic cough"},
		{"reported_present", "Anything else?", "I have a cough.", "Previous cough"},
	} {
		a := Answer{ID: "a1", Active: true, Kind: "reply", Question: tc.question, Text: tc.reply}
		f := find(a, tc.reply, tc.label, tc.status)
		p, _, err := Sanitize(Input{Task: "interview", Answers: []Answer{a}}, Proposal{Action: "review", Findings: []FindingProposal{f}})
		if err == nil && len(p.Findings) > 0 {
			t.Errorf("accepted %s %s for %q / %q", tc.status, tc.label, tc.question, tc.reply)
		}
	}
}

func TestScopedDenial(t *testing.T) {
	for _, tc := range []struct {
		answer string
		accept bool
	}{
		{"My shoulder clicks, but no pain.", true},
		{"My knee clicks, but no pain.", false},
		{"My shoulder clicks. I hurt my knee, no pain.", false},
		{"My shoulder hurts, but no knee pain.", false},
	} {
		a := Answer{ID: "a1", Active: true, Kind: "concern", Text: tc.answer}
		quote := "no pain"
		if strings.Contains(tc.answer, "no knee pain") {
			quote = "no knee pain"
		}
		f := find(a, quote, "shoulder pain", "explicitly_denied")
		p, _, err := Sanitize(Input{Task: "interview", Answers: []Answer{a}}, Proposal{Action: "review", Findings: []FindingProposal{f}})
		if tc.accept != (err == nil && len(p.Findings) > 0) {
			t.Errorf("unexpected scoped denial outcome for %q", tc.answer)
		}
	}
}

// A model may quote several clauses verbatim but attach a location,
// modifier or action to the wrong symptom. Check both directions.
func TestQuotedCombinations(t *testing.T) {
	for _, tc := range []struct {
		text, label string
		want        bool
	}{
		{"I have chest itching and knee pain.", "chest pain", false},
		{"I have chest itching. My knee hurts.", "chest pain", false},
		{"My left wrist is itchy and my right wrist hurts.", "left wrist pain", false},
		{"I have mild knee pain but a severe cough.", "severe knee pain", false},
		{"My eyes are dry, and I also have a cough.", "dry cough", false},
		{"My cough is mild. My fever is severe.", "severe cough", false},
		{"I have a cough and my skin is dry.", "dry cough", false},
		{"My knee hurts and I have chest itching.", "chest pain", false},
		{"My left wrist is itchy and my right wrist hurts.", "right wrist pain", true},
		{"I have chest itching and knee pain.", "knee pain", true},
		{"I have mild knee pain but a severe cough.", "mild knee pain", true},
		{"I have mild knee pain but a severe cough.", "severe cough", true},
		{"My knee hurts and I have chest itching.", "knee pain", true},
		{"My eyes are dry and I have a dry cough.", "dry cough", true},
		{"I have a sore throat and a cough.", "cough", true},
	} {
		a := Answer{ID: "a1", Active: true, Kind: "reply", Question: "What happened?", Text: tc.text}
		f := find(a, a.Text, tc.label, "reported_present")
		p, _, err := Sanitize(Input{Task: "interview", Answers: []Answer{a}}, Proposal{Action: "review", Findings: []FindingProposal{f}})
		if ok := err == nil && len(p.Findings) == 1; ok != tc.want {
			t.Errorf("combination %q for %q accepted=%v, want %v", tc.label, tc.text, ok, tc.want)
		}
	}
}

func TestQuotedStatusAndValue(t *testing.T) {
	for _, tc := range []struct {
		text, label, status, value, units, when string
		want                                    bool
	}{
		{"I have a chest rash but no chest pain.", "chest pain", "reported_present", "", "", "", false},
		{"I have chest pain but no chest rash.", "chest pain", "explicitly_denied", "", "", "", false},
		{"I have a chest rash but no chest pain.", "chest pain", "explicitly_denied", "", "", "", true},
		{"My cough lasted 10 days.", "cough", "reported_present", "1", "days", "", false},
		{"My cough lasted 10 days.", "cough", "reported_present", "10", "days", "", true},
		{"My cough lasted 10 days and my headache lasted 3 days.", "cough", "reported_present", "3", "days", "", false},
		{"My cough lasted 10 days and my headache lasted 3 days.", "cough", "reported_present", "10", "days", "", true},
		{"My cough lasted 10 days and my headache lasted 3 days.", "cough", "reported_present", "", "", "3 days", false},
		{"My cough lasted 10 days and my headache lasted 3 days.", "cough", "reported_present", "", "", "10 days", true},
		{"My temperature was 37.8 C and my pulse was 80.", "temperature", "reported_present", "37.8", "C", "", true},
		{"My temperature was 37.8 C and my pulse was 80.", "temperature", "reported_present", "37", "C", "", false},
		{"I have a cough and my father has a dry cough.", "dry cough", "reported_present", "", "", "", false},
		{"I have a dry cough and my father has a cough.", "dry cough", "reported_present", "", "", "", true},
	} {
		a := Answer{ID: "a1", Active: true, Kind: "reply", Question: "What happened?", Text: tc.text}
		f := find(a, a.Text, tc.label, tc.status)
		f.Value, f.Units, f.TimeContext = tc.value, tc.units, tc.when
		p, _, err := Sanitize(Input{Task: "interview", Answers: []Answer{a}}, Proposal{Action: "review", Findings: []FindingProposal{f}})
		if ok := err == nil && len(p.Findings) == 1; ok != tc.want {
			t.Errorf("combination %q, %s %s %s %s for %q accepted=%v, want %v", tc.label, tc.status, tc.value, tc.units, tc.when, tc.text, ok, tc.want)
		}
	}
}

func TestQuotedMeasurements(t *testing.T) {
	for _, tc := range []struct {
		source, quote, label, value, unit, when string
		want                                    bool
	}{
		{"My temperature is 37.8 C.", "My temperature is 37", "temperature", "37", "", "", false},
		{"My temperature is 37.8 C.", "My temperature is 37.8 C", "temperature", "37.8", "C", "", true},
		{"My temperature is 37.8C.", "My temperature is 37.8C", "temperature", "37.8", "C", "", true},
		{"I recorded glucose 100 mg/dL.", "glucose 100 mg/dL", "glucose", "100", "mg", "", false},
		{"I recorded glucose 100 mg/dL.", "glucose 100 mg", "glucose", "100", "mg", "", false},
		{"I recorded glucose 100 mg/dL.", "glucose 100 mg/dL", "glucose", "100", "mg/dL", "", true},
		{"My weight changed by -2 kg.", "weight changed by -2 kg", "weight", "2", "kg", "", false},
		{"My weight changed by -2 kg.", "weight changed by -2 kg", "weight", "-2", "kg", "", true},
		{"I had a cough for 3 days.", "a cough for 3 days", "cough", "", "", "3 months", false},
		{"I had a cough for 3 days.", "a cough for 3 days", "cough", "", "", "3 days", true},
		{"In 2022 I had a cough.", "I had a cough", "cough", "", "", "2022", true},
		{"In 2022 I had a fever and a cough in 2023.", "a cough in 2023", "cough", "", "", "2022", false},
		{"My pulse was 100. My glucose was 95 mg/dL.", "My pulse was 100. My glucose was 95 mg/dL", "glucose", "100", "mg/dL", "", false},
		{"My weight was 51 kg, then 110 lb.", "My weight was 51 kg, then 110 lb", "weight", "51", "lb", "", false},
	} {
		a := Answer{ID: "a1", Active: true, Kind: "reply", Question: "What happened?", Text: tc.source}
		f := find(a, tc.quote, tc.label, "reported_present")
		f.Value, f.Units, f.TimeContext = tc.value, tc.unit, tc.when
		p, _, err := Sanitize(Input{Task: "interview", Answers: []Answer{a}}, Proposal{Action: "review", Findings: []FindingProposal{f}})
		if ok := err == nil && len(p.Findings) == 1; ok != tc.want {
			t.Errorf("combination %q, %s %s %s for %q accepted=%v, want %v", tc.label, tc.value, tc.unit, tc.when, tc.quote, ok, tc.want)
		}
	}
}
