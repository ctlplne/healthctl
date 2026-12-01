package clinical

import (
	"strings"
	"testing"
)

func scoped(t *testing.T, in Intake) *Encounter {
	t.Helper()
	in.GuidedHistory, in.NoticeVersion = true, NoticeVersion
	e, err := New("synthetic", in, ProviderRef{Kind: "compatible"}, "")
	if err != nil {
		t.Fatal(err)
	}
	return e
}

// Histories for children and pregnancy-related concerns stay out of scope
// unless the installation has switched them on.
func TestChildAndPregnancyPathsAreOffByDefault(t *testing.T) {
	child := scoped(t, Intake{Age: 6, Concern: "She has had a fever."})
	pregnant := scoped(t, Intake{Age: 29, Concern: "I have a headache.", PregnancyRelated: true})
	for _, e := range []*Encounter{child, pregnant} {
		if e.ScopeReason == "" || e.State != "unsupported_scope" || len(e.Pathways) != 0 || e.Completeness != nil {
			t.Fatalf("out of scope by default: %q %s %+v", e.ScopeReason, e.State, e.Pathways)
		}
	}
	var zero ScopeSettings
	if zero.Children || zero.Pregnancy {
		t.Fatal("the settings must default to off")
	}
}

func TestChildPathUsesOnlyChildChecklists(t *testing.T) {
	e := scoped(t, Intake{Age: 6, Concern: "She has had a fever and a cough.", AnsweredBy: "mother", Scope: ScopeSettings{Children: true}})
	if e.ScopeReason != "" || len(e.Pathways) != 2 {
		t.Fatalf("a child's history must be in scope with its checklists: %q %+v", e.ScopeReason, e.Pathways)
	}
	for _, p := range e.Pathways {
		if !strings.HasPrefix(p.ID, "child_") {
			t.Fatalf("an adult checklist was used for a child: %s", p.ID)
		}
	}
	// The same words in an adult's history use the adult checklists.
	adult := scoped(t, Intake{Age: 40, Concern: "I have had a fever and a cough.", Scope: ScopeSettings{Children: true}})
	for _, p := range adult.Pathways {
		if strings.HasPrefix(p.ID, "child_") {
			t.Fatalf("a child checklist was used for an adult: %s", p.ID)
		}
	}
	// Tobacco, alcohol, work and periods are not asked about a 6-year-old.
	for _, topic := range e.remainingBackground() {
		if topic.minAge > 6 {
			t.Fatalf("%s was asked about a young child", topic.id)
		}
	}
	// A correction to an adult age without the setting keeps the rule.
	off := scoped(t, Intake{Age: 40, Concern: "I have a cough."})
	no := false
	apply(t, off, Command{Action: "correct_intake", Age: 9, PregnancyRelated: &no})
	if off.ScopeReason == "" {
		t.Fatal("correcting the age to a child's must leave scope when the setting is off")
	}
}

func TestPregnancyPathAlwaysUsesItsChecklist(t *testing.T) {
	e := scoped(t, Intake{Age: 29, Concern: "I feel more tired than usual.", PregnancyRelated: true, Scope: ScopeSettings{Pregnancy: true}})
	if e.ScopeReason != "" || len(e.Pathways) != 1 || e.Pathways[0].ID != "pregnancy_concern" {
		t.Fatalf("a pregnancy-related concern uses the pregnancy checklist only: %q %+v", e.ScopeReason, e.Pathways)
	}
	if len(e.RedFlagsDue) != len(redFlags["pregnancy_concern"]) {
		t.Fatalf("its safety questions must be due: %+v", e.RedFlagsDue)
	}
}

// A relative or carer answering for the patient is a witness: "she" is the
// patient, "I" is the carer, and findings are marked as a witness's account.
func TestCarerAnswersAreAWitnessAccount(t *testing.T) {
	e := scoped(t, Intake{Age: 71, Concern: "She has a bad cough. I have a headache myself.", AnsweredBy: "daughter"})
	if e.AnsweredBy != "daughter" {
		t.Fatal("the encounter must record who answered")
	}
	for _, a := range e.Answers {
		if a.By != "daughter" || sourceOf(a) != fromWitness && a.Kind != "screen" {
			t.Fatalf("every answer must carry the carer: %+v", a)
		}
	}
	ids := map[string]bool{}
	for _, p := range e.Pathways {
		ids[p.ID] = true
	}
	if !ids["respiratory"] || ids["headache"] {
		t.Fatalf("the patient's cough counts and the carer's own headache does not: %+v", e.Pathways)
	}
	// "I have chest pain" from the carer is not the patient's emergency;
	// "she has chest pain" is.
	if got := screenText("I have chest pain right now.", fromWitness); len(got) != 0 {
		t.Fatalf("the carer's own symptom warned about the patient: %+v", got)
	}
	if len(screenText("She has chest pain right now.", fromWitness)) == 0 {
		t.Fatal("the patient's chest pain reported by a carer must warn")
	}
	// App-recorded answers are a witness's account too.
	e.askBackground(*backgroundByID("allergies"))
	apply(t, e, Command{Action: "answer", Entries: []map[string]string{{"substance": "Fictional antibiotic"}}})
	if f := e.Facts[len(e.Facts)-1]; f.SourceType != "witness_observation" {
		t.Fatalf("a carer's entry must be a witness observation: %+v", f)
	}
	if _, err := New("x", Intake{Age: 40, Concern: "A cough.", NoticeVersion: NoticeVersion, AnsweredBy: strings.Repeat("x", 81)}, ProviderRef{Kind: "compatible"}, ""); err == nil {
		t.Fatal("an overlong description of who is answering was accepted")
	}
}
