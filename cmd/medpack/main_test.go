package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestStagingCommand(t *testing.T) {
	const base = "../../internal/medicines/testdata/"
	for _, profile := range []string{"cdci", "onc", "dailymed", "local"} {
		t.Run(profile, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "pack.json")
			args := []string{profile, base + profile + ".json", base + profile + ".csv"}
			if profile == "dailymed" {
				args = append(args, base+"dailymed.xml")
			}
			if profile == "local" {
				args = []string{base + "cdci.json", base + "cdci.csv"}
			}
			args = append(args, path)
			if err := run(args); err != nil {
				t.Fatal(err)
			}
			fi, err := os.Stat(path)
			if err != nil || fi.Mode().Perm()&0077 != 0 || fi.Size() == 0 {
				t.Fatal("missing private staged pack")
			}
			before, _ := os.ReadFile(path)
			if run(args) == nil {
				t.Fatal("overwrote output")
			}
			after, _ := os.ReadFile(path)
			if !bytes.Equal(before, after) {
				t.Fatal("changed original")
			}
		})
	}
	path := filepath.Join(t.TempDir(), "invalid.json")
	for _, args := range [][]string{nil, {"missing", "unknown", "unknown", path}, {"onc", base + "onc.json", base + "cdci.csv", path}, {"dailymed", base + "dailymed.json", base + "dailymed.csv", path}} {
		if run(args) == nil {
			t.Fatal("invalid arguments")
		}
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatal("wrote failed pack")
		}
	}
}
