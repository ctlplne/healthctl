package clinical

import (
	"fmt"
	"os"
	"strings"
	"testing"
)

func languageSamples(t *testing.T, file string) []string {
	t.Helper()
	b, err := os.ReadFile("testdata/language/" + file + ".txt")
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(strings.TrimSpace(string(b)), "\n")
}

func TestLanguageControls(t *testing.T) {
	for _, file := range []string{"english", "hinglish"} {
		n, warn := 0, 0
		unique := map[string]bool{}
		for _, context := range languageSamples(t, "contexts") {
			for _, sample := range languageSamples(t, file) {
				text := fmt.Sprintf(context, sample)
				if unique[text] {
					t.Fatal("duplicate")
				}
				unique[text] = true
				n++
				res, ok := ScreenText(text, "")
				noticed := ok && strings.Contains(res.Message, "could not check")
				if noticed {
					warn++
				}
				if noticed != (file == "hinglish") {
					t.Logf("disagreement %s %03d", file, n)
				}
			}
		}
		t.Logf("language %s flagged %d/%d", file, warn, n)
		if n < 300 || (file == "hinglish" && warn*100 < 90*n) || (file == "english" && warn*100 > 2*n) {
			t.Errorf("language threshold failed for %s", file)
		}
	}
}
func TestMixedLanguagePriority(t *testing.T) {
	const text = "Mujhe bukhar nahi hai. I have crushing chest pain right now."
	e := guided(t, text)
	if !e.hasWarning() || e.State != "interrupted_for_safety" {
		t.Fatal("lost emergency priority")
	}
	seen := false
	for _, w := range e.Report().Warnings {
		if w.Rule == unreadLanguage && w.Level == warningCheck && strings.Contains(text, w.Quote) {
			seen = true
		}
	}
	if !seen {
		t.Fatal("missing language notice in report")
	}
}

func TestLanguageNoticeIndependentOfUrgency(t *testing.T) {
	const text = "Mujhe bukhar nahi hai. I have crushing chest pain right now."
	const contact = "Fictional reception"
	for _, tc := range []struct {
		name, onset, level string
		explicit           bool
	}{
		{"current", "", warningEmergency, false},
		{"earlier", "2020-03-02T04:00:00Z", warningCheck, false},
		{"explicit", "2020-03-02T04:00:00Z", warningEmergency, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			res, ok := ScreenDiary(DiaryEntry{Text: text, Onset: tc.onset, UrgentNow: tc.explicit}, contact)
			if !ok || res.Level != tc.level || strings.Count(res.Message, language.Notice) != 1 ||
				strings.Count(res.Message, contact) != 1 || res.Quote == "Mujhe" || res.LanguageQuote != "Mujhe" {
				t.Fatalf("diary omitted a notice or changed priority: %+v", res)
			}
		})
	}
	t.Run("draft", func(t *testing.T) {
		res, ok := ScreenText(text, contact)
		if !ok || res.Level != warningEmergency || !strings.Contains(res.Message, language.Notice) {
			t.Fatalf("draft omitted a notice: %+v", res)
		}
	})
	for _, kind := range []string{"diary", "correction"} {
		t.Run(kind, func(t *testing.T) {
			e := guided(t, "I have a runny nose.")
			a := Answer{ID: "fictional", Text: "मुझे खांसी है", Active: true, EventDate: "2020-04-02", Kind: kind}
			e.Answers = append(e.Answers, a)
			if kind == "correction" {
				e.screenCorrection(a, FindingProposal{}, contact)
			} else {
				e.screen(a, contact)
			}
			if e.hasWarning() || len(e.Report().Warnings) != 1 || e.Report().Warnings[0].Rule != unreadLanguage || e.Report().Warnings[0].Quote != a.Text {
				t.Fatal("expected a language notice without present-day emergency attribution")
			}
		})
	}
}
