package server

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
)

type departmentRole struct {
	Role       string `json:"role"`
	Department string `json:"department"`
}

type identitySettings struct {
	Protocol           string `json:"protocol,omitempty"`
	SigningCertificate string `json:"signingCertificate,omitempty"`

	Issuer           string                    `json:"issuer"`
	AuthorizationURL string                    `json:"authorizationUrl"`
	TokenURL         string                    `json:"tokenUrl"`
	KeysURL          string                    `json:"keysUrl"`
	ClientID         string                    `json:"clientId"`
	Secret           string                    `json:"clientSecret"`
	SCIMToken        string                    `json:"scimToken"`
	ACR              string                    `json:"acr"`
	Groups           map[string]departmentRole `json:"groups"`
}

type Identity struct {
	saml   *samlIdentity
	cfg    identitySettings
	oauth  oauth2.Config
	policy [32]byte
	verify *oidc.IDTokenVerifier
	http   *http.Client
	host   string
}

const orgCookie = "__Host-healthctl-signin"

var invalidIdentity = errors.New("check the identity secret, HTTPS endpoints, required MFA context and role groups")
var deniedIdentity = problem{403, "Organization sign-in was not completed. Return to the sign-in page, check MFA and ask the administrator to verify the account and group."}

// Read a mounted server-only secret. No issuer contact during startup.
func (s *Server) ConfigureIdentity(path string) error {
	if path == "" {
		return nil
	}
	if !s.Secure || !s.ClinicMode || s.PublicOrigin == "" {
		return invalidIdentity
	}
	f, err := os.Open(path)
	if err != nil {
		return invalidIdentity
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, 65537))
	if err != nil || len(data) > 65536 {
		return invalidIdentity
	}
	var cfg identitySettings
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if d.Decode(&cfg) != nil || d.Decode(&struct{}{}) != io.EOF {
		return invalidIdentity
	}
	id, err := newIdentity(cfg, s.PublicOrigin, http.DefaultTransport)
	if err != nil {
		return err
	}
	s.Identity = id
	return nil
}

