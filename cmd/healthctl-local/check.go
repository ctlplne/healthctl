package main

import (
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/ctlplne/healthctl/internal/printtools"
)

var windowsReaderHash string

func checkBundle(folder string) error {
	if windowsReaderHash != "" {
		pin, err := printtools.Inventory(filepath.Join(folder, "reader"))
		if err != nil || pin != windowsReaderHash {
			return printtools.Missing
		}
	}
	suffix := ""
	if runtime.GOOS == "windows" {
		suffix = ".exe"
	}
	names := []string{"healthctl" + suffix, "ui/index.html", "preview.txt", "revision", "notices/native.spdx.json"}
	if runtime.GOOS == "darwin" {
		names = append(names, "healthctl-reader", "eng.traineddata", "notices/leptonica-license.txt", "notices/tesseract.txt")
	}
	for _, command := range []string{"initdb", "pg_ctl", "pg_dump", "pg_restore", "postgres", "psql", "createdb"} {
		names = append(names, "pgsql/bin/"+command+suffix)
	}
	for _, name := range names {
		info, err := os.Lstat(filepath.Join(folder, filepath.FromSlash(name)))
		if err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
			return errors.New("A required application, notice or database file is missing. Obtain a complete verified copy. Keep the existing workspace.")
		}
	}
	return verifyInventory(folder)
}

// Probe both addresses together. A successful check is a snapshot, not
// a reservation. Never contact a listener found on a saved port.
func probePorts(web, db int) bool {
	a, err := net.Listen("tcp4", net.JoinHostPort(host, fmt.Sprint(web)))
	if err != nil {
		return false
	}
	defer a.Close()
	b, err := net.Listen("tcp4", net.JoinHostPort(host, fmt.Sprint(db)))
	if err != nil {
		return false
	}
	b.Close()
	return true
}

func setupCheck(root string) (string, error) {
	if !filepath.IsAbs(root) {
		return "", invalid
	}
	if err := checkBundle(resources); err != nil {
		return "", err
	}
	revision, err := packagedRevision()
	if err != nil {
		return "", err
	}
	// Look up the existing parent filesystem without creating directories.
	parent := root
	for {
		_, err := os.Lstat(parent)
		if err == nil {
			break
		}
		if !os.IsNotExist(err) || filepath.Dir(parent) == parent {
			return "", invalid
		}
		parent = filepath.Dir(parent)
	}
	if parent == root && (!safeFolder(root) || read(filepath.Join(root, "format")) != marker) {
		return "", invalid
	}
	var web, db int
	state := "New workspace"
	if parent == root {
		file := filepath.Join(root, "active")
		if _, err := os.Lstat(file); err == nil {
			w, err := openWorkspace(root, read(file))
			if err != nil {
				return "", invalid
			}
			state = "Existing workspace"
			if !w.sameBuild(revision) {
				state += " · Update workspace required before opening with this app"
			}
			web, db = w.Web, w.Postgres
		} else if !os.IsNotExist(err) {
			return "", invalid
		}
	}
	bytes := availableBytes(parent)
	space := fmt.Sprintf("%.1f GiB free", float64(bytes)/(1<<30))
	if bytes < 1<<30 {
		space += ". Check storage and make at least 1 GiB available for setup. Large restores need more"
	}
	memory := "RAM unknown. Check system settings"
	if total := physicalMemory(); total > 0 {
		memory = fmt.Sprintf("%.1f GiB RAM", float64(total)/(1<<30))
	}
	ports := "Two loopback ports available"
	if !probePorts(web, db) {
		ports = "Local ports in use or blocked. If this workspace is already open, stop it and check again"
	}
	reader := "PDF, image reading and local speech are unavailable. Paste a transcription instead."
	if runtime.GOOS == "darwin" || windowsReaderHash != "" {
		reader = "PDF and English print readers are included. Local speech is unavailable."
	}
	lines := []string{
		fmt.Sprintf("%s · %s/%s · %d logical CPUs · %s", state, runtime.GOOS, runtime.GOARCH, runtime.NumCPU(), memory),
		"Application build " + revision[:12] + ". " + space + ". " + ports + ".",
		"Required files present. No GPU or model download is needed for fictional practice. " + reader + " A remote model needs internet access and can use plan quota or incur API charges.",
	}
	return strings.Join(lines, "\n\n"), nil
}
