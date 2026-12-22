package offline

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"os"
	"strings"
	"time"
)

// Prepare writes only an unsigned inventory for independent review.
// Select the exact basenames in a private staging area, never walk a tree
// or include presentation files, credentials or backups automatically.
func Prepare(source, platform, channel, revisionID string, sequence int64, now, expires time.Time, names []string) error {
	if !filename.MatchString(platform) || (channel != "software" && channel != "content") ||
		!revision.MatchString(revisionID) || sequence < 1 || now.IsZero() || !expires.After(now) || len(names) < 1 || len(names) > 256 {
		return invalid
	}
	info, err := os.Lstat(source)
	if err != nil || !info.IsDir() {
		return invalid
	}
	dir, err := os.OpenRoot(source)
	if err != nil {
		return invalid
	}
	defer dir.Close()
	seen := map[string]bool{"release.json": true, "release.sig": true}
	for name := range seen {
		if _, err := dir.Lstat(name); !os.IsNotExist(err) {
			return invalid
		}
	}
	m := Manifest{Format: Schema, Channel: channel, Platform: platform, Revision: revisionID, Sequence: sequence, ValidFrom: now.UTC(), Expires: expires.UTC()}
	for _, name := range names {
		lower := strings.ToLower(name)
		if seen[lower] || device.MatchString(name) || !filename.MatchString(name) {
			return invalid
		}
		seen[lower] = true
		item, err := dir.Lstat(name)
		if err != nil || !item.Mode().IsRegular() || item.Size() < 1 || item.Size() > 100<<30 {
			return invalid
		}
		file, err := dir.Open(name)
		if err != nil {
			return invalid
		}
		h := sha256.New()
		n, err := io.Copy(h, io.LimitReader(file, item.Size()+1))
		if file.Close() != nil || err != nil || n != item.Size() {
			return invalid
		}
		m.Files = append(m.Files, Component{Name: name, Bytes: n, SHA256: hex.EncodeToString(h.Sum(nil))})
	}
	content, err := json.Marshal(m)
	if err != nil {
		return invalid
	}
	out, err := dir.OpenFile("release.json", os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return invalid
	}
	_, err = out.Write(content)
	if err == nil {
		err = out.Sync()
	}
	if out.Close() != nil || err != nil {
		dir.Remove("release.json")
		return invalid
	}
	return nil
}
