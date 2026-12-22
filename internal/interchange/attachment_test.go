package interchange

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ctlplne/healthctl/internal/clinical"
)

func TestHealthDocument(t *testing.T) {
	b, who := syntheticABDM("carer")
	b.Demo = true
	b.Warnings = append(b.Warnings, clinical.Warning{Message: "Historic synthetic alert"})
	b.Outstanding = append(b.Outstanding, strings.Repeat("Synthetic text (sample) ", 240))
	doc, err := HealthDocument(b, who)
	if err != nil {
		t.Fatal(err)
	}
	entries := doc["entry"].([]resource)
	raw, err := json.Marshal(doc)
	if err != nil || !bytes.Contains(raw, []byte("Historic synthetic alert")) || !bytes.Contains(raw, []byte("419891008")) {
		t.Fatal(err)
	}
	attachment := entries[3]["resource"].(resource)["content"].([]resource)[0]["attachment"].(resource)
	pdf, err := base64.StdEncoding.DecodeString(attachment["data"].(string))
	if err != nil || len(pdf) != attachment["size"] || !bytes.HasPrefix(pdf, []byte("%PDF-1.4")) || bytes.Count(pdf, []byte("/Type /Page ")) < 2 {
		t.Fatal("attachment malformed", err)
	}
	if dir := os.Getenv("HEALTHCTL_FIXTURE_DIR"); dir != "" {
		for path, data := range map[string][]byte{"health-document.json": raw, "history.pdf": pdf} {
			if err = os.WriteFile(filepath.Join(dir, path), data, 0600); err != nil {
				t.Fatal(err)
			}
		}
	}
	if bin, err := exec.LookPath("pdftotext"); err == nil {
		cmd := exec.Command(bin, "-layout", "-", "-")
		cmd.Stdin = bytes.NewReader(pdf)
		text, err := cmd.Output()
		if err != nil {
			t.Fatal(err)
		}
		all := strings.Join(strings.Fields(string(text)), " ")
		for _, expected := range []string{"FICTIONAL EXERCISE", "ACTIVE - Synthetic urgent warning", "Previously shown - Historic synthetic alert", b.Notice, b.PreviewNotice, b.ModelGuidance, "Coverage and omissions"} {
			if !strings.Contains(all, expected) {
				t.Fatal("missing", expected)
			}
		}
	}
	b.Concern = "अंग"
	if _, err := HealthDocument(b, who); err == nil {
		t.Fatal("must not silently replace glyphs")
	}
	b.Concern = "sample"
	b.Confirmed = false
	if _, err := HealthDocument(b, who); err == nil {
		t.Fatal("unconfirmed attachment")
	}
}

func TestMeasurementsBundle(t *testing.T) {
	rows := []clinical.Observation{}
	for k, unit := range map[string]string{"height": "in", "weight": "lb", "blood_pressure": "mmHg", "glucose": "mg/dL", "temperature": "°F", "oxygen_saturation": "%", "pulse": "beats/min", "respiratory_rate": "breaths/min"} {
		value := "75.5"
		if k == "blood_pressure" {
			value = "120/80"
		}
		tm := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
		rows = append(rows, clinical.Observation{Kind: k, Unit: unit, Value: value, Author: "clinician:1", Recorded: tm, Measured: tm, Revision: len(rows) + 1})
	}
	doc, err := VitalBundle("test", true, rows)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"mm[Hg]", "[degF]", "[in_i]", "[lb_av]", "/min", "8480-6", "8462-4", "2708-6", "Glucose, specimen and method unspecified"} {
		if !bytes.Contains(raw, []byte(key)) {
			t.Fatal(key)
		}
	}
	if dir := os.Getenv("HEALTHCTL_FIXTURE_DIR"); dir != "" {
		if err = os.WriteFile(filepath.Join(dir, "measurements.json"), raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
}
