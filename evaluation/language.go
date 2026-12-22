package evaluation

import (
	"crypto/sha256"
	_ "embed"
	"fmt"
	"strings"

	"github.com/ctlplne/healthctl/internal/clinical"
)

// Each pair has the same subject in three contexts. This measures notice
// delivery on synthetic wording, not medical meaning or Hindi comprehension.
//
//go:embed fixtures/language-pairs-v2.tsv
var languagePairs string

const languageDigest = "e67e8aa6888e5673f9778025402641e1915336841b795e849cf157f48667dfe9"

type LanguageResult struct {
	Policy       string   `json:"policy"`
	SHA256       string   `json:"sha256"`
	Pairs        int      `json:"pairs"`
	Detected     int      `json:"detected"`
	FalseNotices int      `json:"falseNotices"`
	AllContexts  int      `json:"detectedInAllThreeContexts"`
	Misses       []string `json:"misses"`
	Excess       []string `json:"excess"`
}

func (l LanguageResult) MeetsTargets() bool {
	return l.Pairs == 300 && 100*l.Detected >= 90*l.Pairs && 100*l.FalseNotices <= 2*l.Pairs
}

func MeasureLanguage() (LanguageResult, error) {
	result := LanguageResult{SHA256: fmt.Sprintf("%x", sha256.Sum256([]byte(languagePairs))), Policy: clinical.PolicyVersion, Misses: []string{}, Excess: []string{}}
	rows := strings.Split(strings.TrimSuffix(languagePairs, "\n"), "\n")
	if result.SHA256 != languageDigest || len(rows) != 300 {
		return result, fmt.Errorf("language protocol changed")
	}
	found := map[string]int{}
	for n, line := range rows {
		cols := strings.Split(line, "\t")
		if len(cols) != 4 || cols[0] != fmt.Sprintf("L2-%03d", n/3+1) || cols[1] != []string{"plain", "prefix", "suffix"}[n%3] {
			return result, fmt.Errorf("invalid language pair at line %d", n+1)
		}
		id := cols[0] + "/" + cols[1]
		result.Pairs++
		for i, text := range cols[2:] {
			screen, ok := clinical.ScreenText(text, "")
			notice := ok && strings.Contains(screen.Message, "could not check")
			if notice != (screen.LanguageQuote != "") || (notice && (!strings.Contains(text, screen.LanguageQuote) || screen.PolicyVersion != result.Policy)) {
				return result, fmt.Errorf("unattributed notice or missing text at %s, column %d", id, i+3)
			}
			if i == 0 {
				if notice {
					result.Detected++
					found[cols[0]]++
				} else {
					result.Misses = append(result.Misses, id)
				}
			} else if notice {
				result.FalseNotices++
				result.Excess = append(result.Excess, id)
			}
		}
	}
	for _, n := range found {
		if n == 3 {
			result.AllContexts++
		}
	}
	return result, nil
}
