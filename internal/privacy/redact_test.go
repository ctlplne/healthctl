package privacy

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestMinimize(t *testing.T) {
	mask := New("Fictional Ásha", "CL-76231", "example@abdm")
	for _, want := range []string{
		"Fictional A\u0301sha", "fictional    ásha", "CL-76231", "example@abdm",
		"a.b+fiction@example.invalid", "98765 43210", "+91 98765-43210", "९८७६५ ४३२१०",
		"１２３４-５６７８-９０１２", "1234\u200b56789012", "01-2345-6789-0123", "ABCDF5432P",
		"DOB: 14/07/1989", "date of birth 1989-07-14", "born on 14 July 1989", "PIN code 560001",
		"Record No. ZT987654", "MRN: FH-88221", "Tel: +1 (212) 555-0199",
	} {
		got, spans := mask.Text(want + " · 5.4 mg/dL")
		if len(spans) != 1 || got != Placeholder+" · 5.4 mg/dL" || spans[0].Start != 0 || spans[0].End != len(want) {
			t.Errorf("case %q -> %q %#v", want, got, spans)
		}
	}
	for _, s := range []string{"Dose 12.50 mg daily", "Weight 100 kg, BP 120/80", "Platelets 123456 /µL", "Hb 14.2 g/dL on 2026-01-02", "SpO2 98%", "14 days, pain 7/10", "12 25 45 12 60 mg", "since 2026-12-15"} {
		if got, _ := mask.Text(s); got != s {
			t.Errorf("changed quantity %q", s)
		}
	}
}
func TestNestedOverlap(t *testing.T) {
	m := New("CL-76231", "CL-76231@example.invalid")
	b, count, err := m.JSON([]byte(`{"entries":[{"note":"CL-76231@example.invalid"}],"historyRevision":9007199254740993,"text":"MRN: CL-76231","id":"a1"}`))
	if err != nil || !json.Valid(b) || count != 2 || strings.Contains(string(b), "CL-") || !strings.Contains(string(b), "9007199254740993") {
		t.Fatalf("nested redaction %s %v %d", b, err, count)
	}
}

func TestLabelledMobileIdentifier(t *testing.T) {
	mask := New()
	for _, id := range []string{"55ad8257-94dc-4088-ae2a-84b73e96f2ae", "ef4c6a82-4b4c-4115-b19a-d8df6b7ace04"} {
		for _, prefix := range []string{"Synthetic timing question ", "Synthetic timing question trial 1 attempt 0 "} {
			in := prefix + "mobile " + id
			got, spans := mask.Text(in)
			if got != prefix+Placeholder || len(spans) != 1 || spans[0].Start != len(prefix) || spans[0].End != len(in) {
				t.Errorf("masked %q as %q with spans %+v", in, got, spans)
			}
		}
	}
}
