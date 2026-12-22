package printtools

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestReaderTree(t *testing.T) {
	root := filepath.Join(t.TempDir(), "Portable reader")
	for _, name := range required {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		data := []byte("sample")
		if name == "versions.json" {
			data = []byte(`{"Poppler":"1.0","Tesseract":"2.0","Leptonica":"3.0"}`)
		}
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	pin, err := Inventory(root)
	if err != nil || pin != "2ad142366563ee68d3dbb6a0356645b651770572ac00526692f90f4fb03f8798" {
		t.Fatalf("different Python and Go inventories: %s %v", pin, err)
	}
	for _, reader := range []string{"pdfinfo", "pdftoppm", "pdftotext", "pdfimages", "tesseract"} {
		args := []string{"image file.png", "stdout", "-l", "eng", "--psm", "6", "tsv"}
		path, got, err := Resolve(root, reader, args)
		if err != nil || path != filepath.Join(root, "bin", reader+".exe") {
			t.Fatal(reader)
		}
		if reader == "tesseract" {
			if !slices.Equal(got, []string{"image file.png", "stdout", "--tessdata-dir", filepath.Join(root, "tessdata"), "-l", "eng", "--psm", "6", "tsv"}) {
				t.Fatal("incorrect OCR arguments")
			}
		} else if !slices.Equal(got, args) {
			t.Fatal("incorrect PDF arguments")
		}
	}
	if _, _, err := Resolve(root, "other", nil); err == nil {
		t.Fatal("unexpected tool")
	}
	if err := os.WriteFile(filepath.Join(root, "bin", "other.dll"), []byte("new"), 0600); err != nil {
		t.Fatal(err)
	}
	if updated, _ := Inventory(root); updated == pin {
		t.Fatal("extra component was ignored")
	}
	if err := os.Remove(filepath.Join(root, "bin", "pdfinfo.exe")); err != nil {
		t.Fatal(err)
	}
	if _, err := Inventory(root); err == nil {
		t.Fatal("incomplete inventory")
	}
	if _, _, err := Resolve(root, "pdfinfo", nil); err == nil {
		t.Fatal("missing component accepted")
	}
}
