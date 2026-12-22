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

// These bytes are inert, synthetic files. Never discover a real model,
// download anything or launch a serving runtime in this test.
func TestModelInventory(t *testing.T) {
	for _, variant := range []string{"medgemma-2-e4b", "medgemma-2-26b-a4b"} {
		t.Run(variant, func(t *testing.T) {
			key, signer, err := ed25519.GenerateKey(rand.Reader)
			if err != nil {
				t.Fatal(err)
			}
			public := hex.EncodeToString(key)
			src, root := t.TempDir(), t.TempDir()
			now := time.Now().UTC()
			placeholder := strings.Repeat("f", 64)
			sha := func(data []byte) string { return fmt.Sprintf("%x", sha256.Sum256(data)) }
			plan := offline.ComparisonPlan{BaselineSHA256: placeholder, LoopbackPort: 8988, ServedModel: "fictional-model", Format: "healthctl/qualification-1", Variant: variant, WeightSource: "https://fictional.invalid/synthetic", WeightRevision: "example-1", Runtime: "inert", RuntimeSHA256: placeholder, TemplateSHA256: placeholder, Precision: "fixture", Quantization: "fixture", ContextTokens: 10, Concurrency: 1, Hardware: "synthetic", MemoryMiB: 1, CorpusSHA256: placeholder, ApprovalRecord: "example-approval"}
			put := func(folder, name string, raw []byte) offline.Component {
				t.Helper()
				if os.WriteFile(filepath.Join(folder, name), raw, 0600) != nil {
					t.Fatal(name)
				}
				return offline.Component{Name: name, Bytes: int64(len(raw)), SHA256: sha(raw)}
			}
			weight := []byte("inert QA fixture, not loadable")
			pack := func(p offline.ComparisonPlan, filename string) string {
				t.Helper()
				data, err := json.Marshal(p)
				if err != nil {
					t.Fatal(err)
				}
				m := offline.Manifest{Format: offline.Schema, Channel: variant, Platform: "linux-arm64", Revision: strings.Repeat("b", 40), Sequence: 3, ValidFrom: now.Add(-time.Hour), Expires: now.Add(time.Hour), Files: []offline.Component{
					put(src, "qualification.json", data), put(src, filename, weight),
				}}
				raw, err := json.Marshal(m)
				if err != nil {
					t.Fatal(err)
				}
				put(src, "release.json", raw)
				put(src, "release.sig", ed25519.Sign(signer, raw))
				return sha(raw)
			}
			attempt := func(pin string, pass bool) {
				t.Helper()
				err := offline.ModelInventory("import", src, root, public, variant, "linux-arm64", pin, 2, now)
				if (err == nil) != pass {
					t.Fatalf("expected import %t, got %v", pass, err)
				}
			}
			attempt(pack(plan, "run.sh"), false)
			p := plan
			p.ApprovalRecord = ""
			attempt(pack(p, "test.gguf"), false)
			p = plan
			p.WeightSource = "https://fictional.invalid/test?token=placeholder"
			attempt(pack(p, "test.gguf"), false)
			p = plan
			p.Variant = "other"
			attempt(pack(p, "test.gguf"), false)
			p = plan
			p.ContextTokens = 0
			attempt(pack(p, "test.gguf"), false)
			pin := pack(plan, "test.gguf")
			attempt(placeholder, false)
			if offline.ModelInventory("import", src, root, public, variant, "linux-arm64", pin, 3, now) == nil {
				t.Fatal("sequence reused")
			}
			if offline.ModelInventory("import", src, root, public, variant, "linux-arm64", pin, 0, now.Add(2*time.Hour)) == nil {
				t.Fatal("expired")
			}
			if offline.ModelInventory("import", src, root, public, variant, "darwin-arm64", pin, 0, now) == nil {
				t.Fatal("wrong target")
			}
			if ents, _ := os.ReadDir(root); len(ents) != 0 {
				t.Fatal("failure exposed a staged file")
			}
			attempt(pin, true)
			attempt(pin, false)
			installed := filepath.Join(root, variant+"-"+pin)
			check := func(action string, pass bool, at time.Time) {
				t.Helper()
				err := offline.ModelInventory(action, "", root, public, variant, "linux-arm64", pin, -1, at)
				if (err == nil) != pass {
					t.Fatal(action, err)
				}
			}
			check("verify", true, now)
			for _, tc := range []struct {
				source, dataset, baseline string
				at                        time.Time
				ok                        bool
			}{
				{strings.Repeat("b", 40), placeholder, placeholder, now, true},
				{"other", placeholder, placeholder, now, false},
				{strings.Repeat("b", 40), "other", placeholder, now, false},
				{strings.Repeat("b", 40), placeholder, "other", now, false},
				{strings.Repeat("b", 40), placeholder, placeholder, now.Add(2 * time.Hour), false},
			} {
				actual, err := offline.ComparisonSettings(root, public, variant, "linux-arm64", pin, tc.source, tc.dataset, tc.baseline, tc.at)
				if (err == nil) != tc.ok || tc.ok && actual != plan {
					t.Fatal("plan binding", tc.ok, err)
				}
			}
			put(installed, "test.gguf", []byte("tampered"))
			check("verify", false, now)
			check("remove", false, now)
			put(installed, "test.gguf", weight)
			put(installed, "foreign.txt", []byte("must remain"))
			check("remove", false, now)
			if err = os.Remove(filepath.Join(installed, "foreign.txt")); err != nil {
				t.Fatal(err)
			}
			check("verify", false, now.Add(2*time.Hour))
			check("remove", true, now.Add(2*time.Hour))
			if _, err = os.Lstat(installed); !os.IsNotExist(err) {
				t.Fatal("still installed")
			}
			if _, err = os.Stat(filepath.Join(src, "test.gguf")); err != nil {
				t.Fatal("source was touched")
			}
		})
	}
}
