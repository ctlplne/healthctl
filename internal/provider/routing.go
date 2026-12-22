package provider

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

// A deployment restriction can only narrow the gateway's existing controls.
// The independently mounted digest and region are never set through the UI.
// Recheck the bytes and expiry at each dispatch, including retries.
type routingPolicy struct{ path, digest, region string }
type taskGrant struct {
	Config   Config   `json:"configuration"`
	Returned string   `json:"returnedModel"`
	Tasks    []string `json:"tasks"`
}
type routeFile struct {
	Format  string      `json:"format"`
	Region  string      `json:"region"`
	Expires time.Time   `json:"expires"`
	Grants  []taskGrant `json:"grants"`
}
type RoutingStatus struct {
	State   string     `json:"state"`
	Region  string     `json:"region,omitempty"`
	Expires *time.Time `json:"expires,omitempty"`
	Digest  string     `json:"digest,omitempty"`
	Tasks   []string   `json:"tasks"`
}

var routeRegion = regexp.MustCompile(`^[a-z][a-z0-9-]{1,39}$`)
var ErrRouting = errors.New("The site has not authorized this model task. Ask the operator to check the route, approved settings, region and expiry. Saved histories remain available.")

// ConfigureRouting runs before the first request. Invalid or incomplete
// managed settings suspend all outbound model work without closing the app.
func (c *Client) ConfigureRouting(mode, path, digest, region string) {
	if mode == "" && path == "" && digest == "" && region == "" {
		return
	}
	c.routing = &routingPolicy{}
	if mode == "restricted" && filepath.IsAbs(path) && routeRegion.MatchString(region) && len(digest) == 64 {
		c.routing = &routingPolicy{path, digest, region}
	}
}

func (p *routingPolicy) load() (routeFile, bool) {
	var f routeFile
	if p.path == "" {
		return f, false
	}
	st, err := os.Stat(p.path)
	if err != nil || !st.Mode().IsRegular() || st.Size() > 32768 {
		return f, false
	}
	file, err := os.Open(p.path)
	if err != nil {
		return f, false
	}
	defer file.Close()
	raw, err := io.ReadAll(io.LimitReader(file, 32769))
	sum := sha256.Sum256(raw)
	if err != nil || len(raw) > 32768 || hex.EncodeToString(sum[:]) != p.digest {
		return f, false
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if d.Decode(&f) != nil || d.Decode(&struct{}{}) != io.EOF || f.Format != "healthctl/routing-1" || f.Region != p.region ||
		!time.Now().Before(f.Expires) || len(f.Grants) == 0 || len(f.Grants) > 32 {
		return f, false
	}
	seen := map[Config]bool{}
	for _, g := range f.Grants {
		cfg := g.Config
		if seen[cfg] || !validModel(cfg.Model) || !validModel(g.Returned) || !slices.Contains([]string{"openai", "anthropic", "compatible"}, cfg.Kind) ||
			!strings.HasPrefix(cfg.Destination(), "https://") || (cfg.Kind == "compatible" && cfg.Destination() != cfg.Endpoint) || (cfg.Kind != "compatible" && cfg.Endpoint != "") ||
			!slices.Contains(g.Tasks, "probe") || !slices.Contains(g.Tasks, "interview") {
			return f, false
		}
		seen[cfg] = true
		for i, t := range g.Tasks {
			if t != "probe" && t != "interview" && t != "assessment" || slices.Contains(g.Tasks[:i], t) {
				return f, false
			}
		}
	}
	return f, true
}

func (c *Client) permitTask(cfg Config, task string) (string, error) {
	if c.comparison != nil {
		return c.comparison(cfg, task)
	}
	if c.routing == nil || cfg.Kind == "demo" {
		return "", nil
	}
	f, ok := c.routing.load()
	if ok {
		for _, g := range f.Grants {
			if cfg == g.Config && slices.Contains(g.Tasks, task) {
				return g.Returned, nil
			}
		}
	}
	return "", ErrRouting
}

// Routing returns no endpoints, account keys or patient information.
// Authorization by an operator is distinct from clinical qualification.
func (c *Client) Routing(cfg Config) *RoutingStatus {
	if c == nil || c.routing == nil {
		return nil
	}
	status := &RoutingStatus{State: "blocked", Tasks: []string{}}
	if f, ok := c.routing.load(); ok {
		status.State, status.Region, status.Expires, status.Digest = "restricted", f.Region, &f.Expires, c.routing.digest
		for _, g := range f.Grants {
			if g.Config == cfg && c.Validate(cfg) == nil {
				status.Tasks = slices.Clone(g.Tasks)
			}
		}
	}
	return status
}
func (c *Client) SiteManaged() bool       { return c != nil && c.routing != nil }
func (c *Client) CloudAudioAllowed() bool { return c != nil && c.comparison == nil && !c.SiteManaged() }
