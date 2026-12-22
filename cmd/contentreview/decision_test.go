package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ctlplne/healthctl/internal/clinical"
)

// The signing round trip uses copied files. Simulate recompilation between
// sign and withdrawal without ever signing a repository file.
func record(file, reviewer, date string, sign bool) error {
	if !filepath.IsLocal(file) {
		return fmt.Errorf("invalid path")
	}
	inv := clinical.Inventory()
	raw, err := os.ReadFile(filepath.Join(root, file))
	if err != nil {
		return err
	}
	d := decision{Evidence: "test-decision", History: "test-history"}
	if err := os.MkdirAll(d.History, 0700); err != nil {
		return err
	}
	if err := os.WriteFile(d.Evidence, []byte("synthetic fixture only"), 0600); err != nil {
		return err
	}
	for i, f := range inv.Files {
		if f.Path == file {
			d.Digest = f.ContentDigest
			if !sign {
				inv.Files[i].FileDigest = fmt.Sprintf("sha256:%x", sha256.Sum256(raw))
			}
		}
	}
	return recordDecision(file, reviewer, date, sign, d, inv)
}

func TestPreserveScopedReview(t *testing.T) {
	const file = "pathways/fever.json"
	path := filepath.Join(root, file)
	original, err := os.ReadFile(filepath.Join("..", "..", path))
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())
	if err = os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(path, original, 0600); err != nil {
		t.Fatal(err)
	}
	inv := clinical.Inventory()
	d := decision{History: "history", Evidence: "scope"}
	var n int
	for i, f := range inv.Files {
		if f.Path == file {
			n = i
			d.Digest = f.ContentDigest
		}
	}
	attempt := func(x decision) error {
		return recordDecision(file, "Synthetic {Reviewer}", "2026-12-01", true, x, inv)
	}
	if attempt(d) == nil {
		t.Fatal("accepted absent evidence")
	}
	if err = os.WriteFile("scope", []byte("unit test only"), 0600); err != nil {
		t.Fatal(err)
	}
	if attempt(d) == nil {
		t.Fatal("accepted absent history directory")
	}
	if err = os.Mkdir("history", 0700); err != nil {
		t.Fatal(err)
	}
	wrong := d
	wrong.Digest = inv.Files[0].ContentDigest
	if attempt(wrong) == nil {
		t.Fatal("accepted mismatched form")
	}
	if b, _ := os.ReadFile(path); !bytes.Equal(original, b) {
		t.Fatal("failed sign changed file")
	}
	if err = attempt(d); err != nil {
		t.Fatal(err)
	}
	signed, err := os.ReadFile(path)
	if err != nil || !strings.Contains(string(signed), `"decisionDigest": "sha256:`) || clinical.CheckReview(signed) != nil {
		t.Fatal("missing signed reference")
	}
	if attempt(d) == nil || recordDecision(file, "", "", false, d, inv) == nil {
		t.Fatal("accepted replay or stale withdrawal")
	}
	inv.Files[n].FileDigest = fmt.Sprintf("sha256:%x", sha256.Sum256(signed))
	if err = os.WriteFile("scope", []byte("unit withdrawal only"), 0600); err != nil {
		t.Fatal(err)
	}
	if err = recordDecision(file, "", "", false, d, inv); err != nil {
		t.Fatal(err)
	}
	restored, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(restored, original) {
		t.Fatal("did not return to development")
	}
	paths, _ := filepath.Glob("history/*.json")
	if len(paths) != 2 {
		t.Fatal("missing history or history changed during a refused action")
	}
	var signedFirst, withdrew bool
	for _, p := range paths {
		info, err := os.Stat(p)
		if err != nil || info.Mode().Perm() != 0600 {
			t.Fatal("decision history permissions")
		}
		data, err := os.ReadFile(p)
		var saved struct {
			PreviousBytes, ProposedBytes []byte
			DecisionDigest               string
		}
		if err != nil || json.Unmarshal(data, &saved) != nil || !clinical.ValidContentFingerprint(saved.DecisionDigest) {
			t.Fatal("missing decision reference")
		}
		signedFirst = signedFirst || bytes.Equal(saved.PreviousBytes, original) && bytes.Equal(saved.ProposedBytes, signed)
		withdrew = withdrew || bytes.Equal(saved.PreviousBytes, signed) && bytes.Equal(saved.ProposedBytes, original)
	}
	if !signedFirst || !withdrew {
		t.Fatal("prior decision or withdrawal was lost")
	}
}
