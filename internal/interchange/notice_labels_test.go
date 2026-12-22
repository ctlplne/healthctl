package interchange

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/ctlplne/healthctl/internal/clinical"
)

func TestWarningKindsOnHandoff(t *testing.T) {
	b, who := syntheticABDM("")
	b.Warnings = []clinical.Warning{
		{Active: true, Level: "check", Rule: "unread_language", Message: "Translation notice"},
		{Active: false, Message: "Past alert"},
		{Active: true, Level: "check", Message: "Prompt notice"},
	}
	b.Warnings[0].Quote = "private wording"
	for name, payload := range map[string]resource{"FHIR": FHIR(b), "ABDM": ABDM(b, who)} {
		raw, err := json.Marshal(payload)
		if err != nil {
			t.Fatal(err)
		}
		text := string(raw)
		for _, expected := range []string{"Warnings and language notices", "ACTIVE — Translation notice | check | Language assistance needed", "Previously shown — Past alert | emergency", "ACTIVE — Prompt notice | check"} {
			if !strings.Contains(text, expected) {
				t.Errorf("%s missing %s", name, expected)
			}
		}
		if strings.Contains(text, "Urgent warnings") || strings.Contains(text, "private wording") {
			t.Errorf("%s incorrectly titled or disclosed", name)
		}
	}
}
