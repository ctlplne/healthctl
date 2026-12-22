package server

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/ctlplne/healthctl/internal/clinical"
	"github.com/ctlplne/healthctl/internal/store"
)

const staffPassword, clinicianPassword = "A synthetic staff password!", "A synthetic clinician password!"

// clinic sets up an installation in clinic mode with an owner, a demo
// provider, a staff account and a clinician account.
func clinic(t *testing.T) (*Server, *store.Store, caller, caller, caller) {
	t.Helper()
	db, _, _ := testStore(t)
	s := newTestServer(db, io.Discard)
	s.ClinicMode = true
	h := s.Handler()
	owner := caller{h: h}
	owner.signup(t)
	selectProvider(t, owner, clinical.ProviderRef{Kind: "demo", Model: "synthetic", Structured: "auto"})
	check(t, owner.call("POST", "/api/clinic/accounts", object{"username": "synthetic-desk", "password": staffPassword, "role": "staff", "displayName": "Front desk"}), 200, nil)
	check(t, owner.call("POST", "/api/clinic/accounts", object{"username": "synthetic-doctor", "password": clinicianPassword, "role": "clinician", "displayName": "Dr Example"}), 200, nil)
	return s, db, owner, signIn(t, h, "synthetic-desk", staffPassword, "staff"), signIn(t, h, "synthetic-doctor", clinicianPassword, "clinician")
}

func signIn(t *testing.T, h http.Handler, username, password, role string) caller {
	t.Helper()
	c := caller{h: h}
	w := c.call("POST", "/api/login", object{"username": username, "password": password})
	var s struct {
		CSRF, Role, AccountName string
		Authenticated           bool
	}
	check(t, w, 200, &s)
	if !s.Authenticated || s.Role != role || s.CSRF == "" {
		t.Fatalf("sign-in as %s: %+v", role, s)
	}
	c.csrf, c.cookie = s.CSRF, w.Result().Cookies()[0]
	return c
}

type visitLink struct{ VisitID, PatientID, Token, LinkVersion string }

func startVisit(t *testing.T, staff caller, name string) visitLink {
	t.Helper()
	var p struct{ Patient store.Patient }
	check(t, staff.call("POST", "/api/clinic/patients", object{"name": name, "recordNumber": "SYN-001", "birthYear": 1984}), 200, &p)
	var v visitLink
	check(t, staff.call("POST", "/api/clinic/visits", object{"patientId": p.Patient.ID}), 200, &v)
	if len(v.Token) != 64 || v.PatientID != p.Patient.ID {
		t.Fatalf("visit link: %+v", v)
	}
	return v
}

func openVisit(t *testing.T, h http.Handler, token string, from *caller) caller {
	t.Helper()
	c := caller{h: h}
	if from != nil {
		c.cookie = from.cookie
	}
	w := c.call("POST", "/api/visit/open", object{"token": token})
	var s struct{ CSRF, Role string }
	check(t, w, 200, &s)
	if s.Role != "patient" {
		t.Fatalf("a visit link must open a patient session, got %q", s.Role)
	}
	c.csrf, c.cookie = s.CSRF, w.Result().Cookies()[0]
	return c
}

func visitIntake() object {
	return object{"requestId": token(12), "pregnancyRelated": false, "urgentNow": false, "age": 41, "noticeVersion": clinical.NoticeVersion, "concern": clinical.DemoConcern}
}

// agreedIntake is an intake that agrees to the notice the visit shows now.
func agreedIntake(t *testing.T, patient caller) object {
	t.Helper()
	var info struct{ Consent VisitConsent }
	check(t, patient.call("GET", "/api/visit", nil), 200, &info)
	if len(info.Consent.Lines) == 0 || info.Consent.Version == "" {
		t.Fatalf("a visit must show its notice: %+v", info.Consent)
	}
	in := visitIntake()
	in["consentVersion"] = info.Consent.Version
	return in
}

