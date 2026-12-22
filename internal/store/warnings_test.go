package store

import (
	"testing"

	"github.com/ctlplne/healthctl/internal/clinical"
)

func TestListWarning(t *testing.T) {
	lang := clinical.Warning{Active: true, Level: "check", Rule: "unread_language"}
	prior := clinical.Warning{Active: false, Level: "emergency"}
	check := clinical.Warning{Active: true, Level: "check", Rule: "reported_yellow_eyes"}
	for _, tc := range []struct {
		name, want string
		rows       []clinical.Warning
	}{
		{"cleared", "", []clinical.Warning{prior}},
		{"language only", "language", []clinical.Warning{prior, lang}},
		{"check first", "check", []clinical.Warning{check, lang}},
		{"language first", "check", []clinical.Warning{lang, check}},
		{"legacy", "emergency", []clinical.Warning{lang, {Active: true}, prior}},
		{"explicit", "emergency", []clinical.Warning{check, {Active: true, Level: "emergency", LanguageQuote: "unread"}, lang}},
		{"unexpected level", "emergency", []clinical.Warning{{Active: true, Level: "unknown"}, check}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := listWarning(tc.rows); got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}
