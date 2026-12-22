package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ctlplne/healthctl/internal/clinical"
	"github.com/ctlplne/healthctl/internal/interchange"
)

func TestInventoryCommands(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "prior.json")
	var out bytes.Buffer
	if err := inspect([]string{"inventory"}, &out); err != nil {
		t.Fatal(err)
	}
	save := func(name string, b []byte) {
		if err := os.WriteFile(name, b, 0600); err != nil {
			t.Fatal(err)
		}
	}
	save(path, out.Bytes())
	out.Reset()
	if err := inspect([]string{"compare", path}, &out); err != nil || !strings.Contains(out.String(), `"reassess": []`) {
		t.Fatal(err)
	}
	e := clinical.Encounter{}
	e.ID = "private-visit"
	e.HistoryRevision = 1
	e.Warnings = []clinical.Warning{{Message: "private-message", PolicyVersion: clinical.PolicyVersion, ContentEdition: clinical.ContentFingerprint()}, {PolicyVersion: "legacy"}, {PolicyVersion: "other", ContentEdition: "sha256:" + strings.Repeat("1", 64)}}
	e.Assessments = []clinical.Assessment{{PolicyVersion: clinical.PolicyVersion, ContentEdition: clinical.ContentFingerprint()}, {PolicyVersion: "prior", ContentEdition: clinical.ContentFingerprint()}}
	r := e.Report()
	visit := filepath.Join(dir, "visit.json")
	for _, h := range []any{r, interchange.HistoryWithOrigins(r)} {
		b, err := json.Marshal(h)
		if err != nil {
			t.Fatal(err)
		}
		save(visit, b)
		out.Reset()
		if err = inspect([]string{"affected", path, visit}, &out); err != nil {
			t.Fatal(err)
		}
		var got impact
		if strings.Contains(out.String(), "private") || json.Unmarshal(out.Bytes(), &got) != nil || got != (impact{1, 1, 2, 1}) {
			t.Fatal("impact counts or privacy")
		}
	}
	save(visit, []byte("private-invalid"))
	if err := inspect([]string{"affected", path, visit}, &out); err == nil || strings.Contains(err.Error(), "private") {
		t.Fatal("bad export not rejected privately")
	}
	for _, raw := range []string{"{}", "null", strings.Repeat(" ", (1<<20)+1)} {
		save(path, []byte(raw))
		if err := inspect([]string{"compare", path}, &out); err == nil {
			t.Fatal("bad inventory accepted")
		}
	}
}