// With clinic mode off nothing new is reachable, and accounts and links
// created while it was on stop working.
func TestClinicModeOffChangesNothingPostgres(t *testing.T) {
	s, db, owner, staff, _ := clinic(t)
	link := startVisit(t, staff, "Synthetic Patient")
	patient := openVisit(t, s.Handler(), link.Token, nil)
	check(t, patient.call("GET", "/api/visit", nil), 200, nil)

	off := newTestServer(db, io.Discard)
	h := off.Handler()
	owner.h, staff.h, patient.h = h, h, h
	for _, path := range []string{"/api/clinic/accounts", "/api/clinic/day", "/api/clinic/patients", "/api/clinic/audit", "/api/visit"} {
		check(t, owner.call("GET", path, nil), 404, nil)
	}
	check(t, owner.call("POST", "/api/visit/open", object{"token": link.Token}), 404, nil)
	// The owner's workspace is as it was.
	check(t, owner.call("GET", "/api/encounters", nil), 200, nil)
	check(t, owner.call("GET", "/api/settings", nil), 200, nil)
	var session struct {
		Authenticated bool
		ClinicMode    bool
		Role          string
	}
	check(t, owner.call("GET", "/api/session", nil), 200, &session)
	if !session.Authenticated || session.ClinicMode || session.Role != "owner" {
		t.Fatalf("owner session with clinic mode off: %+v", session)
	}
	// Staff and patient sessions are void, and a staff account can't sign in.
	check(t, staff.call("GET", "/api/encounters", nil), 401, nil)
	check(t, patient.call("GET", "/api/encounters", nil), 401, nil)
	fresh := caller{h: h}
	check(t, fresh.call("POST", "/api/login", object{"username": "synthetic-desk", "password": staffPassword}), 401, nil)
}

