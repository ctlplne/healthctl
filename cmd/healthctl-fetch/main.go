// healthctl-fetch is an optional, manually invoked staging-host tool.
// It never reads application settings or activates software or content.
package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/ctlplne/healthctl/internal/offline"
)

type transfer struct {
	mirror, ca, dest, key, platform, channel string
	after, limit                             int64
}

var unavailable = errors.New("Transfer refused. Check the approved HTTPS mirror, CA, signed inventory, platform, clock, sequence, byte limit and new staging directory. The running installation was not changed.")
var cleanPath = regexp.MustCompile(`^(?:/[a-zA-Z0-9_-][a-zA-Z0-9._-]*)*/?$`)

func fetch(ctx context.Context, t transfer) (offline.Manifest, error) {
	u, err := url.Parse(t.mirror)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || u.RawPath != "" || strings.ContainsAny(t.mirror, "#%") || !cleanPath.MatchString(u.Path) {
		return offline.Manifest{}, unavailable
	}
	cfg := &tls.Config{MinVersion: tls.VersionTLS12}
	if t.ca != "" {
		roots, err := os.ReadFile(t.ca)
		cfg.RootCAs = x509.NewCertPool()
		if err != nil || !cfg.RootCAs.AppendCertsFromPEM(roots) {
			return offline.Manifest{}, unavailable
		}
	}
	client := &http.Client{
		Transport: &http.Transport{TLSClientConfig: cfg, DisableCompression: true, ResponseHeaderTimeout: 30 * time.Second,
			TLSHandshakeTimeout: 15 * time.Second, MaxResponseHeaderBytes: 64 << 10},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	defer client.CloseIdleConnections()
	open := func(name string, limit int64) (io.ReadCloser, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimSuffix(u.String(), "/")+"/"+name, nil)
		if err != nil {
			return nil, unavailable
		}
		req.Header.Set("Accept-Encoding", "identity")
		response, err := client.Do(req)
		if err != nil {
			return nil, unavailable
		}
		enc := response.Header.Get("Content-Encoding")
		if response.StatusCode != http.StatusOK || response.ContentLength > limit || (enc != "" && enc != "identity") {
			response.Body.Close()
			return nil, unavailable
		}
		return response.Body, nil
	}
	return offline.StageDelivery(t.dest, t.key, t.channel, t.platform, t.after, t.limit, time.Now, open)
}

func main() {
	var t transfer
	flag.StringVar(&t.mirror, "mirror", "", "approved HTTPS directory without credentials, query or fragment")
	flag.StringVar(&t.ca, "ca", "", "private mirror CA bundle, defaults to system trust")
	flag.StringVar(&t.dest, "to", "", "new local folder under a private staging directory")
	flag.StringVar(&t.key, "trusted-public", "", "independently provisioned Ed25519 public key, lowercase hex")
	flag.StringVar(&t.channel, "channel", "", "software or content")
	flag.StringVar(&t.platform, "platform", "", "approved target, for example linux-arm64")
	flag.Int64Var(&t.after, "after", -1, "highest accepted sequence from independent inventory")
	flag.Int64Var(&t.limit, "max-bytes", 0, "maximum total payload size excluding bounded signature and manifest")
	flag.Parse()
	if flag.NArg() != 0 || t.dest == "" || t.mirror == "" {
		flag.Usage()
		os.Exit(2)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Hour)
	defer cancel()
	m, err := fetch(ctx, t)
	if err != nil {
		fmt.Fprintln(os.Stderr, unavailable)
		os.Exit(1)
	}
	fmt.Printf("Staged %d %s files for %s at %s, sequence %d. Verify approvals, platform signatures and rollback before any activation.\n", len(m.Files), m.Channel, m.Platform, m.Revision, m.Sequence)
}
