package main

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ctlplne/healthctl/internal/offline"
)

func fixture(t *testing.T, channel string, at time.Time) (map[string][]byte, string, int64) {
	t.Helper()
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	m := offline.Manifest{Format: offline.Schema, Channel: channel, Platform: "linux-arm64", Revision: strings.Repeat("a", 40), Sequence: 3, ValidFrom: at.Add(-time.Minute), Expires: at.Add(time.Minute)}
	data := map[string][]byte{}
	var total int64
	for _, name := range []string{"exercise.txt", "instructions.txt"} {
		content := []byte("fictional file " + name)
		total += int64(len(content))
		data[name] = content
		m.Files = append(m.Files, offline.Component{Name: name, Bytes: int64(len(content)), SHA256: fmt.Sprintf("%x", sha256.Sum256(content))})
	}
	data["release.json"], err = json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	data["release.sig"] = ed25519.Sign(private, data["release.json"])
	return data, hex.EncodeToString(public), total
}

func TestMirror(t *testing.T) {
	for _, scenario := range []string{"software", "content", "partial", "trailing", "changed", "redirect", "untrusted-ca", "outdated", "limit", "signature", "different-platform", "different-channel", "unexpected-encoding", "canceled"} {
		t.Run(scenario, func(t *testing.T) {
			now := time.Now().UTC()
			channel := "software"
			if scenario == "content" {
				channel = "content"
			}
			data, key, size := fixture(t, channel, now)
			if scenario == "signature" {
				data["release.sig"][4] ^= 1
			}
			var payloads atomic.Int32
			s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				name := strings.TrimPrefix(r.URL.Path, "/private/v1/")
				content, ok := data[name]
				if r.Method != "GET" || !ok || r.URL.RawQuery != "" || r.Header.Get("Cookie") != "" || r.Header.Get("Authorization") != "" {
					t.Error("Unexpected mirror request")
					w.WriteHeader(http.StatusBadRequest)
					return
				}
				if strings.HasSuffix(name, ".txt") {
					payloads.Add(1)
				}
				if name == "instructions.txt" {
					switch scenario {
					case "partial":
						content = content[:len(content)-1]
					case "trailing":
						w.(http.Flusher).Flush()
						content = append(content, '!')
					case "changed":
						content = append([]byte{'?'}, content[1:]...)
					case "redirect":
						http.Redirect(w, r, "/must-not-be-requested", http.StatusFound)
						return
					case "unexpected-encoding":
						w.Header().Set("Content-Encoding", "gzip")
					}
				}
				_, _ = w.Write(content)
			}))
			defer s.Close()
			tmp := t.TempDir()
			ca := filepath.Join(tmp, "root.pem")
			if err := os.WriteFile(ca, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: s.Certificate().Raw}), 0600); err != nil {
				t.Fatal(err)
			}
			setup := transfer{mirror: s.URL + "/private/v1/", ca: ca, dest: filepath.Join(tmp, "new"), key: key, platform: "linux-arm64", channel: channel, after: 2, limit: size}
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			switch scenario {
			case "canceled":
				cancel()
			case "limit":
				setup.limit--
			case "outdated":
				setup.after = 3
			case "different-platform":
				setup.platform = "linux-amd64"
			case "different-channel":
				setup.channel = "content"
			case "untrusted-ca":
				setup.ca = ""
			}
			m, err := fetch(ctx, setup)
			if scenario == "software" || scenario == "content" {
				if err != nil || m.Channel != channel || m.Sequence != 3 || payloads.Load() != 2 {
					t.Fatalf("unexpected transfer %v", err)
				}
				// Re-stage with the actual offline verifier. No server or signer is needed.
				s.Close()
				dst := filepath.Join(tmp, "confirmed")
				if _, err := offline.Stage(setup.dest, dst, key, channel, setup.platform, 2, now); err != nil {
					t.Fatal(err)
				}
				for name, want := range data {
					got, err := os.ReadFile(filepath.Join(dst, name))
					if err != nil || string(got) != string(want) {
						t.Fatalf("mismatch in %s", name)
					}
				}
				return
			}
			if err == nil {
				t.Fatal("invalid transfer succeeded")
			}
			contents, err := os.ReadDir(tmp)
			if err != nil || len(contents) != 1 || contents[0].Name() != "root.pem" {
				t.Fatal("left files on failed transfer")
			}
			switch scenario {
			case "untrusted-ca", "signature", "limit", "different-platform", "different-channel", "outdated", "canceled":
				if payloads.Load() != 0 {
					t.Fatal("requested payload before checking inventory")
				}
			}
		})
	}
}

func TestMirrorConfiguration(t *testing.T) {
	for _, address := range []string{"", "http://example.invalid", "https://example.invalid/manual?query", "https://example.invalid/#v", "https://u@example.invalid", "https://example.invalid/one/../two", "https://example.invalid//two", "https://example.invalid/a%20b"} {
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		if _, err := fetch(ctx, transfer{mirror: address}); err != unavailable {
			t.Errorf("Unexpected result for %q", address)
		}
	}
}

func TestExpiryDuringDelivery(t *testing.T) {
	now := time.Now()
	data, key, size := fixture(t, "content", now)
	dir := t.TempDir()
	clock := now
	reader := func(name string, limit int64) (io.ReadCloser, error) {
		if name == "instructions.txt" {
			clock = now.Add(time.Minute)
		}
		return io.NopCloser(strings.NewReader(string(data[name]))), nil
	}
	if _, err := offline.StageDelivery(filepath.Join(dir, "delivery"), key, "content", "linux-arm64", 2, size, func() time.Time { return clock }, reader); err == nil {
		t.Fatal("accepted expired delivery")
	}
	files, err := os.ReadDir(dir)
	if err != nil || len(files) > 0 {
		t.Fatal("partial transfer left over")
	}
}
