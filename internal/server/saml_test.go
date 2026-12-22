package server

import (
	"bytes"
	"compress/flate"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/xml"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/crewjam/saml"
)

func TestSAMLDirectoryPostgres(t *testing.T) {
	s, _, _, _, _ := clinic(t)
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	template := &x509.Certificate{SerialNumber: big.NewInt(1), NotBefore: now.Add(-time.Hour), NotAfter: now.Add(time.Hour), KeyUsage: x509.KeyUsageDigitalSignature}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	const origin = "https://clinic.example"
	const directory = "https://directory.example"
	const mfa = "https://refeds.org/profile/mfa"
	cfg := identitySettings{Protocol: "saml", Issuer: directory + "/metadata", AuthorizationURL: directory + "/login", ACR: mfa, SCIMToken: token(32), SigningCertificate: base64.StdEncoding.EncodeToString(der), Groups: map[string]departmentRole{"team": {Role: roleStaff, Department: "Example"}}}
	weak := cfg
	weak.ACR = "urn:oasis:names:tc:SAML:2.0:ac:classes:Password"
	if _, err := newSAML(weak, "https://clinic.example"); err == nil {
		t.Fatal("password-only context accepted as MFA")
	}
	s.Secure = true
	s.PublicOrigin = origin
	s.Identity, err = newIdentity(cfg, origin, nil)
	if err != nil {
		t.Fatal(err)
	}
	app := s.Handler()
	deliver := func(r *http.Request) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		app.ServeHTTP(w, r)
		return w
	}
	directoryCall := func(method, path string, body any) *httptest.ResponseRecorder {
		data, _ := json.Marshal(body)
		r := httptest.NewRequest(method, origin+"/scim/v2/Users"+path, bytes.NewReader(data))
		r.Header.Set("Content-Type", "application/scim+json")
		r.Header.Set("Authorization", "Bearer "+cfg.SCIMToken)
		return deliver(r)
	}
	var account scimUser
	check(t, directoryCall("POST", "", object{"schemas": []string{userSchema}, "externalId": "fictional", "userName": "fictional-saml", "displayName": "Example", "active": true, "roles": []object{{"value": "team"}}}), 201, &account)
	sp := s.Identity.saml.sp
	issuer, _ := url.Parse(cfg.Issuer)
	idp := &saml.IdentityProvider{Key: key, Certificate: cert, MetadataURL: *issuer}
	trial := func(label string, status int) *http.Cookie {
		t.Helper()
		begin := httptest.NewRequest("POST", origin+"/api/org/begin", strings.NewReader("{}"))
		begin.Header.Set("Content-Type", "application/json")
		begin.Header.Set("Origin", origin)
		b := deliver(begin)
		var details struct{ URL string }
		check(t, b, 200, &details)
		target, err := url.Parse(details.URL)
		if err != nil || target.Host != "directory.example" {
			t.Fatal("wrong issuer")
		}
		q := target.Query()
		data, err := base64.StdEncoding.DecodeString(q.Get("SAMLRequest"))
		if err != nil {
			t.Fatal(err)
		}
		reader := flate.NewReader(bytes.NewReader(data))
		defer reader.Close()
		var request saml.AuthnRequest
		if err = xml.NewDecoder(reader).Decode(&request); err != nil || request.ID == "" || request.ForceAuthn == nil || !*request.ForceAuthn {
			t.Fatal("sign-in request", err)
		}
		at, context, group := now, mfa, "team"
		switch label {
		case "missing-mfa":
			context = "urn:oasis:names:tc:SAML:2.0:ac:classes:Password"
		case "old":
			at = now.Add(-time.Hour)
		case "changed":
			group = "other"
		}
		expires := now.Add(4 * time.Minute)
		endpoint := sp.AcsURL.String()
		proof := &saml.Assertion{
			ID: "id-" + token(16), IssueInstant: now, Version: "2.0", Issuer: saml.Issuer{Value: cfg.Issuer},
			Subject: &saml.Subject{NameID: &saml.NameID{Format: string(saml.PersistentNameIDFormat), Value: "fictional"},
				SubjectConfirmations: []saml.SubjectConfirmation{{Method: "urn:oasis:names:tc:SAML:2.0:cm:bearer", SubjectConfirmationData: &saml.SubjectConfirmationData{InResponseTo: request.ID, Recipient: endpoint, NotOnOrAfter: expires}}}},
			Conditions:          &saml.Conditions{NotBefore: now.Add(-time.Minute), NotOnOrAfter: expires, AudienceRestrictions: []saml.AudienceRestriction{{Audience: saml.Audience{Value: sp.EntityID}}}},
			AuthnStatements:     []saml.AuthnStatement{{AuthnInstant: at, AuthnContext: saml.AuthnContext{AuthnContextClassRef: &saml.AuthnContextClassRef{Value: context}}}},
			AttributeStatements: []saml.AttributeStatement{{Attributes: []saml.Attribute{{Name: "groups", Values: []saml.AttributeValue{{Type: "xs:string", Value: group}}}}}},
		}
		signed := saml.IdpAuthnRequest{IDP: idp, Request: request, RelayState: q.Get("RelayState"), Now: now, Assertion: proof,
			SPSSODescriptor: &saml.SPSSODescriptor{}, ACSEndpoint: &saml.IndexedEndpoint{Location: endpoint, Binding: saml.HTTPPostBinding}}
		form, err := signed.PostBinding()
		if err != nil {
			t.Fatal(err)
		}
		reply := func() *httptest.ResponseRecorder {
			body := url.Values{"RelayState": {form.RelayState}, "SAMLResponse": {form.SAMLResponse}}
			r := httptest.NewRequest("POST", endpoint, strings.NewReader(body.Encode()))
			r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			r.Header.Set("Origin", directory)
			r.Header.Set("Sec-Fetch-Site", "cross-site")
			r.AddCookie(b.Result().Cookies()[0])
			return deliver(r)
		}
		result := reply()
		check(t, result, status, nil)
		if status != 303 {
			return nil
		}
		check(t, reply(), 403, nil)
		for _, cookie := range result.Result().Cookies() {
			if cookie.Name == sessionCookie && cookie.Secure && cookie.HttpOnly {
				return cookie
			}
		}
		t.Fatal("missing signed-in session")
		return nil
	}
	trial("missing-mfa", 403)
	trial("old", 403)
	trial("changed", 403)
	cookie := trial("current", 303)
	day := func() *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", origin+"/api/clinic/day", nil)
		r.AddCookie(cookie)
		return deliver(r)
	}
	check(t, day(), 200, nil)
	check(t, directoryCall("DELETE", "/"+account.ID, nil), 204, nil)
	check(t, day(), 401, nil)
	trial("disabled", 403)
}
