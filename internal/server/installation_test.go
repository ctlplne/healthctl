package server

import (
	"context"
	"encoding/base64"
	"io"
	"strings"
	"testing"

	"github.com/ctlplne/healthctl/internal/store"
)

// The same vector is checked by tests/test_recovery_kit.py.
func TestRecoveryKitFingerprint(t *testing.T) {
	key, _ := base64.StdEncoding.DecodeString("AAECAwQFBgcICQoLDA0ODxAREhMUFRYXGBkaGxwdHh8=")
	if got := store.FingerprintForTest(key); got != "5bde-af0d-59df" {
		t.Fatalf("fingerprint %s differs from the recovery kit script", got)
	}
}

func TestInstallationSafetyPostgres(t *testing.T) {
	db, _, _ := testStore(t)
	s := newTestServer(db, io.Discard)
	c := caller{h: s.Handler()}
	check(t, c.call("GET", "/api/installation/safety", nil), 401, nil)
	c.signup(t)
	var safety struct {
		RecoveryKit struct {
			Confirmed, NeedsRecheck bool
			Command                 string
		}
		Backup struct {
			Recorded        bool
			LastSuccess     *string
			LastError       string
			DestinationKind string
		}
	}
	check(t, c.call("GET", "/api/installation/safety", nil), 200, &safety)
	if safety.RecoveryKit.Confirmed || safety.Backup.Recorded || safety.RecoveryKit.Command == "" {
		t.Fatalf("a new installation must ask for a recovery kit and show no backup: %+v", safety)
	}
	check(t, c.call("POST", "/api/installation/recovery", object{"fingerprint": "0000-0000-0000"}), 400, nil)
	check(t, c.call("POST", "/api/installation/recovery", object{"fingerprint": db.RecoveryFingerprint()}), 200, &safety)
	if !safety.RecoveryKit.Confirmed {
		t.Fatal("the matching fingerprint was not accepted")
	}
	if _, err := db.DB.ExecContext(context.Background(), "INSERT INTO backup_status(id,last_attempt,last_success,last_error,destination_kind) VALUES(1,now(),now(),'','host')"); err != nil {
		t.Fatal(err)
	}
	check(t, c.call("GET", "/api/installation/safety", nil), 200, &safety)
	if !safety.Backup.Recorded || safety.Backup.LastSuccess == nil || safety.Backup.DestinationKind != "host" {
		t.Fatalf("backup status was not shown: %+v", safety.Backup)
	}
}

func TestBackupReadinessPostgres(t *testing.T) {
	s, db, owner, _, _ := clinic(t)
	scenarios := []struct {
		name, attempt, success, fault, state, readiness string
	}{
		{"recent", "now()", "now()", "", "current", "observed"},
		{"old", "now()-interval '4 days'", "now()-interval '4 days'", "", "overdue", "attention"},
		{"future", "now()+interval '4 days'", "now()+interval '4 days'", "", "clock", "attention"},
		{"inconsistent", "now()-interval '1 day'", "now()", "", "clock", "attention"},
		{"missing", "now()", "NULL", "", "missing", "missing"},
		{"failed", "now()", "now()-interval '1 day'", "fictional-private-message", "failed", "attention"},
		{"failed first backup", "now()", "NULL", "dump_failed", "failed", "attention"},
	}
	for _, tc := range scenarios {
		t.Run(tc.name, func(t *testing.T) {
			_, err := db.DB.Exec("INSERT INTO backup_status(id,last_attempt,last_success,last_error,destination_kind) VALUES(1,"+tc.attempt+","+tc.success+", $1, 'desktop_manual') ON CONFLICT(id) DO UPDATE SET last_attempt=excluded.last_attempt,last_success=excluded.last_success,last_error=excluded.last_error", tc.fault)
			if err != nil {
				t.Fatal(err)
			}
			var got struct {
				Backup struct {
					State      string
					AgeSeconds *int64
				}
			}
			reply := owner.call("GET", "/api/installation/safety", nil)
			check(t, reply, 200, &got)
			if strings.Contains(reply.Body.String(), "fictional-private-message") {
				t.Error("backup diagnostic included raw failure")
			}
			if got.Backup.State != tc.state {
				t.Errorf("status %q want %q", got.Backup.State, tc.state)
			}
			if tc.state == "overdue" && (got.Backup.AgeSeconds == nil || *got.Backup.AgeSeconds < 345600) {
				t.Error("no server age")
			}
			if tc.state == "clock" && got.Backup.AgeSeconds != nil {
				t.Error("invalid age reported")
			}
			var snapshot struct{ Checks []readinessCheck }
			response := owner.call("GET", "/api/installation/operations?download=1", nil)
			check(t, response, 200, &snapshot)
			if strings.Contains(response.Body.String(), "fictional-private-message") {
				t.Error("diagnostic included raw failure")
			}
			for _, check := range snapshot.Checks {
				if check.Area == "Backups" {
					if check.State != tc.readiness {
						t.Errorf("operations shows %s", check.State)
					}
					return
				}
			}
			t.Fatal("missing backup check")
		})
	}
	s.DesktopArchive = true
	var desktop struct {
		DesktopArchive bool
		RecoveryKit    struct {
			Command   string
			Confirmed bool
		}
	}
	check(t, owner.call("GET", "/api/installation/safety", nil), 200, &desktop)
	if !desktop.DesktopArchive || desktop.RecoveryKit.Command != "" || desktop.RecoveryKit.Confirmed {
		t.Fatal("desktop advertised a checkout command or claimed a recovery kit")
	}
}
