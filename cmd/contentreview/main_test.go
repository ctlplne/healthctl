package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ctlplne/healthctl/internal/clinical"
)

// Signing works on a copy here: the real content files are never touched.
func TestSignAndUnsign(t *testing.T) {
	source, err := os.ReadFile(filepath.Join("..", "..", root, "pathways", "fever.json"))
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	t.Chdir(dir)
	path := filepath.Join(root, "pathways", "fever.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, source, 0o644); err != nil {
		t.Fatal(err)
	}
	for name, args := range map[string][3]string{
		"no reviewer":          {"pathways/fever.json", "", "2026-12-01"},
		"one-word reviewer":    {"pathways/fever.json", "Doctor", "2026-12-01"},
		"no date":              {"pathways/fever.json", "Dr A Example, REG 00000", ""},
		"a date in the future": {"pathways/fever.json", "Dr A Example, REG 00000", "2999-01-01"},
		"a path outside":       {"../../../etc/x.json", "Dr A Example, REG 00000", "2026-12-01"},
		"a missing file":       {"pathways/none.json", "Dr A Example, REG 00000", "2026-12-01"},
	} {
		if record(args[0], args[1], args[2], true) == nil {
			t.Errorf("sign accepted %s", name)
		}
	}
	if got, _ := os.ReadFile(path); string(got) != string(source) {
		t.Fatal("a refused sign-off changed the file")
	}
	if err := record("pathways/fever.json", `Dr A "Example", REG 00000`, "2026-12-01", true); err != nil {
		t.Fatal(err)
	}
	signed, _ := os.ReadFile(path)
	if err := clinical.CheckReview(signed); err != nil || !strings.Contains(string(signed), `"status": "reviewed"`) || !strings.Contains(string(signed), `Dr A \"Example\", REG 00000`) {
		t.Fatalf("signed file: %v", err)
	}
	before, _ := clinical.ContentDigest(source)
	if after, _ := clinical.ContentDigest(signed); after != before {
		t.Fatal("signing changed the content it signs")
	}
	// An edit after signing is caught.
	edited := strings.Replace(string(signed), `"label": "`, `"label": "Edited `, 1)
	if clinical.CheckReview([]byte(edited)) == nil {
		t.Fatal("an edit after sign-off still counts as reviewed")
	}
	if err := record("pathways/fever.json", "", "", false); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(path); string(got) != string(source) {
		t.Fatal("unsign did not restore the development file exactly")
	}
}
