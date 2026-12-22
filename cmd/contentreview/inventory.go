package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/ctlplne/healthctl/internal/clinical"
	"github.com/ctlplne/healthctl/internal/interchange"
)

func localFile(path string, limit int64) ([]byte, error) {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > limit {
		return nil, errors.New("expected a regular local file within the size limit")
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, errors.New("cannot open local file")
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil || int64(len(b)) > limit {
		return nil, errors.New("cannot read local file within the size limit")
	}
	return b, nil
}

func readInventory(path string) (clinical.ContentEdition, error) {
	var edition clinical.ContentEdition
	b, err := localFile(path, 1<<20)
	if err != nil {
		return edition, err
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if d.Decode(&edition) != nil || d.Decode(new(any)) != io.EOF {
		return edition, errors.New("invalid inventory file")
	}
	return edition, edition.Validate()
}

type impact struct {
	Warnings    int `json:"matchingWarnings"`
	Assessments int `json:"matchingAssessments"`
	Unknown     int `json:"unverified"`
	Different   int `json:"otherEdition"`
}

// A matching fingerprint identifies a cohort, not proof a particular rule fired.
// Do not echo private text, identifiers, paths or malformed input to the operator.
func checkImpact(old clinical.ContentEdition, raw []byte) (impact, error) {
	h, err := interchange.ReadHistory(raw)
	if err != nil {
		return impact{}, errors.New("invalid or unsupported local history export")
	}
	var r impact
	count := func(policy, digest string, matched *int) {
		switch {
		case digest == old.Digest && policy == old.Policy:
			*matched++
		case !clinical.ValidContentFingerprint(digest) || policy == "" || digest == old.Digest:
			r.Unknown++
		default:
			r.Different++
		}
	}
	for _, w := range h.Warnings {
		count(w.PolicyVersion, w.ContentEdition, &r.Warnings)
	}
	for _, a := range h.Assessments {
		count(a.PolicyVersion, a.ContentEdition, &r.Assessments)
	}
	return r, nil
}

func inspect(args []string, w io.Writer) error {
	current := clinical.Inventory()
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	switch {
	case len(args) == 1 && args[0] == "inventory":
		return enc.Encode(current)
	case len(args) == 2 && args[0] == "compare":
		old, err := readInventory(args[1])
		if err != nil {
			return err
		}
		changes, err := current.Compare(old)
		if err != nil {
			return err
		}
		return enc.Encode(map[string]any{"previous": old.Digest, "current": current.Digest, "previousPolicy": old.Policy, "currentPolicy": current.Policy, "reassess": changes})
	case len(args) == 3 && args[0] == "affected":
		old, err := readInventory(args[1])
		if err != nil {
			return err
		}
		raw, err := localFile(args[2], 32<<20)
		if err != nil {
			return err
		}
		counts, err := checkImpact(old, raw)
		if err != nil {
			return err
		}
		return enc.Encode(counts)
	default:
		return fmt.Errorf("use inventory, compare PRIOR.json or affected PRIOR.json HISTORY.json")
	}
}
