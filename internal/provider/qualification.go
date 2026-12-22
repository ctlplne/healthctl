//go:build qualification

package provider

import (
	"fmt"
	"net/http"
)

// NewQualification opens no connection. This build deliberately ignores
// every credential source and configures one literal loopback destination.
// The policy callback runs at dispatch, on retries and before acceptance.
func NewQualification(port int, model, format string, allowed func() bool) (*Client, Config, error) {
	if port < 1024 || port > 65535 || allowed == nil || !validModel(model) || (format != "native" && format != "prompt") {
		return nil, Config{}, ErrRouting
	}
	cfg := Config{Kind: "compatible", Endpoint: fmt.Sprintf("http://127.0.0.1:%d/v1", port), Model: model, Structured: format}
	c := &Client{allowed: map[string]bool{cfg.Endpoint: true}, httpClients: map[string]*http.Client{"http": networkClient(true, true)}}
	c.comparison = func(actual Config, task string) (string, error) {
		if actual != cfg || (task != "probe" && task != "assessment" && task != "interview") || !allowed() {
			return "", ErrRouting
		}
		return model, nil
	}
	if err := c.Validate(cfg); err != nil {
		return nil, Config{}, err
	}
	return c, cfg, nil
}
