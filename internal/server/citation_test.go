package server

import (
	"github.com/ctlplne/healthctl/internal/evidence"
	"testing"
)

func TestSavedCitationEligibility(t *testing.T) {
	base := evidence.Collection{Status: "active", Usable: true, ContentHash: "expected"}
	passage := evidence.Passage{ManifestHash: "expected", Applicability: &evidence.Applicability{Scope: "general_education", MinAge: 18, MaxAge: 65}}
	for _, tc := range []struct {
		name   string
		change func(*evidence.Collection, *evidence.Passage)
		want   string
	}{
		{"current", func(*evidence.Collection, *evidence.Passage) {}, "active"},
		{"changed", func(c *evidence.Collection, _ *evidence.Passage) { c.ContentHash = "new" }, "unavailable"},
		{"expired", func(c *evidence.Collection, _ *evidence.Passage) { c.ReviewBlocked = true }, "unavailable"},
		{"inactive", func(c *evidence.Collection, _ *evidence.Passage) { c.Usable = false }, "unavailable"},
		{"withdrawn", func(c *evidence.Collection, _ *evidence.Passage) { c.Status = "withdrawn" }, "withdrawn"},
		{"retired", func(c *evidence.Collection, _ *evidence.Passage) { c.Status = "retired" }, "retired"},
		{"managed", func(c *evidence.Collection, _ *evidence.Passage) { c.Access = &evidence.Access{} }, "unavailable"},
		{"snapshot", func(_ *evidence.Collection, p *evidence.Passage) { p.License = &evidence.Access{} }, "unavailable"},
		{"missing population", func(_ *evidence.Collection, p *evidence.Passage) { p.Applicability = nil }, "population not verified"},
		{"missing hash", func(_ *evidence.Collection, p *evidence.Passage) { p.ManifestHash = "" }, "unavailable"},
	} {
		c, p := base, passage
		tc.change(&c, &p)
		if got := citationStatus(c, p, 44); got != tc.want {
			t.Errorf("%s: got %s, expected %s", tc.name, got, tc.want)
		}
	}
	if citationStatus(base, passage, 0) != "population not verified" || citationStatus(base, passage, 66) != "population not verified" {
		t.Fatal("old revision or outside age range treated as current")
	}
}
