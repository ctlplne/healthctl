package server

import (
	"crypto/sha256"
	"fmt"
	"testing"
	"time"
)

func TestLinkDisplayPostgres(t *testing.T) {
	s, db, owner, desk, doctor := clinic(t)
	first := startVisit(t, desk, "Fictional Robin")
	path := "/api/clinic/visits/" + first.VisitID + "/link"
	status := path + "/status"
	person := openVisit(t, s.Handler(), first.Token, nil)
	check(t, person.call("GET", status, nil), 403, nil)
	check(t, doctor.call("GET", status, nil), 403, nil)

	hidden := func(c caller) {
		t.Helper()
		var fields object
		check(t, c.call("GET", status, nil), 200, &fields)
		if len(fields) != 1 || fields["active"] != false {
			t.Fatal("expected inactive display only")
		}
	}
	visible := func(c caller, v visitLink) {
		t.Helper()
		var fields object
		res := c.call("GET", status, nil)
		check(t, res, 200, &fields)
		ms, ok := fields["remainingMs"].(float64)
		if !ok || ms <= 0 || ms > float64(visitLinkLife.Milliseconds()) || res.Header().Get("Cache-Control") != "no-store" ||
			len(fields) != 3 || fields["active"] != true || fields["linkVersion"] != v.LinkVersion ||
			len(v.LinkVersion) != 64 || v.LinkVersion == v.Token || v.LinkVersion == fmt.Sprintf("%x", sha256.Sum256([]byte(v.Token))) {
			t.Fatal("invalid or overbroad status response")
		}
	}
	session := sha256.Sum256([]byte(desk.cookie.Value))
	var before, after time.Time
	if err := db.DB.QueryRow("UPDATE sessions SET last_seen=now()-interval '2 minutes' WHERE digest=$1 RETURNING last_seen", session[:]).Scan(&before); err != nil {
		t.Fatal(err)
	}
	visible(desk, first)
	if err := db.DB.QueryRow("SELECT last_seen FROM sessions WHERE digest=$1", session[:]).Scan(&after); err != nil || !after.Equal(before) {
		t.Fatal("background refresh extended the session", err)
	}
	hidden(owner)
	var replacement visitLink
	check(t, desk.call("POST", path, nil), 200, &replacement)
	if first.LinkVersion == replacement.LinkVersion {
		t.Fatal("same issuer replacement failed to rotate display version")
	}
	visible(desk, replacement)
	check(t, owner.call("POST", path, nil), 200, &replacement)
	hidden(desk)
	visible(owner, replacement)
	check(t, desk.call("DELETE", path, nil), 200, nil)
	hidden(owner)
	check(t, desk.call("POST", path, nil), 200, &replacement)
	if _, err := db.DB.Exec("UPDATE visits SET link_expires_at=now()-interval '1 second' WHERE id=$1", first.VisitID); err != nil {
		t.Fatal(err)
	}
	hidden(desk)
	if _, err := db.DB.Exec("UPDATE sessions SET last_seen=now()-interval '1 day' WHERE digest=$1", session[:]); err != nil {
		t.Fatal(err)
	}
	check(t, desk.call("GET", status, nil), 401, nil)
}
