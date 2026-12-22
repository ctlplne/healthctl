package server

import (
	"bytes"
	"io"
	"strconv"
	"testing"

	"github.com/ctlplne/healthctl/internal/clinical"
)

func TestHouseholdScopesPostgres(t *testing.T) {
	db, _, _ := testStore(t)
	s := newTestServer(db, io.Discard)
	s.ClinicMode = true
	owner := caller{h: s.Handler()}
	owner.signup(t)
	demo := clinical.ProviderRef{Kind: "demo", Model: "synthetic", Structured: "auto"}
	selectProvider(t, owner, demo)
	var primary, other clinical.Encounter
	check(t, owner.call("POST", "/api/encounters", intake(demo, clinical.DemoConcern)), 200, &primary)
	req := object{"label": "Fictional Tess", "carer": "Fictional Pat", "relationship": "sister"}
	check(t, owner.call("POST", "/api/profiles", req), 400, nil)
	req["authorized"] = true
	var created struct{ ID int }
	check(t, owner.call("POST", "/api/profiles", req), 200, &created)
	if created.ID < 3 {
		t.Fatal("reserved identifier used")
	}
	var opaque []byte
	if err := db.DB.QueryRow("SELECT profile_payload FROM owners WHERE id=$1", created.ID).Scan(&opaque); err != nil || bytes.Contains(opaque, []byte("Fictional")) {
		t.Fatal("unencrypted profile", err)
	}
	change := func(from caller, id int) caller {
		w := from.call("POST", "/api/profiles/switch", object{"id": id})
		var session struct {
			CSRF      string
			ProfileID int
		}
		check(t, w, 200, &session)
		if session.CSRF == from.csrf || id > 2 && session.ProfileID != id {
			t.Fatal("session did not change")
		}
		check(t, from.call("GET", "/api/encounters", nil), 401, nil)
		return caller{h: from.h, cookie: w.Result().Cookies()[0], csrf: session.CSRF}
	}
	check(t, owner.call("POST", "/api/profiles/switch", object{"id": 2}), 403, nil)
	child := change(owner, created.ID)
	check(t, child.call("GET", "/api/encounters/"+primary.ID+"/export", nil), 404, nil)
	check(t, child.call("GET", "/api/clinic/day", nil), 403, nil)
	check(t, child.call("POST", "/api/evaluation", object{}), 403, nil)
	selectProvider(t, child, demo)
	check(t, child.call("POST", "/api/encounters", intake(demo, clinical.DemoConcern)), 200, &other)
	if other.AnsweredBy == "" || other.Answers[0].By == "" {
		t.Fatal("unattributed source")
	}
	owner = change(child, 1)
	check(t, owner.call("GET", "/api/encounters/"+other.ID, nil), 404, nil)
	path := "/api/profiles/" + strconv.Itoa(created.ID)
	check(t, owner.call("DELETE", path, object{}), 400, nil)
	check(t, owner.call("DELETE", path, object{"confirm": "DELETE"}), 200, nil)
	check(t, owner.call("POST", "/api/profiles/switch", object{"id": created.ID}), 404, nil)
	check(t, owner.call("GET", "/api/encounters/"+primary.ID, nil), 200, nil)
	if _, err := db.Get(t.Context(), created.ID, other.ID); err == nil {
		t.Fatal("orphan")
	}
}
