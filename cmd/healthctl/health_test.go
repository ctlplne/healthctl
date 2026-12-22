package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHealthURLFollowsListenAddress(t *testing.T) {
	for listen, want := range map[string]string{
		":8080":          "http://127.0.0.1:8080/readyz",
		"127.0.0.1:8437": "http://127.0.0.1:8437/readyz",
		"0.0.0.0:9000":   "http://127.0.0.1:9000/readyz",
		"[::]:9001":      "http://127.0.0.1:9001/readyz",
		"[::1]:9002":     "http://[::1]:9002/readyz",
	} {
		if got := healthURL(listen); got != want {
			t.Fatalf("%s: got %s, want %s", listen, got, want)
		}
	}
}

func TestHealthcheckSeparatesLiveFromReady(t *testing.T) {
	for _, key := range []string{"HEALTHCTL_TLS_CERT_FILE", "HEALTHCTL_TLS_KEY_FILE", "HEALTHCTL_TLS_CA_FILE"} {
		t.Setenv(key, "")
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(200) })
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(503) })
	instance := httptest.NewServer(mux)
	defer instance.Close()
	t.Setenv("CLINICAL_LISTEN", instance.Listener.Addr().String())
	if healthcheck(false) || !healthcheck(true) {
		t.Fatal("an unavailable database must block readiness without forcing restarts")
	}
	instance.Close()
	if healthcheck(true) {
		t.Fatal("stopped server passed liveness")
	}
}
