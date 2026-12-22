package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLocalPrivateWorkspace(t *testing.T) {
	existing := t.TempDir()
	sentinel := filepath.Join(existing, "keep")
	if err := os.WriteFile(sentinel, []byte("unchanged"), 0600); err != nil {
		t.Fatal(err)
	}
	if control(existing, []string{"uninstall"}) == nil || read(sentinel) != "unchanged" {
		t.Fatal("unowned root was affected")
	}
	for _, bad := range []string{"..", "native-../../test", "", "native-" + strings.Repeat("0", 31)} {
		if _, err := openWorkspace(existing, bad); err == nil {
			t.Fatal("invalid workspace")
		}
	}
	if err := replace(filepath.Join(existing, "format"), []byte(marker)); err != nil {
		t.Fatal(err)
	}
	if control(existing, []string{"uninstall"}) == nil || read(sentinel) != "unchanged" {
		t.Fatal("unrelated files removed")
	}
}
func TestLocalNeverInheritsProvider(t *testing.T) {
	t.Setenv("OPENAI_API_KEY", "synthetic-test")
	t.Setenv("PGPASSWORD", "synthetic-test")
	t.Setenv("CLINICAL_PUBLIC_ORIGIN", "synthetic-test")
	w := workspace{root: t.TempDir(), Web: 18440, Postgres: 18441}
	for _, app := range []string{"healthctl", "postgres", "pg_dump", "initdb"} {
		if strings.Contains(strings.Join(w.command(app).Env, " "), "synthetic-test") {
			t.Fatal("inherited private connection")
		}
	}
}

func TestIncompleteBundle(t *testing.T) {
	dir := t.TempDir()
	if err := checkBundle(dir); err == nil || strings.Contains(err.Error(), dir) {
		t.Fatal("missing files overlooked or path leaked")
	}
	if availableBytes(dir) == 0 || physicalMemory() == 0 {
		t.Fatal("missing disk or memory observation")
	}
	if control(filepath.Join(dir, "absent"), []string{"preflight", "extra"}) == nil {
		t.Fatal("unexpected argument")
	}
	if files, err := os.ReadDir(dir); err != nil || len(files) > 0 {
		t.Fatal("check created a workspace")
	}
}
