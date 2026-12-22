// Package printtools verifies the packaged Windows text readers before
// selecting any local executable. It never falls back to a PATH search.
package printtools

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

var Missing = errors.New("The packaged PDF or English print reader is unavailable. Check the verified application copy or paste text instead.")
var required = []string{
	"bin/pdfinfo.exe", "bin/pdftotext.exe", "bin/pdftoppm.exe", "bin/pdfimages.exe", "bin/tesseract.exe",
	"tessdata/eng.traineddata", "tessdata/configs/tsv", "notices/Poppler.txt", "notices/Tesseract.txt",
	"notices/Leptonica.txt", "notices/English.txt", "versions.json",
}

// Inventory matches the packager's sorted, compact JSON of relative names
// and file digests. An extra library, a missing notice or a link invalidates
// the entire reader component, without making saved histories inaccessible.
func Inventory(root string) (string, error) {
	if !filepath.IsAbs(root) {
		return "", Missing
	}
	files := map[string]string{}
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return Missing
		}
		if entry.IsDir() {
			return nil
		}
		info, err := entry.Info()
		if err != nil || !info.Mode().IsRegular() {
			return Missing
		}
		name, err := filepath.Rel(root, path)
		if err != nil {
			return Missing
		}
		name = filepath.ToSlash(name)
		if strings.ContainsAny(name, "<>&\\") {
			return Missing
		}
		for _, r := range name {
			if r < 32 || r > 126 {
				return Missing
			}
		}
		file, err := os.Open(path)
		if err != nil {
			return Missing
		}
		h := sha256.New()
		n, err := io.Copy(h, file)
		if file.Close() != nil || err != nil || n != info.Size() {
			return Missing
		}
		files[name] = hex.EncodeToString(h.Sum(nil))
		return nil
	})
	if err != nil {
		return "", Missing
	}
	empty := sha256.Sum256(nil)
	for _, name := range required {
		if files[name] == "" || files[name] == hex.EncodeToString(empty[:]) {
			return "", Missing
		}
	}
	raw, err := json.Marshal(files)
	if err != nil {
		return "", Missing
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:]), nil
}

func Resolve(root, tool string, args []string) (string, []string, error) {
	switch tool {
	case "pdfinfo", "pdftotext", "pdftoppm", "pdfimages":
	case "tesseract":
		if len(args) < 2 {
			return "", nil, Missing
		}
		tess := filepath.Join(root, "tessdata")
		args = append([]string{args[0], args[1], "--tessdata-dir", tess}, args[2:]...)
	default:
		return "", nil, Missing
	}
	path := filepath.Join(root, "bin", tool+".exe")
	info, err := os.Lstat(path)
	if !filepath.IsAbs(path) || err != nil || !info.Mode().IsRegular() {
		return "", nil, Missing
	}
	return path, args, nil
}
