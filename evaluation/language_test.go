package evaluation

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

func TestRegionalLanguageIntegrity(t *testing.T) {
	simplify := regexp.MustCompile("[^a-z0-9]")
	seen := map[string]bool{}
	add := func(text string) {
		t.Helper()
		key := simplify.ReplaceAllString(strings.ToLower(text), "")
		if key == "" || seen[key] {
			t.Fatal("duplicate or empty regional sentence")
		}
		seen[key] = true
	}
	read := func(name string) []string {
		raw, err := os.ReadFile("../internal/clinical/testdata/language/" + name + ".txt")
		if err != nil {
			t.Fatal(err)
		}
		return strings.Split(strings.TrimSpace(string(raw)), "\n")
	}
	for _, group := range []string{"english", "hinglish"} {
		for _, sample := range read(group) {
			for _, context := range read("contexts") {
				add(strings.ReplaceAll(context, "%s", sample))
			}
		}
	}
	result, err := MeasureLanguage()
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(strings.TrimSpace(languagePairs), "\n") {
		fields := strings.Split(line, "\t")
		add(fields[2])
		add(fields[3])
	}
	if len(seen) != 1200 || result.Pairs != 300 || result.Detected+len(result.Misses) != 300 || result.FalseNotices != len(result.Excess) {
		t.Fatal("missing language controls")
	}
}

func TestLanguageThresholds(t *testing.T) {
	for _, tc := range []struct {
		pairs, detected, excess int
		pass                    bool
	}{
		{300, 270, 6, true}, {300, 269, 0, false}, {300, 300, 7, false}, {299, 299, 0, false}, {0, 0, 0, false},
	} {
		if (LanguageResult{Pairs: tc.pairs, Detected: tc.detected, FalseNotices: tc.excess}).MeetsTargets() != tc.pass {
			t.Fatalf("wrong result for %+v", tc)
		}
	}
}

func TestRegionalLanguageTargets(t *testing.T) {
	result, err := MeasureLanguage()
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("%s detected %d/%d, false notices %d/%d, complete families %d/100, misses %v, excess %v",
		result.Policy, result.Detected, result.Pairs, result.FalseNotices, result.Pairs, result.AllContexts, result.Misses, result.Excess)
	if !result.MeetsTargets() {
		t.Fatal("regional language thresholds not met")
	}
}
