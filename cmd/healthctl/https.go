package main

import (
	"context"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"errors"
	"log"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/ctlplne/healthctl/internal/server"
)

var badTLS = errors.New("check the HTTPS public origin, secure cookies, certificate, private key and trusted CA files")

// Both listener and local readiness client validate the configured DNS name
// against the site's CA. The health command never needs a private key.
func siteTLS(listener bool) (*tls.Config, error) {
	chain, key, roots := os.Getenv("HEALTHCTL_TLS_CERT_FILE"), os.Getenv("HEALTHCTL_TLS_KEY_FILE"), os.Getenv("HEALTHCTL_TLS_CA_FILE")
	if chain == "" && key == "" && roots == "" {
		return nil, nil
	}
	origin, err := url.Parse(os.Getenv("CLINICAL_PUBLIC_ORIGIN"))
	if err != nil || origin.Scheme != "https" || origin.Hostname() == "" || os.Getenv("CLINICAL_SECURE_COOKIE") != "true" || chain == "" || key == "" || roots == "" {
		return nil, badTLS
	}
	trusted, err := os.ReadFile(roots)
	pool := x509.NewCertPool()
	if err != nil || !pool.AppendCertsFromPEM(trusted) {
		return nil, badTLS
	}
	cfg := &tls.Config{MinVersion: tls.VersionTLS12, RootCAs: pool, ServerName: origin.Hostname()}
	if listener {
		pair, err := tls.LoadX509KeyPair(chain, key)
		if err != nil {
			return nil, badTLS
		}
		leaf, err := x509.ParseCertificate(pair.Certificate[0])
		if err != nil {
			return nil, badTLS
		}
		extra := x509.NewCertPool()
		for _, b := range pair.Certificate[1:] {
			ca, err := x509.ParseCertificate(b)
			if err != nil {
				return nil, badTLS
			}
			extra.AddCert(ca)
		}
		if _, err = leaf.Verify(x509.VerifyOptions{Roots: pool, Intermediates: extra, DNSName: origin.Hostname()}); err != nil {
			return nil, badTLS
		}
		pair.Leaf = leaf
		cfg.Certificates = []tls.Certificate{pair}
	}
	return cfg, nil
}

func healthcheck(liveness bool) bool {
	target := healthURL(env("CLINICAL_LISTEN", "127.0.0.1:8437"))
	if liveness {
		target = strings.TrimSuffix(target, "/readyz") + "/healthz"
	}
	cfg, err := siteTLS(false)
	if err != nil {
		return false
	}
	if cfg != nil {
		target = strings.Replace(target, "http://", "https://", 1)
	}
	client := &http.Client{Timeout: 2 * time.Second, Transport: &http.Transport{TLSClientConfig: cfg}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	response, err := client.Get(target)
	if err != nil {
		return false
	}
	defer response.Body.Close()
	return response.StatusCode == http.StatusOK
}

// Existing installations never need a bootstrap file. Fresh HTTPS replicas
// can share a mounted code. Otherwise only the local operator can read it.
func setupFile(ctx context.Context, app *server.Server, logger *log.Logger) (func(), error) {
	noop := func() {}
	if app.PublicOrigin == "" {
		return noop, nil
	}
	var installed bool
	if err := app.Store.DB.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM owners WHERE id=1)").Scan(&installed); err != nil {
		return noop, err
	}
	if installed {
		// Prevent an unrelated setup request from invoking the legacy logger.
		b := make([]byte, 16)
		if _, err := rand.Read(b); err != nil {
			return noop, err
		}
		app.UseSetupCode(hex.EncodeToString(b))
		return noop, nil
	}
	if os.Getenv("HEALTHCTL_SETUP_CODE_FILE") != "" {
		code, ok := secretFile("HEALTHCTL_SETUP_CODE")
		if !ok || !app.UseSetupCode(code) {
			return noop, errors.New("invalid setup file")
		}
		logger.Print("event=setup_file source=mounted")
		return noop, nil
	}
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return noop, err
	}
	code := hex.EncodeToString(b)
	file, err := os.CreateTemp("", "healthctl-first-owner-*")
	if err != nil {
		return noop, err
	}
	cleanup := func() { _ = os.Remove(file.Name()) }
	_, err = file.WriteString(code + "\n")
	closeErr := file.Close()
	if err != nil || closeErr != nil || !app.UseSetupCode(code) {
		cleanup()
		return noop, errors.New("cannot prepare owner setup")
	}
	logger.Printf("event=setup_file path=%s", file.Name())
	return cleanup, nil
}
