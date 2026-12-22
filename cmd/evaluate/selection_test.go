package main

import (
	"github.com/ctlplne/healthctl/evaluation"
	"testing"
)

func TestFocusedReplays(t *testing.T) {
	cases := []evaluation.Case{{ID: "test"}}
	arms := []string{"adaptive", "static_form"}
	for _, input := range []string{"test", "test/", "unknown/adaptive", "test/bad", "test/adaptive,test/adaptive", "test/adaptive,"} {
		if _, err := selectPairs(input, cases, arms); err == nil {
			t.Errorf("unexpected replay %q", input)
		}
	}
	if selected, err := selectPairs("test/static_form,test/adaptive", cases, arms); err != nil || len(selected) != 2 {
		t.Fatal(err)
	}
	if selected, err := selectPairs("", cases, arms); err != nil || len(selected) != 0 {
		t.Fatal(err)
	}
}