func TestClinicRolesPostgres(t *testing.T) {
	s, db, owner, staff, clinician := clinic(t)
	h := s.Handler()
	demo := clinical.ProviderRef{Kind: "demo", Model: "synthetic", Structured: "auto"}
	var personal struct{ ID string }
	check(t, owner.call("POST", "/api/encounters", intake(demo, clinical.DemoConcern)), 200, &personal)

	// An account can't take the owner's username or another account's.
	check(t, owner.call("POST", "/api/clinic/accounts", object{"username": "synthetic-owner", "password": staffPassword, "role": "staff", "displayName": "X"}), 409, nil)
	check(t, owner.call("POST", "/api/clinic/accounts", object{"username": "synthetic-desk", "password": staffPassword, "role": "staff", "displayName": "X"}), 409, nil)
	check(t, owner.call("POST", "/api/clinic/accounts", object{"username": "synthetic-admin", "password": staffPassword, "role": "owner", "displayName": "X"}), 400, nil)

	// Staff register a patient and start a visit, and see status only.
	link := startVisit(t, staff, "Synthetic Patient")
	var day struct {
		Clinical bool
		Visits   []map[string]any
	}
	check(t, staff.call("GET", "/api/clinic/day", nil), 200, &day)
	if day.Clinical || len(day.Visits) != 1 || day.Visits[0]["status"] != "not_started" || day.Visits[0]["encounterId"] != nil {
		t.Fatalf("staff day list: %+v", day)
	}
	// Staff reach nothing else: no histories, settings, accounts or audit log.
	for _, path := range []string{"/api/encounters", "/api/settings", "/api/clinic/accounts", "/api/clinic/audit", "/api/encounters/" + personal.ID, "/api/encounters/" + personal.ID + "/report", "/api/diary", "/api/visit"} {
		check(t, staff.call("GET", path, nil), 403, nil)
	}
	check(t, staff.call("POST", "/api/encounters", intake(demo, clinical.DemoConcern)), 403, nil)
	check(t, staff.call("DELETE", "/api/encounters/"+personal.ID, nil), 403, nil)

	// The patient opens the link. Their session reads and fills in one history.
	patient := openVisit(t, h, link.Token, nil)
	var info struct {
		PatientName, EncounterID, Destination string
		SuggestedAge                          int
	}
	check(t, patient.call("GET", "/api/visit", nil), 200, &info)
	if info.PatientName != "Synthetic Patient" || info.EncounterID != "" || info.SuggestedAge < 40 {
		t.Fatalf("visit info: %+v", info)
	}
	var e clinical.Encounter
	check(t, patient.call("POST", "/api/visit/start", agreedIntake(t, patient)), 200, &e)
	if e.ID == "" || !e.GuidedHistory || e.Provider.Kind != "demo" {
		t.Fatalf("visit history: %+v", e.EncounterIdentity)
	}
	// Starting again returns the same history.
	var again clinical.Encounter
	check(t, patient.call("POST", "/api/visit/start", agreedIntake(t, patient)), 200, &again)
	if again.ID != e.ID {
		t.Fatal("a visit must have one history")
	}
	check(t, patient.call("GET", "/api/encounters/"+e.ID, nil), 200, &e)
	check(t, patient.call("GET", "/api/encounters/"+e.ID+"/report", nil), 200, nil)
	command(t, patient, &e, object{"action": "review"})
	// The patient can't request topics, change the model, download, delete,
	// list histories, read settings, or reach anyone else's record.
	for _, action := range []string{"assess", "change_provider", "witness", "add_outcome", "clinician_feedback"} {
		check(t, patient.call("POST", "/api/encounters/"+e.ID+"/actions", object{"action": action, "requestId": token(12), "revision": e.Revision}), 403, nil)
	}
	for _, path := range []string{"/api/encounters", "/api/settings", "/api/clinic/day", "/api/clinic/patients", "/api/encounters/" + e.ID + "/export", "/api/encounters/" + e.ID + "/fhir", "/api/encounters/" + e.ID + "/brief", "/api/encounters/" + e.ID + "/usage"} {
		check(t, patient.call("GET", path, nil), 403, nil)
	}
	check(t, patient.call("GET", "/api/encounters/"+personal.ID, nil), 404, nil)
	check(t, patient.call("POST", "/api/encounters/"+personal.ID+"/actions", object{"action": "review", "requestId": token(12), "revision": 1}), 404, nil)
	check(t, patient.call("DELETE", "/api/encounters/"+e.ID, nil), 403, nil)
	check(t, patient.call("POST", "/api/encounters", intake(demo, clinical.DemoConcern)), 403, nil)

	// A second patient can't read the first one's history.
	other := openVisit(t, h, startVisit(t, staff, "Second Synthetic Patient").Token, nil)
	check(t, other.call("GET", "/api/encounters/"+e.ID, nil), 404, nil)

	// The clinician sees the day with warnings and completeness, and reads
	// the history, but can't change it or see the owner's own encounters.
	check(t, clinician.call("GET", "/api/clinic/day", nil), 200, &day)
	if !day.Clinical || len(day.Visits) != 2 || day.Visits[0]["encounterId"] != e.ID || day.Visits[0]["completeness"] == nil || day.Visits[0]["status"] != "in_progress" {
		t.Fatalf("clinician day list: %+v", day.Visits)
	}
	for _, path := range []string{"", "/brief", "/report"} {
		check(t, clinician.call("GET", "/api/encounters/"+e.ID+path, nil), 200, nil)
	}
	check(t, clinician.call("POST", "/api/encounters/"+e.ID+"/actions", object{"action": "review", "requestId": token(12), "revision": e.Revision}), 403, nil)
	check(t, clinician.call("DELETE", "/api/encounters/"+e.ID, nil), 403, nil)
	check(t, clinician.call("GET", "/api/encounters/"+personal.ID, nil), 404, nil)
	check(t, clinician.call("GET", "/api/encounters", nil), 403, nil)
	check(t, clinician.call("POST", "/api/clinic/patients", object{"name": "X"}), 403, nil)
	check(t, clinician.call("POST", "/api/clinic/visits", object{"patientId": link.PatientID}), 403, nil)
	// A download needs the clinician's own recent password.
	check(t, clinician.call("GET", "/api/encounters/"+e.ID+"/export", nil), 200, nil)
	if _, err := db.DB.Exec("UPDATE sessions SET authenticated_at=now()-interval '1 hour'"); err != nil {
		t.Fatal(err)
	}
	var reauth struct{ Reauth bool }
	check(t, clinician.call("GET", "/api/encounters/"+e.ID+"/export", nil), 403, &reauth)
	if !reauth.Reauth {
		t.Fatal("a clinician's download must ask for the password again")
	}
	check(t, clinician.call("POST", "/api/reauth", object{"password": "A synthetic owner password!"}), 401, nil)
	check(t, clinician.call("POST", "/api/reauth", object{"password": clinicianPassword}), 200, nil)
	check(t, clinician.call("GET", "/api/encounters/"+e.ID+"/fhir", nil), 200, nil)
	// The ABDM record names the registered patient; the history alone does not.
	record := clinician.call("GET", "/api/encounters/"+e.ID+"/abdm", nil)
	if body := record.Body.String(); record.Code != 200 || !strings.Contains(body, "OPConsultRecord") || !strings.Contains(body, "SYN-001") || !strings.Contains(body, "Synthetic Patient") {
		t.Fatalf("ABDM record: %d %.200s", record.Code, body)
	}
	check(t, staff.call("GET", "/api/encounters/"+e.ID+"/abdm", nil), 403, nil)
	check(t, patient.call("GET", "/api/encounters/"+e.ID+"/abdm", nil), 403, nil)

	// Legacy clients above still work. Web exports bind to the reviewed
	// revision. Refuse a mismatch or ambiguous request before writing a file.
	current, err := db.Get(t.Context(), 1, e.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, format := range []string{"brief", "report", "fhir", "export", "abdm"} {
		path := "/api/encounters/" + e.ID + "/" + format + "?revision="
		rev := strconv.Itoa(current.Revision)
		check(t, clinician.call("GET", path+rev, nil), 200, nil)
		for _, badRev := range []string{"", "0", rev + "&revision=0"} {
			w := clinician.call("GET", path+badRev, nil)
			check(t, w, 409, nil)
			if w.Header().Get("Content-Disposition") != "" || bytes.Contains(w.Body.Bytes(), []byte("SYN-001")) {
				t.Fatal("stale revision disclosed a file")
			}
		}
	}

	// Every one of those reads is in the audit log with who made it.
	var audit struct {
		Events []struct{ Actor, Event, EncounterID, PatientID string }
	}
	check(t, owner.call("GET", "/api/clinic/audit", nil), 200, &audit)
	seen := map[string]bool{}
	for _, ev := range audit.Events {
		if ev.EncounterID == e.ID {
			seen[strings.SplitN(ev.Actor, ":", 2)[0]+" "+ev.Event] = true
		}
		if strings.HasPrefix(ev.Actor, "patient:") && ev.Actor != "patient:"+link.VisitID && ev.EncounterID == e.ID {
			t.Fatalf("another visit touched this history: %+v", ev)
		}
	}
	for _, want := range []string{"clinician access GET /api/encounters/{id}", "clinician access GET /api/encounters/{id}/brief", "clinician access GET /api/encounters/{id}/export",
		"patient access GET /api/encounters/{id}", "patient access POST /api/encounters/{id}/actions", "patient visit_history_started"} {
		if !seen[want] {
			t.Errorf("audit log is missing %q: %+v", want, seen)
		}
	}

	// Removing an account ends its sessions.
	var accounts struct {
		Accounts []struct {
			ID   int
			Role string
		}
	}
	check(t, owner.call("GET", "/api/clinic/accounts", nil), 200, &accounts)
	for _, a := range accounts.Accounts {
		if a.Role == "clinician" {
			// Removing an account needs the owner's recent password.
			check(t, owner.call("DELETE", "/api/clinic/accounts/"+strconv.Itoa(a.ID), nil), 403, &reauth)
			check(t, owner.call("POST", "/api/reauth", object{"password": "A synthetic owner password!"}), 200, nil)
			check(t, owner.call("DELETE", "/api/clinic/accounts/"+strconv.Itoa(a.ID), nil), 200, nil)
		}
	}
	check(t, clinician.call("GET", "/api/clinic/day", nil), 401, nil)
}

func TestVisitLinkPostgres(t *testing.T) {
	s, db, _, staff, _ := clinic(t)
	h := s.Handler()
	link := startVisit(t, staff, "Synthetic Patient")
	anon := caller{h: h}
	check(t, anon.call("POST", "/api/visit/open", object{"token": strings.Repeat("0", 64)}), 401, nil)
	check(t, anon.call("POST", "/api/visit/open", object{"token": "short"}), 401, nil)

	// Opening the link on the staff member's browser ends the staff session
	// there: handing over the device hands over the patient session only.
	patient := openVisit(t, h, link.Token, &staff)
	check(t, staff.call("GET", "/api/clinic/day", nil), 401, nil)
	check(t, patient.call("GET", "/api/visit", nil), 200, nil)
	check(t, patient.call("GET", "/api/clinic/day", nil), 403, nil)

	// The link token is stored only as a hash.
	var stored []byte
	if err := db.DB.QueryRow("SELECT link_digest FROM visits WHERE id=$1", link.VisitID).Scan(&stored); err != nil || bytes.Contains(stored, []byte(link.Token)) || len(stored) != 32 {
		t.Fatalf("link storage: %v %d", err, len(stored))
	}

	// A new link cancels the old one and ends the session opened with it.
	staff = signIn(t, h, "synthetic-desk", staffPassword, "staff")
	var fresh visitLink
	check(t, staff.call("POST", "/api/clinic/visits/"+link.VisitID+"/link", nil), 200, &fresh)
	if fresh.Token == link.Token || fresh.VisitID != link.VisitID {
		t.Fatalf("reissued link: %+v", fresh)
	}
	check(t, patient.call("GET", "/api/visit", nil), 401, nil)
	check(t, anon.call("POST", "/api/visit/open", object{"token": link.Token}), 401, nil)
	patient = openVisit(t, h, fresh.Token, nil)

	// An expired link is refused and its session has ended.
	if _, err := db.DB.Exec("UPDATE visits SET link_expires_at=now()-interval '1 minute'; UPDATE sessions SET expires_at=now()-interval '1 minute' WHERE visit_id IS NOT NULL"); err != nil {
		t.Fatal(err)
	}
	check(t, anon.call("POST", "/api/visit/open", object{"token": fresh.Token}), 401, nil)
	check(t, patient.call("GET", "/api/visit", nil), 401, nil)

	// Visits can't start before the owner has chosen a model provider.
	if _, err := db.DB.Exec(`UPDATE owners SET provider='{"kind":"","model":"","endpoint":"","structured":"auto"}'`); err != nil {
		t.Fatal(err)
	}
	check(t, staff.call("POST", "/api/clinic/visits", object{"patientId": link.PatientID}), 409, nil)
}

// Patient records are encrypted with the data key and survive key rotation.
func TestPatientRecordsAreEncryptedAndRotatedPostgres(t *testing.T) {
	db, dsn, _ := isolatedStore(t, true)
	ctx := context.Background()
	if _, err := db.DB.Exec("INSERT INTO owners(id,username,password_hash) VALUES(1,'synthetic-owner','x')"); err != nil {
		t.Fatal(err)
	}
	p := store.Patient{ID: "synthetic-patient-1", Name: "Synthetic Patient Name", RecordNumber: "SYN-777", BirthYear: 1990}
	if err := db.SavePatient(ctx, 1, p); err != nil {
		t.Fatal(err)
	}
	var before []byte
	if err := db.DB.QueryRow("SELECT payload FROM patients WHERE id=$1", p.ID).Scan(&before); err != nil || bytes.Contains(before, []byte("Synthetic")) || bytes.Contains(before, []byte("SYN-777")) {
		t.Fatalf("a patient record must not be stored in the clear: %v", err)
	}
	next := bytes.Repeat([]byte{0x5a}, 32)
	if err := db.Rotate(ctx, next); err != nil {
		t.Fatal(err)
	}
	reopened, err := store.Open(ctx, dsn, next)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.DB.Close()
	var after []byte
	reopened.DB.QueryRow("SELECT payload FROM patients WHERE id=$1", p.ID).Scan(&after)
	if bytes.Equal(before, after) {
		t.Fatal("rotation left a patient record under the old data key")
	}
	if got, err := reopened.Patient(ctx, 1, p.ID); err != nil || got != p {
		t.Fatalf("the rotated installation can't read its patient records: %+v %v", got, err)
	}
}

// A history can't start until the patient agrees to the notice as it reads
// now, and the visit records which notice that was.
func TestVisitConsentPostgres(t *testing.T) {
	s, db, _, staff, _ := clinic(t)
	h := s.Handler()
	link := startVisit(t, staff, "Synthetic Patient")
	patient := openVisit(t, h, link.Token, nil)
	check(t, patient.call("POST", "/api/visit/start", visitIntake()), 409, nil)
	stale := agreedIntake(t, patient)
	// The clinic changes what the notice says: the earlier agreement is void.
	s.ClinicName, s.RetentionDays = "Synthetic Hospital", 90
	check(t, patient.call("POST", "/api/visit/start", stale), 409, nil)
	var info struct{ Consent VisitConsent }
	check(t, patient.call("GET", "/api/visit", nil), 200, &info)
	if text := strings.Join(info.Consent.Lines, " "); !strings.Contains(text, "Synthetic Hospital") || !strings.Contains(text, "90 days") || info.Consent.Version == stale["consentVersion"] {
		t.Fatalf("the notice must name the clinic and its retention period under a new version: %+v", info.Consent)
	}
	var none int
	if err := db.DB.QueryRow("SELECT count(*) FROM visits WHERE consent_version IS NOT NULL OR encounter_id IS NOT NULL").Scan(&none); err != nil || none != 0 {
		t.Fatalf("a refused start must leave no history and no consent: %d %v", none, err)
	}
	check(t, patient.call("POST", "/api/visit/start", agreedIntake(t, patient)), 200, nil)
	var version string
	var recent bool
	if err := db.DB.QueryRow("SELECT consent_version, consent_at > now() - interval '1 minute' FROM visits WHERE id=$1", link.VisitID).Scan(&version, &recent); err != nil || version != info.Consent.Version || !recent {
		t.Fatalf("recorded consent: %q %t %v", version, recent, err)
	}
}

// Only the owner can delete a patient record. Deleting it removes the visits,
// the histories and the patient's session, and leaves an audit row.
func TestPatientDeletionPostgres(t *testing.T) {
	s, db, owner, staff, clinician := clinic(t)
	h := s.Handler()
	link := startVisit(t, staff, "Synthetic Patient")
	other := startVisit(t, staff, "Synthetic Other")
	patient := openVisit(t, h, link.Token, nil)
	var e struct{ ID string }
	check(t, patient.call("POST", "/api/visit/start", agreedIntake(t, patient)), 200, &e)
	check(t, clinician.call("GET", "/api/encounters/"+e.ID, nil), 200, nil)

	path := "/api/clinic/patients/" + link.PatientID
	check(t, staff.call("DELETE", path, nil), 403, nil)
	check(t, clinician.call("DELETE", path, nil), 403, nil)
	check(t, patient.call("DELETE", path, nil), 403, nil)
	check(t, owner.call("DELETE", "/api/clinic/patients/no-such-patient", nil), 404, nil)
	var out struct {
		Deleted   bool
		Histories int
	}
	check(t, owner.call("DELETE", path, nil), 200, &out)
	if !out.Deleted || out.Histories != 1 {
		t.Fatalf("deletion result: %+v", out)
	}
	check(t, clinician.call("GET", "/api/encounters/"+e.ID, nil), 404, nil)
	check(t, patient.call("GET", "/api/visit", nil), 401, nil)
	check(t, caller{h: h}.call("POST", "/api/visit/open", object{"token": link.Token}), 401, nil)
	var patients, visits, encounters, sessions, audit int
	if err := db.DB.QueryRow(`SELECT (SELECT count(*) FROM patients WHERE id=$1), (SELECT count(*) FROM visits WHERE patient_id=$1),
		(SELECT count(*) FROM encounters WHERE id=$2), (SELECT count(*) FROM sessions WHERE visit_id=$3),
		(SELECT count(*) FROM audit_events WHERE event='patient_deleted' AND actor='owner' AND patient_id=$1)`, link.PatientID, e.ID, link.VisitID).Scan(&patients, &visits, &encounters, &sessions, &audit); err != nil {
		t.Fatal(err)
	}
	if patients+visits+encounters+sessions != 0 || audit != 1 {
		t.Fatalf("after deletion: patients=%d visits=%d encounters=%d sessions=%d audit=%d", patients, visits, encounters, sessions, audit)
	}
	// The other patient is untouched.
	if _, err := db.Patient(context.Background(), 1, other.PatientID); err != nil {
		t.Fatalf("deleting one patient removed another: %v", err)
	}
}

// With a retention period set, records are removed that many days after the
// patient's last visit, and not before. With none set, nothing is removed.
func TestPatientRetentionPostgres(t *testing.T) {
	s, db, _, staff, _ := clinic(t)
	ctx := context.Background()
	old, recent := startVisit(t, staff, "Synthetic Old"), startVisit(t, staff, "Synthetic Recent")
	age := func(days int, patient string) {
		t.Helper()
		if _, err := db.DB.Exec("UPDATE visits SET visit_day=current_date-$1::int WHERE patient_id=$2", days, patient); err != nil {
			t.Fatal(err)
		}
		if _, err := db.DB.Exec("UPDATE patients SET created_at=now()-make_interval(days => $1::int) WHERE id=$2", days, patient); err != nil {
			t.Fatal(err)
		}
	}
	age(31, old.PatientID)
	age(30, recent.PatientID)
	if n, err := s.SweepRetention(ctx); err != nil || n != 0 {
		t.Fatalf("no retention period must keep everything: %d %v", n, err)
	}
	s.RetentionDays = 30
	if n, err := s.SweepRetention(ctx); err != nil || n != 1 {
		t.Fatalf("one record is past 30 days: %d %v", n, err)
	}
	if _, err := db.Patient(ctx, 1, old.PatientID); err == nil {
		t.Fatal("the record past retention is still there")
	}
	if _, err := db.Patient(ctx, 1, recent.PatientID); err != nil {
		t.Fatalf("a record exactly at the period must be kept: %v", err)
	}
	var logged int
	if err := db.DB.QueryRow("SELECT count(*) FROM audit_events WHERE event='patient_expired' AND actor='system' AND patient_id=$1", old.PatientID).Scan(&logged); err != nil || logged != 1 {
		t.Fatalf("retention audit: %d %v", logged, err)
	}
	// A new visit today restarts the clock for an old record.
	age(400, recent.PatientID)
	check(t, staff.call("POST", "/api/clinic/visits", object{"patientId": recent.PatientID}), 200, nil)
	if n, err := s.SweepRetention(ctx); err != nil || n != 0 {
		t.Fatalf("a patient seen today must be kept: %d %v", n, err)
	}
}

// An ABHA number or address is kept as typed in a normal form; anything else
// is refused. Nothing is checked with ABDM.
func TestPatientABHAPostgres(t *testing.T) {
	_, _, _, staff, _ := clinic(t)
	var p struct{ Patient store.Patient }
	check(t, staff.call("POST", "/api/clinic/patients", object{"name": "Synthetic A", "abha": "91 7171 1611 7181"}), 200, &p)
	if p.Patient.ABHA != "91-7171-1611-7181" {
		t.Fatalf("ABHA number: %q", p.Patient.ABHA)
	}
	check(t, staff.call("POST", "/api/clinic/patients", object{"name": "Synthetic B", "abha": "Synthetic.Name@abdm"}), 200, &p)
	if p.Patient.ABHA != "synthetic.name@abdm" {
		t.Fatalf("ABHA address: %q", p.Patient.ABHA)
	}
	for _, bad := range []string{"1234", "123456789012345", "name@", "@abdm", "two words@abdm"} {
		check(t, staff.call("POST", "/api/clinic/patients", object{"name": "Synthetic C", "abha": bad}), 400, nil)
	}
}
