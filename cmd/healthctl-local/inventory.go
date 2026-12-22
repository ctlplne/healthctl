package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"io/fs"
	"os"
	"path/filepath"
)

// Detect incomplete or mixed local copies. This compares the resource
// inventory, not the publisher identity or the platform signature.
func verifyInventory(folder string) error {
	var expected map[string]string
	if json.Unmarshal([]byte(read(filepath.Join(folder, "inventory.json"))), &expected) != nil || len(expected) == 0 {
		return mismatchedBuild
	}
	err := filepath.WalkDir(folder, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.Type()&os.ModeSymlink != 0 {
			return mismatchedBuild
		}
		if entry.IsDir() {
			return nil
		}
		if !entry.Type().IsRegular() {
			return mismatchedBuild
		}
		name, err := filepath.Rel(folder, path)
		if err != nil {
			return mismatchedBuild
		}
		name = filepath.ToSlash(name)
		if name == "inventory.json" {
			return nil
		}
		hash, ok := expected[name]
		if !ok {
			return mismatchedBuild
		}
		f, err := os.Open(path)
		if err != nil {
			return mismatchedBuild
		}
		h := sha256.New()
		_, err = io.Copy(h, f)
		if f.Close() != nil || err != nil || hex.EncodeToString(h.Sum(nil)) != hash {
			return mismatchedBuild
		}
		delete(expected, name)
		return nil
	})
	if err != nil || len(expected) != 0 {
		return mismatchedBuild
	}
	return nil
}
