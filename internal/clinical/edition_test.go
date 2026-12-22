package clinical

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestContentEdition(t *testing.T) {
	current := Inventory()
	if err := current.Validate(); err != nil || len(current.Files) != 30 || current.Digest != ContentFingerprint() {
		t.Fatal("invalid inventory", err)
	}
	same, err := current.Compare(Inventory())
	if err != nil || len(same) != 0 {
		t.Fatal("identical editions differ")
	}
	prior := Inventory()
	prior.Files[0].Status = contentReviewed
	prior.Files[0].ReviewedOn = "2026-12-01"
	prior.Files[1].ContentDigest = "sha256:" + strings.Repeat("a", 64)
	prior.Files[2].Path = "removed.json"
	prior.Files[3].Owner = "Other reviewer"
	if _, err := current.Compare(prior); err == nil {
		t.Fatal("changed inventory was not detected")
	}
	prior.Digest = prior.fingerprint()
	got, err := current.Compare(prior)
	if err != nil || len(got) != 5 {
		t.Fatalf("%v %+v", err, got)
	}
	for i, want := range []string{"review withdrawn", "content changed", "added", "file or scope changed", "removed"} {
		if got[i].Reason != want {
			t.Fatalf("%d: %s", i, got[i].Reason)
		}
	}
	if got[0].Previous.Status != contentReviewed || got[0].Current.Status != contentDevelopment || got[2].Previous != nil || got[4].Current != nil {
		t.Fatal("old or new state lost")
	}
	prior = Inventory()
	prior.Policy = "prior"
	prior.Digest = prior.fingerprint()
	changed, err := current.Compare(prior)
	if err != nil || len(changed) != len(current.Files) {
		t.Fatal("rule change must require broader reassessment")
	}
	for _, path := range []string{prior.Files[1].Path, "../outside.json", "/absolute.json", "control\n.json"} {
		prior.Files[0].Path = path
		prior.Digest = prior.fingerprint()
		if prior.Validate() == nil {
			t.Fatalf("accepted bad path %q", path)
		}
	}
	if Inventory().Files[0].Path != current.Files[0].Path {
		t.Fatal("shared inventory mutated")
	}
}

func TestContentEditionDisclosure(t *testing.T) {
	e := intake(t, "My eyes feel gritty after being outdoors for two hours.", true)
	if len(e.Warnings) == 0 || e.Warnings[0].ContentEdition != ContentFingerprint() {
		t.Fatal("absent warning provenance")
	}
	in := e.inputHistory("interview")
	b, err := json.Marshal(in)
	if err != nil || len(in.ActiveWarnings) == 0 || strings.Contains(string(b), ContentFingerprint()) || strings.Contains(string(b), "contentEdition") {
		t.Fatal("missing alert or leaked local metadata")
	}
	if e.RunningContent != "" || e.Warnings[0].ContentEdition != ContentFingerprint() {
		t.Fatal("input preparation mutated stored warning")
	}
	e.Warnings[0].ContentEdition = ""
	e.Warnings[0].PolicyVersion = "prior"
	r := e.Report()
	if r.RunningContent != ContentFingerprint() || r.Warnings[0].ContentEdition != "" || r.Warnings[0].PolicyVersion != "prior" || !r.Warnings[0].Active || e.RunningContent != "" {
		t.Fatal("read rewrote historical warning")
	}
}
