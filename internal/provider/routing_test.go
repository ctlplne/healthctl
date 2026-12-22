package provider

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestSiteDispatchPolicy(t *testing.T) {
	c, _ := newFixtureClient(t)
	cfg := Config{Kind: "openai", Model: "fictional-model", Structured: "native"}
	path := filepath.Join(t.TempDir(), "policy.json")
	region := "test-region"
	grant := taskGrant{Config: cfg, Returned: "exact-returned-model", Tasks: []string{"probe", "interview"}}
	policy := routeFile{Format: "healthctl/routing-1", Region: region, Expires: time.Now().Add(time.Hour), Grants: []taskGrant{grant}}
	install := func(f routeFile, binding string) string {
		raw, err := json.Marshal(f)
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(path, raw, 0600); err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256(raw)
		digest := hex.EncodeToString(sum[:])
		c.ConfigureRouting("restricted", path, digest, binding)
		return digest
	}
	calls := 0
	retire := false
	c.fixtureTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		if retire {
			if err := os.WriteFile(path, []byte("{}"), 0600); err != nil {
				t.Fatal(err)
			}
			return response(503, ""), nil
		}
		return response(200, envelope("openai", proposal)), nil
	})
	generate := func(task string) (Metadata, error) {
		_, m, err := c.Generate(t.Context(), cfg, task, map[string]string{"test": "fictional"}, func([]byte) error { return nil })
		return m, err
	}
	for _, mode := range []string{"blocked", "incorrect", "restricted"} {
		c.ConfigureRouting(mode, "", "", "")
		if c.Validate(cfg) == nil || c.Validate(Config{Kind: "demo", Model: "synthetic"}) != nil || c.Routing(cfg).State != "blocked" {
			t.Fatal(mode)
		}
	}
	install(policy, "other-region")
	if c.Validate(cfg) == nil {
		t.Fatal("region bypass")
	}
	expired := policy
	expired.Expires = time.Now().Add(-time.Minute)
	install(expired, region)
	if c.Validate(cfg) == nil {
		t.Fatal("expired")
	}
	invalid := policy
	invalid.Grants = []taskGrant{grant, grant}
	install(invalid, region)
	if c.Validate(cfg) == nil {
		t.Fatal("duplicate")
	}
	digest := install(policy, region)
	if c.Routing(cfg).Digest != digest || len(c.Routing(cfg).Tasks) != 2 || c.CloudAudioAllowed() {
		t.Fatal("wrong capabilities")
	}
	for _, changed := range []Config{{Kind: "openai", Model: "other", Structured: "native"}, {Kind: "openai", Model: "fictional-model", Structured: "prompt"}, {Kind: "anthropic", Model: "fictional-model", Structured: "native"}} {
		if c.Validate(changed) == nil {
			t.Fatal("unapproved configuration")
		}
	}
	if _, err := c.Transcribe(t.Context(), []byte("fixture")); !errors.Is(err, ErrRouting) {
		t.Fatal(err)
	}
	if _, err := generate("assessment"); !errors.Is(err, ErrRouting) || calls != 0 {
		t.Fatal("unapproved transmission")
	}
	if meta, err := generate("interview"); err != nil || calls != 1 || meta.Settings["routingPolicySHA256"] != digest {
		t.Fatalf("approved: %v %d", err, calls)
	}
	wrong := policy
	wrong.Grants = []taskGrant{grant}
	wrong.Grants[0].Returned = "different"
	install(wrong, region)
	if _, err := generate("interview"); !errors.Is(err, ErrRouting) || calls != 2 {
		t.Fatal("returned model mismatch accepted")
	}
	install(policy, region)
	retire = true
	if _, err := generate("interview"); !errors.Is(err, ErrRouting) || calls != 3 {
		t.Fatalf("policy changed during retry: %v %d", err, calls)
	}
	if c.Routing(cfg).State != "blocked" {
		t.Fatal("stale policy")
	}
	if _, err := generate("interview"); !errors.Is(err, ErrRouting) || calls != 3 {
		t.Fatal("revoked policy reused")
	}
}
