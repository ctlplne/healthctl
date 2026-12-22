package server

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
	"golang.org/x/oauth2"
)

func TestDirectoryPostgres(t *testing.T) {
	s, db, owner, _, local := clinic(t)
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.ES256, Key: key}, nil)
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var issuer, nonce, challenge string
	provider := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if r.URL.Path == "/keys" {
			emit(w, 200, jose.JSONWebKeySet{Keys: []jose.JSONWebKey{{Key: &key.PublicKey, Algorithm: "ES256", Use: "sig"}}})
			return
		}
		user, secret, ok := r.BasicAuth()
		if r.URL.Path != "/token" || !ok || user != "test-client" || secret != "fixture-secret" || oauth2.S256ChallengeFromVerifier(r.FormValue("code_verifier")) != challenge {
			w.WriteHeader(400)
			return
		}
		now := time.Now().UTC()
		claims := object{"iss": issuer, "aud": user, "sub": "fictional-user", "nonce": nonce, "iat": now.Unix(), "auth_time": now.Unix(), "exp": now.Add(time.Hour).Unix(), "amr": []string{"mfa"}, "acr": "test-level", "groups": []string{"test-clinical"}}
		switch r.FormValue("code") {
		case "missing-mfa":
			claims["amr"] = []string{"pwd"}
		case "different-group":
			claims["groups"] = []string{"another"}
		case "different-subject":
			claims["sub"] = "fictional-two"
		case "old":
			claims["auth_time"] = now.Add(-time.Hour).Unix()
		}
		encoded, err := jwt.Signed(signer).Claims(claims).Serialize()
		if err != nil {
			w.WriteHeader(500)
			return
		}
		emit(w, 200, object{"access_token": "synthetic-only", "token_type": "Bearer", "id_token": encoded})
	}))
	defer provider.Close()
	issuer = provider.URL
	origin := "https://fictional-clinic.example"
	cfg := identitySettings{Issuer: issuer, AuthorizationURL: issuer + "/authorize", KeysURL: issuer + "/keys", TokenURL: issuer + "/token", ClientID: "test-client", Secret: "fixture-secret", SCIMToken: token(32), ACR: "test-level", Groups: map[string]departmentRole{"test-clinical": {Role: roleClinician, Department: "Simulation"}}}
	s.Secure = true
	s.PublicOrigin = origin
	s.Identity, err = newIdentity(cfg, origin, provider.Client().Transport)
	if err != nil {
		t.Fatal(err)
	}
	app := s.Handler()
	// Clinic password sessions stop when the federation policy becomes mandatory.
	check(t, local.call("GET", "/api/clinic/day", nil), 401, nil)
	check(t, owner.call("GET", "/api/clinic/accounts", nil), 200, nil)
	check(t, local.call("POST", "/api/login", object{"username": "synthetic-doctor", "password": clinicianPassword}), 401, nil)
	send := func(method, path string, body any, auth bool, cookie *http.Cookie) *httptest.ResponseRecorder {
		data, _ := json.Marshal(body)
		r := httptest.NewRequest(method, origin+path, bytes.NewReader(data))
		if strings.HasPrefix(path, "/scim/") {
			r.Header.Set("Content-Type", "application/scim+json")
			if auth {
				r.Header.Set("Authorization", "Bearer "+cfg.SCIMToken)
			}
		} else if method == "POST" {
			r.Header.Set("Content-Type", "application/json")
			r.Header.Set("Origin", origin)
		}
		if cookie != nil {
			r.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		app.ServeHTTP(w, r)
		return w
	}
	users := "/scim/v2/Users"
	record := object{"schemas": []string{userSchema}, "externalId": "fictional-user", "userName": "fictional-staff", "displayName": "Fictional clinician", "active": true, "roles": []object{{"value": "test-clinical"}}}
	check(t, send("POST", users, record, false, nil), 401, nil)
	var account scimUser
	check(t, send("POST", users, record, true, nil), 201, &account)
	if account.ID == "" || account.ExternalID != "" {
		t.Fatal("directory response")
	}
	check(t, send("POST", users, record, true, nil), 409, nil)
	path := users + "/" + account.ID
	check(t, send("GET", path, nil, true, nil), 200, nil)
	login := func(code string, want int) *http.Cookie {
		t.Helper()
		begin := send("POST", "/api/org/begin", object{}, false, nil)
		var target struct{ URL string }
		check(t, begin, 200, &target)
		u, err := url.Parse(target.URL)
		if err != nil {
			t.Fatal(err)
		}
		mu.Lock()
		nonce, challenge = u.Query().Get("nonce"), u.Query().Get("code_challenge")
		mu.Unlock()
		if nonce == "" || challenge == "" || u.Query().Get("code_challenge_method") != "S256" {
			t.Fatal("incomplete challenge")
		}
		binding := begin.Result().Cookies()[0]
		callback := "/api/org/callback?code=" + code + "&state=" + u.Query().Get("state")
		check(t, send("GET", callback, nil, false, nil), 403, nil)
		result := send("GET", callback, nil, false, binding)
		check(t, result, want, nil)
		check(t, send("GET", callback, nil, false, binding), 403, nil)
		for _, cookie := range result.Result().Cookies() {
			if cookie.Name == sessionCookie {
				return cookie
			}
		}
		if want == 303 {
			t.Fatal("missing session")
		}
		return nil
	}
	for _, code := range []string{"missing-mfa", "different-group", "different-subject", "old"} {
		login(code, 403)
	}
	cookie := login("current", 303)
	if !cookie.Secure || !cookie.HttpOnly || cookie.SameSite != http.SameSiteStrictMode {
		t.Fatal("session controls missing")
	}
	signed := caller{h: app, cookie: cookie, csrf: csrf(cookie.Value)}
	check(t, signed.call("GET", "/api/clinic/day", nil), 200, nil)
	check(t, signed.call("GET", "/api/clinic/accounts", nil), 403, nil)
	owner.h = app
	visit := startVisit(t, owner, "Fictional registered")
	roster := owner.call("GET", "/api/clinic/roster", nil)
	check(t, roster, 200, nil)
	if !strings.Contains(roster.Body.String(), "Fictional clinician") || strings.Contains(roster.Body.String(), "Dr Example") {
		t.Fatal("wrong roster")
	}
	queue := signed.call("GET", "/api/clinic/day", nil)
	if !strings.Contains(queue.Body.String(), visit.VisitID) {
		t.Fatal("sole active clinician did not get the visit")
	}
	if _, err = db.DB.Exec("UPDATE sessions SET authenticated_at=now()-interval '1 hour' WHERE account_id=$1", account.ID); err != nil {
		t.Fatal(err)
	}
	check(t, signed.call("POST", "/api/reauth", object{"password": clinicianPassword}), 403, nil)
	record["active"] = false
	check(t, send("PUT", path, record, true, nil), 200, nil)
	check(t, signed.call("GET", "/api/clinic/day", nil), 401, nil)
	login("current", 403)
	if strings.Contains(owner.call("GET", "/api/clinic/roster", nil).Body.String(), "Fictional clinician") {
		t.Fatal("disabled clinician offered")
	}
	var linked bool
	if err = db.DB.QueryRow("SELECT clinician_id IS NOT NULL FROM visits WHERE id=$1", visit.VisitID).Scan(&linked); err != nil || linked {
		t.Fatal("assignment survived offboarding", err)
	}
	check(t, send("DELETE", path, nil, true, nil), 204, nil)
	check(t, send("GET", path, nil, true, nil), 404, nil)
}

func TestOrgConfiguration(t *testing.T) {
	cfg := identitySettings{Issuer: "http://invalid.test"}
	if _, err := newIdentity(cfg, "https://health.test", http.DefaultTransport); err == nil {
		t.Fatal("plaintext")
	}
	if err := (&Server{}).ConfigureIdentity("missing"); err == nil {
		t.Fatal("missing https clinic")
	}
}
