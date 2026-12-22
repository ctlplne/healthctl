package main

import (
	"github.com/ctlplne/healthctl/internal/evidence"
	"testing"
)

func TestEmbeddedCollectionCasesAndMissingTopics(t *testing.T) {
	p := evidence.Starter()
	r := measure(p)
	if len(r.Trials) != 59 || len(r.Failed) > 0 || len(r.Coverage) != 33 {
		t.Fatalf("incomplete coverage or failures %v", r.Failed)
	}
	p.Passages = p.Passages[:1]
	if reduced := measure(p); len(reduced.Failed) == 0 {
		t.Fatal("missing topics went unreported")
	}
}

func TestFocusedQuestionReportRejectsLossOfAttribution(t *testing.T) {
	p := evidence.Starter()
	got := measure(p)
	if got.Protocol != "local-literature-2" || len(got.Questions) != 8 || len(got.Failed) != 0 {
		t.Fatalf("focused checks: %v", got.Failed)
	}
	p.Passages[1].Conditions = nil
	bad := measure(p)
	if len(bad.Failed) == 0 || bad.Questions[0].Pass {
		t.Fatal("accepted a feature question without a declared condition")
	}
}
