package privacy

import (
	"strings"
	"testing"
)

func TestRegionalIdentifierShapes(t *testing.T) {
	// Include mixed scripts and both narrow and ordinary spacing. No source
	// offsets should be measured in the length of the normalized string.
	for _, zero := range []rune{'0', '०', '০', '੦', '૦', '୦', '௦', '౦', '೦', '൦', '٠', '۰', '๐', '０'} {
		translate := func(s string) string {
			return strings.Map(func(r rune) rune {
				if r >= '0' && r <= '9' {
					return zero + (r - '0')
				}
				return r
			}, s)
		}
		for _, value := range []string{"0123  4567  8901", "01-2345-6789-0123", "0123456789", "ABCDE0123F", "Date of birth: 28/02/1988", "PIN 123456", "0123 4567 8901"} {
			target := translate(value)
			prefix := "संदर्भ · "
			tail := " · " + translate("120/80 mmHg · 3.5 mg/dL")
			safe, spans := New().Text(prefix + target + tail)
			if safe != prefix+Placeholder+tail || len(spans) != 1 || spans[0] != (Span{len(prefix), len(prefix) + len(target)}) {
				t.Errorf("U+%04X %q became %q %v", zero, value, safe, spans)
			}
		}
	}
}

func TestDocumentIdentifierLayouts(t *testing.T) {
	for _, s := range []string{
		"DOB: July 14, 1989", "Date of birth: 1989 / 07 / 14", "D.O.B. 14-Jul-1989", "Birth date: 14th July 1989", "DOB 14. 07. 1989",
		"1234\t5678\t9012", "12  3456  7890  1234", "1234 - 5678 - 9012", "01234\t56789",
		"PAN: ABCDE 1234 F", "Aadhaar: 0123  4567  8901", "ABHA number: 01  2345  6789  0123", "Mobile: +91  98765  43210",
		"Phone: (012)  345-6789", "Postal code: 123  456",
	} {
		tail := " · 112/75 · 14.2 g/dL · 38 °C"
		got, spans := New().Text(s + tail)
		if got != Placeholder+tail || len(spans) != 1 || spans[0] != (Span{0, len(s)}) {
			t.Errorf("layout %q became %q %v", s, got, spans)
		}
	}
}

func TestPreserveMeasurementLayouts(t *testing.T) {
	for _, s := range []string{"Platelets ১২০০০০ /µL", "BP ૧૨૦/૮૦ mmHg", "116  125  132 mg/dL", "12.34  56.78  90.12", "12 mg · 1000 mg · 1000 mg · 1000 mg", "14 July 1989", "July 14, 1989", "Collected on 1989 / 07 / 14", "2026-01-02 15:23", "Recorded 14-07-1989, 5.6 mg/dL", "BP 120 / 80 mmHg", "Dose 0123\n4567\n8901", "2  34  56  78  90 mg", "1234\n5678\n9012 per day"} {
		got, spans := New().Text(s)
		if got != s || len(spans) != 0 {
			t.Errorf("changed %q to %q", s, got)
		}
	}
}

func TestGroupedQuantityAndUnit(t *testing.T) {
	for _, s := range []string{"Total 1000 g", "water 1500 mL", "Walks 1200 m daily", "Fever 1000 h", "Total १००० g", "Pulse 0123 s", "Total 2000 L", "Daily 2500 U"} {
		if got, spans := New().Text(s); got != s || len(spans) != 0 {
			t.Errorf("%q masked as %q", s, got)
		}
	}
}
func TestLabelAndContact(t *testing.T) {
	for _, value := range []string{"PAN ABCDE 0123 G", "PAN abcde  0123 m", "ABCDE0123G", "ABHA 12-3456-7890-1234", "Mobile +91-01234-56789", "Aadhaar 1234 5678 9012", "Name A\u0301sha    R."} {
		got, spans := New("Name Ásha R.").Text(value)
		if got != Placeholder || len(spans) != 1 || spans[0].End != len(value) {
			t.Errorf("unmasked %q as %q", value, got)
		}
	}
}
