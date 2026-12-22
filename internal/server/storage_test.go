package server

import (
	"bytes"
	"fmt"
	"log"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
)

func TestFullStorageAdvice(t *testing.T) {
	for code, want := range map[string]int{"53100": 503, "XX000": 500} {
		var events bytes.Buffer
		s := Server{Logger: log.New(&events, "", 0)}
		w := httptest.NewRecorder()
		s.respondErr(w, fmt.Errorf("insert: %w", &pgconn.PgError{Code: code, Message: "private-row", Detail: "private-path"}))
		if w.Code != want || strings.Contains(events.String()+w.Body.String(), "private-") || !strings.Contains(w.Body.String(), "eventId") {
			t.Fatal(code)
		}
		if (want == 503) != (strings.Contains(w.Body.String(), "Reload and check") && strings.Contains(events.String(), "storage_full")) {
			t.Fatal("missing recovery advice")
		}
	}
}

func TestSessionInterruptionPostgres(t *testing.T) {
	_, db, owner, _, _ := clinic(t)
	tx, err := db.DB.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if _, err := tx.Exec("LOCK TABLE sessions IN ACCESS EXCLUSIVE MODE"); err != nil {
		t.Fatal(err)
	}
	// Do not hang the suite if the lookup ever loses its deadline.
	release := time.AfterFunc(12*time.Second, func() { _ = tx.Rollback() })
	defer release.Stop()
	const path = "/api/clinic/patients"
	input := object{"name": "Fictional partition", "recordNumber": "FIX-970"}
	start := time.Now()
	resp := owner.call("POST", path, input)
	check(t, resp, 503, nil)
	if time.Since(start) > 9*time.Second || !strings.Contains(resp.Body.String(), "Reload and check") ||
		strings.Contains(resp.Body.String(), "FIX-970") || resp.Header().Get("Set-Cookie") != "" {
		t.Fatal("missing bounded private recovery response")
	}
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	var rows int
	if err := db.DB.QueryRow("SELECT count(*) FROM patients").Scan(&rows); err != nil || rows != 0 {
		t.Fatalf("interrupted registration was applied: %v", err)
	}
	check(t, owner.call("POST", path, input), 200, nil)
	if err := db.DB.QueryRow("SELECT count(*) FROM patients").Scan(&rows); err != nil || rows != 1 {
		t.Fatalf("retry did not register exactly once: %v", err)
	}
}
