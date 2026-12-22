package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/ctlplne/healthctl/internal/clinical"
)

// The maintainer is responsible for verifying the signed record. Only its
// digest goes into a reviewed file. Keep private records out of source control.
type decision struct {
	Digest   string
	Evidence string
	History  string
}

func (d decision) check(file string, raw []byte, inventory clinical.ContentEdition) (string, error) {
	observed := fmt.Sprintf("sha256:%x", sha256.Sum256(raw))
	for _, row := range inventory.Files {
		if row.Path != file {
			continue
		}
		if row.FileDigest != observed || row.ContentDigest != d.Digest {
			return "", fmt.Errorf("review target differs from the compiled inventory or supplied digest")
		}
		evidence, err := localFile(d.Evidence, 32<<20)
		if err != nil || len(bytes.TrimSpace(evidence)) == 0 {
			return "", fmt.Errorf("supply a nonempty local decision record")
		}
		return fmt.Sprintf("sha256:%x", sha256.Sum256(evidence)), nil
	}
	return "", fmt.Errorf("target is outside the clinical inventory")
}

// Preserve the old bytes before attempting a replacement. An interrupted
// write can leave an unused snapshot, never an overwritten prior decision.
func (d decision) preserve(file, evidence string, before, after []byte, priorEdition string) error {
	info, err := os.Lstat(d.History)
	if err != nil || !info.IsDir() || info.Mode().Perm()&0077 != 0 {
		return fmt.Errorf("use an existing private history directory with mode 0700")
	}
	path, err := os.CreateTemp(d.History, "review-*.json")
	if err != nil {
		return err
	}
	enc := json.NewEncoder(path)
	err = enc.Encode(struct {
		When           time.Time `json:"when"`
		Path           string    `json:"path"`
		PriorEdition   string    `json:"priorEdition"`
		EvidenceDigest string    `json:"decisionDigest"`
		Previous       []byte    `json:"previousBytes"`
		Proposed       []byte    `json:"proposedBytes"`
	}{time.Now().UTC(), file, priorEdition, evidence, before, after})
	if err == nil {
		err = path.Sync()
	}
	if closeErr := path.Close(); err == nil {
		err = closeErr
	}
	return err
}

func replaceContent(path string, before, after []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".review-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err = tmp.Write(after); err == nil {
		err = tmp.Sync()
	}
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	actual, err := localFile(path, 1<<20)
	if err != nil || !bytes.Equal(before, actual) {
		return fmt.Errorf("file changed during review")
	}
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if err = os.Chmod(tmp.Name(), info.Mode().Perm()); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
