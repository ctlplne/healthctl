//go:build qualification

package provider

import (
	"errors"
	"net/http"
	"strings"
	"testing"
)

func TestQualificationTransport(t *testing.T) {
	t.Setenv("BYOM_API_KEY", "fictional")
	t.Setenv("BYOM_KEY_ENDPOINT", "http://127.0.0.1:8999/v1")
	for _, format := range []string{"prompt", "native"} {
		active := true
		c, cfg, err := NewQualification(8999, "exact-returned-model", format, func() bool { return active })
		if err != nil || c.CloudAudioAllowed() {
			t.Fatal(err)
		}
		calls := 0
		c.fixtureTransport(func(r *http.Request) (*http.Response, error) {
			if r.URL.String() != "http://127.0.0.1:8999/v1/chat/completions" || r.Header.Get("Authorization") != "" {
				t.Fatal("unexpected route or credential")
			}
			calls++
			body := envelope("compatible", proposal)
			if calls == 2 {
				body = strings.Replace(body, "exact-returned-model", "other", 1)
			}
			if calls == 3 {
				active = false
				return response(503, ""), nil
			}
			return response(200, body), nil
		})
		generate := func(config Config) error {
			_, _, err := c.Generate(t.Context(), config, "interview", map[string]bool{"fixture": true}, func([]byte) error { return nil })
			return err
		}
		for _, other := range []Config{{Kind: "openai", Model: cfg.Model}, {Kind: "compatible", Model: cfg.Model, Endpoint: "https://fictional.invalid/v1"}, {Kind: cfg.Kind, Endpoint: cfg.Endpoint, Model: "other", Structured: format}} {
			if generate(other) == nil || calls != 0 {
				t.Fatal("unexpected fallback")
			}
		}
		if err = generate(cfg); err != nil || calls != 1 {
			t.Fatal(err, calls)
		}
		if err = generate(cfg); !errors.Is(err, ErrRouting) || calls != 2 {
			t.Fatal(err, calls)
		}
		if err = generate(cfg); !errors.Is(err, ErrRouting) || calls != 3 {
			t.Fatal(err, calls)
		}
		if err = generate(cfg); !errors.Is(err, ErrRouting) || calls != 3 {
			t.Fatal(err, calls)
		}
	}
	for _, p := range []int{0, 80, 65536} {
		if _, _, err := NewQualification(p, "fixture", "native", func() bool { return true }); err == nil {
			t.Fatal("invalid port")
		}
	}
}
