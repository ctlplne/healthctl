package offline

import (
	"crypto/ed25519"
	"io"
	"os"
	"path/filepath"
	"time"
)

// StageDelivery verifies an operator-requested transfer. The application and
// the disconnected installer have no fetcher. Only the separate transfer
// command supplies one. Inspect the signed inventory before opening any
// component, and check the approval window again at the end of the transfer.
func StageDelivery(dest, key, channel, platform string, after, maxBytes int64, now func() time.Time, open func(string, int64) (io.ReadCloser, error)) (Manifest, error) {
	if (channel != "software" && channel != "content") || !hash.MatchString(key) || !filename.MatchString(platform) || maxBytes < 1 || after < 0 {
		return Manifest{}, invalid
	}
	if _, err := os.Lstat(dest); !os.IsNotExist(err) {
		return Manifest{}, invalid
	}
	temp, err := os.MkdirTemp(filepath.Dir(dest), ".healthctl-incoming-")
	if err != nil {
		return Manifest{}, invalid
	}
	defer os.RemoveAll(temp)
	for _, meta := range []struct {
		name  string
		limit int64
	}{{"release.json", 1 << 20}, {"release.sig", ed25519.SignatureSize}} {
		body, err := open(meta.name, meta.limit)
		if err != nil {
			return Manifest{}, invalid
		}
		data, err := io.ReadAll(io.LimitReader(body, meta.limit+1))
		if body.Close() != nil || err != nil || int64(len(data)) > meta.limit || os.WriteFile(filepath.Join(temp, meta.name), data, 0600) != nil {
			return Manifest{}, invalid
		}
	}
	dir, err := os.OpenRoot(temp)
	if err != nil {
		return Manifest{}, invalid
	}
	m, _, _, err := inspect(dir, key, channel, platform, after, now(), false)
	dir.Close()
	if err != nil {
		return Manifest{}, invalid
	}
	remaining := maxBytes
	for _, f := range m.Files {
		if f.Bytes > remaining {
			return Manifest{}, invalid
		}
		remaining -= f.Bytes
	}
	for _, f := range m.Files {
		body, err := open(f.Name, f.Bytes)
		if err != nil {
			return Manifest{}, invalid
		}
		err = writeVerified(body, temp, f)
		if body.Close() != nil || err != nil {
			return Manifest{}, invalid
		}
	}
	at := now()
	if at.Before(m.ValidFrom) || !at.Before(m.Expires) {
		return Manifest{}, invalid
	}
	if _, err := os.Lstat(dest); !os.IsNotExist(err) || os.Rename(temp, dest) != nil {
		return Manifest{}, invalid
	}
	return m, nil
}
