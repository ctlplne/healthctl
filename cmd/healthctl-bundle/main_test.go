package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ctlplne/healthctl/internal/offline"
)

func TestOfflineStage(t *testing.T) {
	src := t.TempDir()
	key, signer, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	public := hex.EncodeToString(key)
	payload := []byte("fictional build")
	if p := os.Getenv("HEALTHCTL_QA_DMG"); p != "" {
		payload, err = os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
	}
	checksum := fmt.Sprintf("%x", sha256.Sum256(payload))
	now := time.Now().UTC()
	put := func(name string, b []byte) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(src, name), b, 0600); err != nil {
			t.Fatal(err)
		}
	}
	pack := func(files ...offline.Component) {
		m := offline.Manifest{Format: offline.Schema, Channel: "engineering", Platform: "darwin-arm64", Revision: strings.Repeat("a", 40), Sequence: 2, ValidFrom: now.Add(-time.Hour), Expires: now.Add(time.Hour), Files: files}
		raw, err := json.Marshal(m)
		if err != nil {
			t.Fatal(err)
		}
		put("release.json", raw)
		put("release.sig", ed25519.Sign(signer, raw))
	}
	file := offline.Component{Name: "Preview.dmg", Bytes: int64(len(payload)), SHA256: checksum}
	pack(file)
	put(file.Name, payload)
	put("unlisted.txt", []byte("extra"))
	dest := filepath.Join(t.TempDir(), "staged")
	verify := func() {
		t.Helper()
		if _, err := offline.Stage(src, dest, public, "engineering", "darwin-arm64", 1, now); err == nil {
			t.Fatal("unexpected acceptance")
		}
	}
	if _, err := offline.Stage(src, dest, public, "engineering", "darwin-arm64", 1, now); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dest, "unlisted.txt")); !os.IsNotExist(err) {
		t.Fatal("unlisted component staged")
	}
	verify()
	t.Logf("ephemeral fixture key verified %d bytes, SHA256 %s", len(payload), checksum)
	dest = filepath.Join(t.TempDir(), "staged")
	for _, test := range []struct {
		key, channel, platform string
		after                  int64
		at                     time.Time
	}{
		{public, "engineering", "darwin-arm64", 2, now}, {public, "clinical", "darwin-arm64", 1, now}, {public, "engineering", "windows-amd64", 1, now},
		{public, "engineering", "darwin-arm64", 1, now.Add(time.Hour)}, {public, "engineering", "darwin-arm64", 1, now.Add(-2 * time.Hour)},
		{strings.Repeat("0", 64), "engineering", "darwin-arm64", 1, now},
	} {
		if _, err := offline.Stage(src, dest, test.key, test.channel, test.platform, test.after, test.at); err == nil {
			t.Fatal("unexpected acceptance")
		}
	}
	put("release.sig", []byte("bad"))
	verify()
	pack(file, file)
	verify()
	for _, name := range []string{"../Preview.dmg", "NUL.dmg", "release.json", "other:stream"} {
		pack(offline.Component{Name: name, Bytes: file.Bytes, SHA256: file.SHA256})
		verify()
	}
	pack(file)
	payload[0] ^= 1
	put(file.Name, payload)
	verify()
	if _, err := os.Stat(dest); !os.IsNotExist(err) {
		t.Fatal("failure exposed an update")
	}
}

func TestPrepareDelivery(t *testing.T) {
	now := time.Now()
	key, signer, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	for _, channel := range []string{"software", "content"} {
		t.Run(channel, func(t *testing.T) {
			src := t.TempDir()
			write := func(name string, data []byte) {
				if err := os.WriteFile(filepath.Join(src, name), data, 0600); err != nil {
					t.Fatal(err)
				}
			}
			write("preview.txt", []byte("fictional"))
			write("private.txt", []byte("unlisted"))
			revision := strings.Repeat("b", 40)
			prepare := func(files ...string) error {
				return offline.Prepare(src, "linux-arm64", channel, revision, 5, now, now.Add(time.Hour), files)
			}
			for _, invalid := range [][]string{nil, {"missing.txt"}, {"../preview.txt"}, {"NUL.txt"}, {"preview.txt", "PREVIEW.txt"}, {"release.sig"}} {
				if err := prepare(invalid...); err == nil {
					t.Fatalf("bad selection %v", invalid)
				}
			}
			if err := prepare("preview.txt"); err != nil {
				t.Fatal(err)
			}
			if err := prepare("preview.txt"); err == nil {
				t.Fatal("replaced existing inventory")
			}
			raw, err := os.ReadFile(filepath.Join(src, "release.json"))
			if err != nil {
				t.Fatal(err)
			}
			dst := filepath.Join(t.TempDir(), "staged")
			stage := func() (offline.Manifest, error) {
				return offline.Stage(src, dst, hex.EncodeToString(key), channel, "linux-arm64", 4, now)
			}
			if _, err := stage(); err == nil {
				t.Fatal("unsigned contents staged")
			}
			write("release.sig", ed25519.Sign(signer, raw))
			m, err := stage()
			if err != nil || m.Revision != revision || len(m.Files) != 1 || m.Files[0].Name != "preview.txt" {
				t.Fatalf("wrong inventory: %v", err)
			}
			if _, err := os.Stat(filepath.Join(dst, "private.txt")); !os.IsNotExist(err) {
				t.Fatal("selected unrelated file")
			}
		})
	}
}
