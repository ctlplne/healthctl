package clinical

import "testing"

// Independent development examples derived from the public warning-sign
// descriptions in POLICY.md. Exercise the real diary and intake paths.
func TestWarningPhrases(t *testing.T) {
	for _, text := range []string{
		"I suddenly lost my balance.", "I have sudden dizziness.", "I suddenly feel off balance.",
		"I have sudden trouble understanding speech.", "I suddenly have poor coordination.",
		"My left arm suddenly went limp.", "My vision suddenly became blurry.",
		"My chest feels squeezed.", "I feel pressure across my chest.", "There is a fullness in the center of my chest.",
		"Something is squeezing my chest.", "I feel a heavy weight on my chest.",
		"I am not breathing.", "I am not breathing fast enough.", "I am breathing very fast.", "I am too breathless to talk.", "I am too short of breath to finish a sentence.",
		"My lips look grey.", "My tongue has turned blue.", "My skin looks grey.",
		"My tongue has suddenly swollen up.", "My lips have suddenly become swollen.",
		"I am struggling to swallow.", "I feel tightness in my throat.",
		"If I walk briskly my chest feels tight.",
	} {
		t.Run(text, func(t *testing.T) {
			w, ok := ScreenText(text, "")
			e := intake(t, text, false)
			if !ok || w.Level != warningEmergency || !e.hasWarning() || len(e.Warnings) == 0 {
				t.Fatalf("no interruption for %q", text)
			}
			for _, warning := range e.Warnings {
				f := e.fact(warning.FactID)
				if f == nil || f.Quote == "" || text[f.StartByte:f.EndByte] != f.Quote || warning.Quote != f.Quote {
					t.Fatal("source span lost")
				}
			}
		})
	}
	for _, text := range []string{
		"My father suddenly lost his balance.", "What if I suddenly get dizzy?",
		"I do not have sudden dizziness.", "I had sudden dizziness years ago.",
		"No pressure across my chest.", "If my lips look grey, what should I do?",
		"My mother has a tight feeling in her throat.", "I am not breathing very fast.",
		"My chest feels fine.", "I felt full after lunch.", "I usually breathe faster after exercise.",
		"I have a blue tongue scraper.", "My lips are not grey.", "If my chest feels tight, I will call.",
		"I am worried about sudden trouble understanding speech.",
		"If I climb stairs, will my chest feel tight?",
	} {
		if got := screenText(text, fromUser); len(got) > 0 {
			t.Errorf("unexpected warning %q: %v", text, got)
		}
	}
}
