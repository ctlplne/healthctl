package server

import (
	"strings"
	"testing"

	"github.com/ctlplne/healthctl/internal/clinical"
)

func TestCarerDocumentAttribution(t *testing.T) {
	e, err := clinical.New("fictional", clinical.Intake{Concern: "I have a fictional concern.", AnsweredBy: "fictional sister", Age: 45, NoticeVersion: clinical.NoticeVersion}, clinical.ProviderRef{Kind: "compatible"}, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{"history", "referral", "handout", "summary"} {
		old := visitDocument{Kind: kind, Template: "development-2"}
		if old.currentTemplate(e) != (kind == "summary") {
			t.Errorf("%s: wrong output policy for an earlier template", kind)
		}
		current := visitDocument{Kind: kind, Template: documentTemplate(e, kind)}
		if !current.currentTemplate(e) {
			t.Errorf("%s: new document already out of date", kind)
		}
		by, source, clarify := -1, -1, -1
		for i, l := range documentLines(e, kind, "") {
			if strings.Contains(l.Text, e.AnsweredBy) {
				if l.Origin != "intake" || l.Ref != "answeredBy" {
					t.Fatal("reporter without origin")
				}
				by = i
			}
			if strings.Contains(l.Text, e.Concern) {
				source = i
			}
			if strings.Contains(l.Text, "Who does the carer mean") {
				clarify = i
			}
		}
		if kind == "summary" {
			if by != -1 || source != -1 || clarify != -1 {
				t.Fatal("minimized summary disclosed narrative")
			}
		} else if by < 0 || by >= source || clarify < 0 {
			t.Errorf("%s: require attributed concern and unresolved question", kind)
		}
	}
}
