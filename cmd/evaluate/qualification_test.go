//go:build qualification

package main

import "testing"

func TestMissingQualificationAdmission(t *testing.T) {
	t.Setenv("HEALTHCTL_M8_APPROVAL", "")
	if _, _, err := prepareComparison(); err == nil {
		t.Fatal("missing approval accepted")
	}
}
