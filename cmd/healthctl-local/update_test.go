package main

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNativeUpdateDestination(t *testing.T) {
	dir := t.TempDir()
	root := filepath.Join(dir, "managed")
	child := filepath.Join(root, "old")
	if err := os.MkdirAll(child, 0700); err != nil {
		t.Fatal(err)
	}
	if err := checkDestination(root, filepath.Join(dir, "backup")); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"relative", root, filepath.Join(root, "backup"), filepath.Join(child, "backup"), filepath.Join(dir, "absent", "backup")} {
		if checkDestination(root, bad) == nil {
			t.Fatalf("accepted %q", bad)
		}
	}
	alias := filepath.Join(dir, "link")
	if os.Symlink(child, alias) == nil && checkDestination(root, filepath.Join(alias, "backup")) == nil {
		t.Fatal("a backup under a linked workspace would be lost during removal")
	}
}

func TestNativeRevisionMarker(t *testing.T) {
	w := workspace{root: t.TempDir()}
	a, b := strings.Repeat("a", 40), strings.Repeat("b", 40)
	if w.sameBuild(a) || w.sameBuild("") {
		t.Fatal("legacy workspace reused without migration")
	}
	if err := replace(w.path("revision"), []byte(a)); err != nil {
		t.Fatal(err)
	}
	if !w.sameBuild(a) || w.sameBuild(b) {
		t.Fatal("wrong version ownership")
	}
}

func TestNativeReplacementInventory(t *testing.T) {
	root := t.TempDir()
	body := []byte("fictional")
	name := filepath.Join(root, "sample")
	if err := replace(name, body); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(root, "inventory.json")
	if verifyInventory(root) == nil {
		t.Fatal("absent inventory accepted")
	}
	if err := replace(file, []byte(fmt.Sprintf(`{"sample":"%x"}`, sha256.Sum256(body)))); err != nil {
		t.Fatal(err)
	}
	if err := verifyInventory(root); err != nil {
		t.Fatal(err)
	}
	if err := replace(name, []byte("different")); err != nil {
		t.Fatal(err)
	}
	if verifyInventory(root) == nil {
		t.Fatal("mixed builds accepted")
	}
	if err := os.Remove(name); err != nil {
		t.Fatal(err)
	}
	if verifyInventory(root) == nil {
		t.Fatal("missing file accepted")
	}
	if err := replace(name, body); err != nil {
		t.Fatal(err)
	}
	if err := replace(filepath.Join(root, "extra"), body); err != nil {
		t.Fatal(err)
	}
	if verifyInventory(root) == nil {
		t.Fatal("additional executable accepted")
	}
}