func newIdentity(cfg identitySettings, origin string, transport http.RoundTripper) (*Identity, error) {
	var host string
	addresses := []string{cfg.Issuer, cfg.AuthorizationURL}
	switch cfg.Protocol {
	case "", "oidc":
		if cfg.SigningCertificate != "" || cfg.ClientID == "" || cfg.Secret == "" {
			return nil, invalidIdentity
		}
		addresses = append(addresses, cfg.TokenURL, cfg.KeysURL)
	case "saml":
		if cfg.TokenURL != "" || cfg.KeysURL != "" || cfg.ClientID != "" || cfg.Secret != "" {
			return nil, invalidIdentity
		}
	default:
		return nil, invalidIdentity
	}
	for _, address := range addresses {
		u, err := url.Parse(address)
		if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || strings.ContainsAny(address, "?#") || host != "" && u.Host != host {
			return nil, invalidIdentity
		}
		host = u.Host
	}
	local, err := url.Parse(origin)
	if err != nil || local.Scheme != "https" || local.Host == "" || local.Host == host || local.User != nil || local.Path != "" || strings.ContainsAny(origin, "?#") {
		return nil, invalidIdentity
	}
	if len(cfg.SCIMToken) < 32 || cfg.SCIMToken == cfg.Secret || strings.ContainsAny(cfg.SCIMToken, " \n\r\t") || strings.TrimSpace(cfg.ACR) == "" || len(cfg.Groups) == 0 {
		return nil, invalidIdentity
	}
	for group, scope := range cfg.Groups {
		if group == "" || len(group) > 128 || len(scope.Department) > 80 || strings.TrimSpace(scope.Department) == "" || !accountRole(scope.Role, 1) {
			return nil, invalidIdentity
		}
	}
	public := cfg
	public.Secret, public.SCIMToken = "", ""
	policy, _ := json.Marshal([]any{public, origin})
	if cfg.Protocol == "saml" {
		saml, err := newSAML(cfg, origin)
		if err != nil {
			return nil, err
		}
		return &Identity{cfg: cfg, saml: saml, host: local.Host, policy: sha256.Sum256(policy)}, nil
	}
	client := &http.Client{Transport: transport, Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	keys := oidc.NewRemoteKeySet(oidc.ClientContext(context.Background(), client), cfg.KeysURL)
	verifier := oidc.NewVerifier(cfg.Issuer, keys, &oidc.Config{ClientID: cfg.ClientID, SupportedSigningAlgs: []string{oidc.RS256, oidc.ES256}})
	oauth := oauth2.Config{ClientID: cfg.ClientID, ClientSecret: cfg.Secret, Endpoint: oauth2.Endpoint{AuthURL: cfg.AuthorizationURL, TokenURL: cfg.TokenURL, AuthStyle: oauth2.AuthStyleInHeader}, RedirectURL: origin + "/api/org/callback", Scopes: []string{"openid", "groups"}}
	return &Identity{cfg: cfg, oauth: oauth, verify: verifier, policy: sha256.Sum256(policy), http: client, host: local.Host}, nil
}

func (s *Server) orgRoutes(m *http.ServeMux) {
	if s.Identity == nil {
		return
	}
	s.route(m, "POST /api/org/begin", false, s.beginOrgLogin)
	if s.Identity.saml == nil {
		s.route(m, "GET /api/org/callback", false, s.finishOrgLogin)
	}
	s.scimRoutes(m)
}

func (s *Server) beginOrgLogin(w http.ResponseWriter, r *http.Request, _ int) error {
	if !strings.EqualFold(r.Host, s.Identity.host) || r.Header.Get("Origin") != s.PublicOrigin {
		return deniedIdentity
	}
	if err := decode(w, r, &struct{}{}); err != nil {
		return err
	}
	if err := s.throttle(w, r); err != nil {
		return err
	}
	if s.Identity.saml != nil {
		return s.beginSAML(w, r)
	}
	state, nonce, verifier := token(32), token(32), oauth2.GenerateVerifier()
	digest := sha256.Sum256([]byte(state + "." + verifier))
	if _, err := s.Store.DB.ExecContext(r.Context(), "DELETE FROM org_login_attempts WHERE expires_at<=now()"); err != nil {
		return err
	}
	if _, err := s.Store.DB.ExecContext(r.Context(), "INSERT INTO org_login_attempts(digest,nonce) VALUES($1,$2)", digest[:], nonce); err != nil {
		return err
	}
	http.SetCookie(w, &http.Cookie{Name: orgCookie, Value: verifier, Path: "/", HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: true, MaxAge: 300})
	target := s.Identity.oauth.AuthCodeURL(state, oidc.Nonce(nonce), oauth2.S256ChallengeOption(verifier), oauth2.SetAuthURLParam("max_age", "0"), oauth2.SetAuthURLParam("acr_values", s.Identity.cfg.ACR))
	emit(w, 200, object{"url": target})
	return nil
}

func (s *Server) subjectKey(sub string) ([]byte, error) {
	return s.Store.Digest([]string{"staff-identity-v1", s.Identity.cfg.Issuer, sub})
}

func (s *Server) finishOrgLogin(w http.ResponseWriter, r *http.Request, _ int) error {
	id := s.Identity
	q := r.URL.Query()
	state, code := q.Get("state"), q.Get("code")
	cookie, err := r.Cookie(orgCookie)
	if err != nil || r.Method != "GET" || !strings.EqualFold(r.Host, id.host) || len(state) != 64 || len(q["state"]) != 1 || len(q["code"]) != 1 || code == "" || len(code) > 4096 || q.Has("error") || q.Has("iss") && (len(q["iss"]) != 1 || q.Get("iss") != id.cfg.Issuer) {
		return deniedIdentity
	}
	digest := sha256.Sum256([]byte(state + "." + cookie.Value))
	var nonce string
	ctx, cancel := context.WithTimeout(oidc.ClientContext(r.Context(), id.http), 20*time.Second)
	defer cancel()
	if err = s.Store.DB.QueryRowContext(ctx, "DELETE FROM org_login_attempts WHERE digest=$1 AND expires_at>now() RETURNING nonce", digest[:]).Scan(&nonce); err != nil {
		return deniedIdentity
	}
	http.SetCookie(w, &http.Cookie{Name: orgCookie, Value: "", Path: "/", HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: true, MaxAge: -1})
	granted, err := id.oauth.Exchange(ctx, code, oauth2.VerifierOption(cookie.Value))
	if err != nil {
		return deniedIdentity
	}
	encoded, ok := granted.Extra("id_token").(string)
	if !ok || encoded == "" {
		return deniedIdentity
	}
	proof, err := id.verify.Verify(ctx, encoded)
	if err != nil || proof.Nonce != nonce || proof.Subject == "" || len(proof.Subject) > 255 || len(proof.Audience) != 1 || proof.IssuedAt.After(time.Now().Add(time.Minute)) || time.Since(proof.IssuedAt) > 5*time.Minute {
		return deniedIdentity
	}
	var claims struct {
		Group    []string `json:"groups"`
		AMR      []string `json:"amr"`
		ACR      string   `json:"acr"`
		AuthTime int64    `json:"auth_time"`
		Party    string   `json:"azp"`
	}
	if proof.Claims(&claims) != nil || claims.ACR != id.cfg.ACR || !slices.Contains(claims.AMR, "mfa") || claims.Party != "" && claims.Party != id.cfg.ClientID {
		return deniedIdentity
	}
	at := time.Unix(claims.AuthTime, 0)
	if time.Since(at) > recentAuth || at.After(time.Now().Add(time.Minute)) {
		return deniedIdentity
	}
	return s.directorySession(ctx, w, r, proof.Subject, claims.Group, at, proof.Expiry, "oidc_login")
}

func (s *Server) directorySession(ctx context.Context, w http.ResponseWriter, r *http.Request, sub string, groups []string, at, expiry time.Time, event string) error {
	id := s.Identity
	if sub == "" || len(sub) > 255 || time.Until(expiry) < time.Second || time.Since(at) > recentAuth || at.After(time.Now().Add(time.Minute)) {
		return deniedIdentity
	}
	subject, err := s.subjectKey(sub)
	if err != nil {
		return err
	}
	tx, err := s.Store.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var account int
	var group, role, department string
	err = tx.QueryRowContext(ctx, `SELECT a.id,i.group_key,a.role,i.department FROM clinic_accounts a JOIN org_identities i ON i.account=a.id WHERE i.active AND i.subject_key=$1 AND a.owner_id=1 FOR SHARE`, subject).Scan(&account, &group, &role, &department)
	if errors.Is(err, sql.ErrNoRows) {
		return deniedIdentity
	}
	if err != nil {
		return err
	}
	if !slices.Contains(groups, group) || id.cfg.Groups[group] != (departmentRole{role, department}) {
		return deniedIdentity
	}
	raw := token(32)
	session := sha256.Sum256([]byte(raw))
	if _, err = tx.ExecContext(ctx, `INSERT INTO sessions(digest,owner_id,expires_at,account_id,authenticated_at,identity_policy) VALUES($1,1,LEAST($2,now()+interval '12 hours'),$3,$4,$5)`, session[:], expiry, account, at, id.policy[:]); err != nil {
		return err
	}
	c := signedIn{Role: role, Account: account}
	if _, err = tx.ExecContext(ctx, "INSERT INTO audit_events(owner_id,actor,event) VALUES(1,$1,$2)", c.actor(), event); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	s.clearAttempts(r)
	s.setCookie(w, raw, int(min(SessionLife, time.Until(expiry)).Seconds()))
	http.Redirect(w, r, "/clinic", http.StatusSeeOther)
	return nil
}
