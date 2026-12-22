package server

import (
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"mime"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/crewjam/saml"
)

const samlPath = "/api/org/saml"
const samlCookie = "__Host-healthctl-saml"

type samlIdentity struct {
	sp     *saml.ServiceProvider
	origin string
}

func newSAML(cfg identitySettings, origin string) (*samlIdentity, error) {
	// This integration requires one explicitly supported MFA profile.
	// A caller-provided password-only class must never satisfy this check.
	if cfg.ACR != "https://refeds.org/profile/mfa" {
		return nil, invalidIdentity
	}
	raw, err := base64.StdEncoding.DecodeString(cfg.SigningCertificate)
	if err != nil {
		return nil, invalidIdentity
	}
	cert, err := x509.ParseCertificate(raw)
	now := time.Now()
	if err != nil || now.Before(cert.NotBefore) || !now.Before(cert.NotAfter) || cert.KeyUsage != 0 && cert.KeyUsage&x509.KeyUsageDigitalSignature == 0 {
		return nil, invalidIdentity
	}
	auth, _ := url.Parse(cfg.AuthorizationURL)
	callback, _ := url.Parse(origin + samlPath)
	force := true
	sp := &saml.ServiceProvider{
		EntityID: origin + "/api/org/saml/sp", AcsURL: *callback,
		IDPMetadata:    &saml.EntityDescriptor{EntityID: cfg.Issuer},
		IDPCertificate: &cfg.SigningCertificate, AuthnNameIDFormat: saml.PersistentNameIDFormat,
		ForceAuthn: &force, RejectSHA1Signatures: true, RejectUnknownConditions: true,
		RequestedAuthnContext:        &saml.RequestedAuthnContext{Comparison: "exact", AuthnContextClassRefs: []string{cfg.ACR}},
		ValidateAuthnContextClassRef: true, LimitRelayStateLength: true,
	}
	return &samlIdentity{sp: sp, origin: "https://" + auth.Host}, nil
}

// Only the IdP POST binding gets this origin policy. It never reaches the
// ordinary application mux. The response must also match an unused browser
// flow, a signed assertion, the locally pinned issuer and an active roster.
func (s *Server) samlPostHandler() http.Handler {
	if s.Identity == nil || s.Identity.saml == nil {
		return nil
	}
	policy := http.NewCrossOriginProtection()
	if policy.AddTrustedOrigin(s.Identity.saml.origin) != nil {
		return nil
	}
	return policy.Handler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := s.consumeSAML(w, r); err != nil {
			s.respondErr(w, deniedIdentity)
		}
	}))
}
func (s *Server) beginSAML(w http.ResponseWriter, r *http.Request) error {
	id := s.Identity
	req, err := id.saml.sp.MakeAuthenticationRequest(id.cfg.AuthorizationURL, saml.HTTPRedirectBinding, saml.HTTPPostBinding)
	if err != nil {
		return deniedIdentity
	}
	relay, browser := token(32), token(32)
	location, err := req.Redirect(relay, id.saml.sp)
	if err != nil {
		return deniedIdentity
	}
	digest := sha256.Sum256([]byte("saml." + relay + "." + browser))
	if _, err = s.Store.DB.ExecContext(r.Context(), "DELETE FROM org_login_attempts WHERE expires_at<=now()"); err != nil {
		return err
	}
	if _, err = s.Store.DB.ExecContext(r.Context(), "INSERT INTO org_login_attempts(digest,nonce) VALUES($1,$2)", digest[:], req.ID); err != nil {
		return err
	}
	http.SetCookie(w, &http.Cookie{Name: samlCookie, Value: browser, Path: "/", Secure: true, HttpOnly: true, SameSite: http.SameSiteNoneMode, MaxAge: 300})
	emit(w, 200, object{"url": location.String()})
	return nil
}
func (s *Server) consumeSAML(w http.ResponseWriter, r *http.Request) error {
	id := s.Identity.saml
	typ, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || s.ReviewPending.Load() || typ != "application/x-www-form-urlencoded" || !strings.EqualFold(r.Host, s.Identity.host) || r.Header.Get("Origin") != id.origin || r.URL.RawQuery != "" {
		return deniedIdentity
	}
	browser, err := r.Cookie(samlCookie)
	if err != nil || len(browser.Value) != 64 {
		return deniedIdentity
	}
	r.Body = http.MaxBytesReader(w, r.Body, 384<<10)
	if r.ParseForm() != nil || len(r.PostForm) != 2 || len(r.PostForm["SAMLResponse"]) != 1 || len(r.PostForm["RelayState"]) != 1 {
		return deniedIdentity
	}
	relay := r.PostForm.Get("RelayState")
	if len(relay) != 64 {
		return deniedIdentity
	}
	digest := sha256.Sum256([]byte("saml." + relay + "." + browser.Value))
	var request string
	if err = s.Store.DB.QueryRowContext(r.Context(), "DELETE FROM org_login_attempts WHERE digest=$1 AND expires_at>now() RETURNING nonce", digest[:]).Scan(&request); err != nil {
		return deniedIdentity
	}
	http.SetCookie(w, &http.Cookie{Name: samlCookie, Path: "/", Secure: true, HttpOnly: true, SameSite: http.SameSiteNoneMode, MaxAge: -1})
	data, err := base64.StdEncoding.DecodeString(r.PostForm.Get("SAMLResponse"))
	if err != nil {
		return deniedIdentity
	}
	a, err := id.sp.ParseXMLResponse(data, []string{request}, id.sp.AcsURL)
	if err != nil || a == nil || a.Subject == nil || a.Subject.NameID == nil || a.Subject.NameID.Format != string(saml.PersistentNameIDFormat) || a.Issuer.Value != s.Identity.cfg.Issuer || a.Conditions == nil || len(a.AuthnStatements) != 1 || len(a.Subject.SubjectConfirmations) != 1 {
		return deniedIdentity
	}
	confirmed := a.Subject.SubjectConfirmations[0].SubjectConfirmationData
	if confirmed == nil || confirmed.InResponseTo != request || confirmed.Recipient != id.sp.AcsURL.String() || !time.Now().Before(confirmed.NotOnOrAfter) {
		return deniedIdentity
	}
	audiences := a.Conditions.AudienceRestrictions
	if len(audiences) != 1 || len(audiences[0].AdditionalAudiences) != 0 || audiences[0].Audience.Value != id.sp.EntityID {
		return deniedIdentity
	}
	auth := a.AuthnStatements[0]
	ref := auth.AuthnContext.AuthnContextClassRef
	if ref == nil || ref.Value != s.Identity.cfg.ACR || time.Since(a.IssueInstant) > 5*time.Minute || a.IssueInstant.After(time.Now().Add(time.Minute)) {
		return deniedIdentity
	}
	expiry := a.Conditions.NotOnOrAfter
	if auth.SessionNotOnOrAfter != nil && auth.SessionNotOnOrAfter.Before(expiry) {
		expiry = *auth.SessionNotOnOrAfter
	}
	var groups []string
	for _, statement := range a.AttributeStatements {
		for _, attr := range statement.Attributes {
			if attr.Name == "groups" {
				for _, v := range attr.Values {
					if v.Nil || v.NameID != nil || v.Value == "" || len(v.Value) > 128 {
						return deniedIdentity
					}
					groups = append(groups, v.Value)
				}
			}
		}
	}
	return s.directorySession(r.Context(), w, r, a.Subject.NameID.Value, groups, auth.AuthnInstant, expiry, "saml_login")
}
