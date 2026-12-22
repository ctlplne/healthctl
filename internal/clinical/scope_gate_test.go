package clinical

import (
	"reflect"
	"testing"
)

func TestInterviewRestrictionsPreserveOutstandingHistory(t *testing.T) {
	for _, duplicate := range []bool{false, true} {
		scope := ScopeSettings{Children: true, Pregnancy: true}
		e := scoped(t, Intake{Age: 9, Concern: "Fictional history with a cough.", Scope: scope})
		e.Question = "Fictional unfinished question"
		e.Choices = []string{"Choice A", "Choice B"}
		e.QuestionReviewIDs = []string{"r1", "r2"}
		e.Outstanding = []string{"Earlier question"}
		e.OutstandingReviewIDs = []string{"r1"}
		if duplicate {
			e.Outstanding = append(e.Outstanding, e.Question)
		}
		e.PrivateChecks = []MedicineChecks{{}}
		rev := e.Revision
		answers := append([]Answer{}, e.Answers...)
		for i := 0; i < 2; i++ {
			e.ApplyInterviewRestrictions()
			if e.State != StateUnsupported || e.ScopeReason == "" || e.Question != "" || e.QuestionSource != nil || len(e.Choices) != 0 || len(e.QuestionReviewIDs) != 0 || e.PendingTask() != "" {
				t.Fatal("earlier specialist question still offered")
			}
			if !reflect.DeepEqual(e.Outstanding, []string{"Earlier question", "Fictional unfinished question"}) || !reflect.DeepEqual(e.OutstandingReviewIDs, []string{"r1", "r2"}) {
				t.Fatalf("lost or duplicated unfinished history: %v %v", e.Outstanding, e.OutstandingReviewIDs)
			}
			if len(e.PrivateChecks) != 1 || !e.PrivateChecks[0].Stale {
				t.Fatal("earlier medicine check retained as current")
			}
			if e.Revision != rev || e.Scope != scope || !reflect.DeepEqual(answers, e.Answers) {
				t.Fatal("changed saved history")
			}
		}
	}
}
