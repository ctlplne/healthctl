// Package offline verifies local, operator-signed release inventories. It
// has no network client and cannot launch or activate the staged files.
package offline

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

type Component struct {
	Name   string `json:"name"`
	Bytes  int64  `json:"bytes"`
	SHA256 string `json:"sha256"`
}
type Manifest struct {
	Format    string      `json:"format"`
	Channel   string      `json:"channel"`
	Platform  string      `json:"platform"`
	Revision  string      `json:"revision"`
	Sequence  int64       `json:"sequence"`
	ValidFrom time.Time   `json:"validFrom"`
	Expires   time.Time   `json:"expires"`
	Files     []Component `json:"files"`
}

const Schema = "healthctl/offline-1"

var invalid = errors.New("release validation failed. Keep the current installation and check the trusted key, target, sequence, time and file hashes")
var filename = regexp.MustCompile("^[a-zA-Z0-9][a-zA-Z0-9._-]{0,124}[a-zA-Z0-9]$")
var revision = regexp.MustCompile("^[0-9a-f]{40}$")
var hash = regexp.MustCompile("^[0-9a-f]{64}$")
var device = regexp.MustCompile("(?i)^(con|prn|aux|nul|com[1-9]|lpt[1-9])([.]|$)")

func read(dir *os.Root, name string, limit int64) ([]byte, error) {
	info, err := dir.Lstat(name)
	if err != nil || !info.Mode().IsRegular() || info.Size() > limit {
		return nil, invalid
	}
	f, err := dir.Open(name)
	if err != nil {
		return nil, invalid
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil || int64(len(data)) > limit {
		return nil, invalid
	}
	return data, nil
}
func inspect(dir *os.Root, key, channel, platform string, after int64, now time.Time, retired bool) (Manifest, []byte, []byte, error) {
	var m Manifest
	trusted, err := hex.DecodeString(key)
	if err != nil || len(trusted) != ed25519.PublicKeySize || after < 0 || !filename.MatchString(platform) || !filename.MatchString(channel) {
		return m, nil, nil, invalid
	}
	raw, err := read(dir, "release.json", 1<<20)
	if err != nil {
		return m, nil, nil, invalid
	}
	sig, err := read(dir, "release.sig", ed25519.SignatureSize)
	if err != nil || !ed25519.Verify(trusted, raw, sig) {
		return m, nil, nil, invalid
	}
	if err = json.Unmarshal(raw, &m); err != nil {
		return m, nil, nil, invalid
	}
	canonical, err := json.Marshal(m)
	if err != nil || !bytes.Equal(raw, canonical) || m.Format != Schema || m.Channel != channel || m.Platform != platform || m.Sequence <= after || !revision.MatchString(m.Revision) || m.ValidFrom.IsZero() || (!retired && (now.Before(m.ValidFrom) || !now.Before(m.Expires))) || len(m.Files) == 0 || len(m.Files) > 256 {
		return m, nil, nil, invalid
	}
	seen := map[string]bool{"release.json": true, "release.sig": true}
	for _, file := range m.Files {
		lower := strings.ToLower(file.Name)
		if !filename.MatchString(file.Name) || device.MatchString(file.Name) || seen[lower] || file.Bytes < 1 || file.Bytes > 100<<30 || !hash.MatchString(file.SHA256) {
			return m, nil, nil, invalid
		}
		seen[lower] = true
	}
	return m, raw, sig, nil
}

func Stage(src, dest, key, channel, platform string, after int64, now time.Time) (Manifest, error) {
	dir, err := os.OpenRoot(src)
	if err != nil {
		return Manifest{}, invalid
	}
	defer dir.Close()
	m, raw, sig, err := inspect(dir, key, channel, platform, after, now, false)
	if err != nil {
		return Manifest{}, invalid
	}
	if _, err = os.Lstat(dest); !os.IsNotExist(err) {
		return m, invalid
	}
	temp, err := os.MkdirTemp(filepath.Dir(dest), ".healthctl-update-")
	if err != nil {
		return m, invalid
	}
	defer os.RemoveAll(temp)
	for _, file := range m.Files {
		if err = copyVerified(dir, temp, file); err != nil {
			return m, invalid
		}
	}
	if os.WriteFile(filepath.Join(temp, "release.json"), raw, 0600) != nil || os.WriteFile(filepath.Join(temp, "release.sig"), sig, 0600) != nil {
		return m, invalid
	}
	if os.Rename(temp, dest) != nil {
		return m, invalid
	}
	return m, nil
}
func copyVerified(dir *os.Root, temp string, file Component) error {
	info, err := dir.Lstat(file.Name)
	if err != nil || !info.Mode().IsRegular() || info.Size() != file.Bytes {
		return invalid
	}
	src, err := dir.Open(file.Name)
	if err != nil {
		return invalid
	}
	defer src.Close()
	return writeVerified(src, temp, file)
}

func writeVerified(src io.Reader, temp string, file Component) error {
	out, err := os.OpenFile(filepath.Join(temp, file.Name), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return invalid
	}
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(out, h), io.LimitReader(src, file.Bytes+1))
	if err == nil {
		err = out.Sync()
	}
	if out.Close() != nil || err != nil || n != file.Bytes || hex.EncodeToString(h.Sum(nil)) != file.SHA256 {
		return invalid
	}
	return nil
}
