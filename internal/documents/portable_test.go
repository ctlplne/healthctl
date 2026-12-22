package documents

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestTextOnlyPackage(t *testing.T) {
	prior := bundledReader
	t.Cleanup(func() { bundledReader = prior })
	bundledReader = "windows-text"
	for _, name := range []string{"tesseract", "pdfinfo", "pdftoppm", "pdfimages", "pdftotext"} {
		if _, _, err := readerCommand(name, nil); err == nil {
			t.Fatal("unexpected PATH fallback", name)
		}
	}
	if _, rows, err := Read(t.Context(), "report.txt", []byte("Fictional finding: Trace")); err != nil || len(rows) != 1 {
		t.Fatal("manual transcription unavailable", err)
	}
}

// Integration check for the staged Poppler and Tesseract CLI layout.
// The host specifies only the inventory hash of the synthetic fixture.
func TestPortablePrintReader(t *testing.T) {
	pin := os.Getenv("HEALTHCTL_FIXTURE_READER_SHA256")
	if pin == "" {
		t.Skip("use scripts/verify_print_tools.py with a staged reader image")
	}
	before, hash := bundledReader, windowsReaderHash
	t.Cleanup(func() { bundledReader = before; windowsReaderHash = hash })
	bundledReader, windowsReaderHash = "windows", pin
	pdf, err := os.ReadFile("/qa/fictional.pdf")
	if err != nil {
		t.Fatal(err)
	}
	preview, err := Preview(t.Context(), "pdf", pdf, 1)
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range []struct {
		name string
		body []byte
		ocr  bool
	}{{"fictional.pdf", pdf, false}, {"scanned.png", preview, true}} {
		started := time.Now()
		_, rows, err := Read(t.Context(), file.name, file.body)
		t.Logf("%s read in %v", file.name, time.Since(started))
		if err != nil {
			t.Fatal(err)
		}
		if file.ocr {
			src := filepath.Join(t.TempDir(), "original.png")
			if err := os.WriteFile(src, file.body, 0600); err != nil {
				t.Fatal(err)
			}
			original, err := recognize(t.Context(), src, false)
			if err != nil {
				t.Fatal(err)
			}
			var got, want []string
			for _, r := range rows {
				if !r.Uncertain {
					t.Fatal("OCR row became certain")
				}
				got = append(got, r.Original)
			}
			for _, line := range strings.Split(original, "\n") {
				if part := strings.TrimSpace(line); part != "" {
					want = append(want, part)
				}
			}
			if strings.Join(got, "\n") != strings.Join(want, "\n") {
				t.Fatal("plain text changed while obtaining coordinates")
			}
		}
		found := false
		for _, r := range rows {
			if r.Original == "Leukocyte esterase: Trace" {
				found = true
				if r.Uncertain != file.ocr || file.ocr && r.Region == nil {
					t.Fatalf("%s: uncertainty=%v want=%v, missing region=%v", file.name, r.Uncertain, file.ocr, r.Region == nil)
				}
			}
		}
		if !found {
			t.Fatalf("reference row missing for %s", file.name)
		}
	}
}
