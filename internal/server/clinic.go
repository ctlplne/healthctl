package server

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/ctlplne/healthctl/internal/clinical"
	"github.com/ctlplne/healthctl/internal/provider"
	"github.com/ctlplne/healthctl/internal/store"
	"golang.org/x/crypto/bcrypt"
)

// Clinic mode lets staff start a history for a patient's visit, the patient
// fill it in through a visit link, and a clinician read it. See
// docs/decisions/0007-clinic-mode.md. It is off unless the installation sets
// CLINICAL_CLINIC_MODE=on, and a single-user installation is unaffected.

const (
	roleOwner     = "owner"
	roleStaff     = "staff"
	roleClinician = "clinician"
	rolePatient   = "patient"
)

// signedIn is who a signed-in request comes from.
type signedIn struct {
	Owner         int
	Role          string
	Account       int    // a staff or clinician account
	Visit         string // a patient session's visit
	Name          string
	raw           string
	authenticated time.Time
}

// actor names the signedIn in the audit log.
func (c signedIn) actor() string {
	switch c.Role {
	case rolePatient:
		return "patient:" + c.Visit
	case roleStaff, roleClinician:
		return c.Role + ":" + strconv.Itoa(c.Account)
	}
	return roleOwner
}

type callerKey struct{}

func callerOf(ctx context.Context) signedIn {
	c, _ := ctx.Value(callerKey{}).(signedIn)
	return c
}

// who identifies the session. With clinic mode off only the owner's sessions
// count, so a staff or patient session left over from when it was on is void.
func (s *Server) who(r *http.Request) (signedIn, error) {
	c, err := r.Cookie(sessionCookie)
	if err != nil || len(c.Value) != 64 {
		return signedIn{}, nil
	}
	digest := sha256.Sum256([]byte(c.Value))
	var out signedIn
	var account sql.NullInt64
	var visit, role, name sql.NullString
	err = s.Store.DB.QueryRowContext(r.Context(), `WITH s AS (UPDATE sessions SET last_seen=now() WHERE digest=$1 AND expires_at>now() AND last_seen>now()-make_interval(secs => $2)
		RETURNING owner_id, authenticated_at, account_id, visit_id)
		SELECT s.owner_id, s.authenticated_at, s.account_id, s.visit_id, a.role, a.display_name FROM s LEFT JOIN clinic_accounts a ON a.id=s.account_id`,
		digest[:], idleLimit().Seconds()).Scan(&out.Owner, &out.authenticated, &account, &visit, &role, &name)
	if errors.Is(err, sql.ErrNoRows) {
		return signedIn{}, nil
	}
	if err != nil {
		return signedIn{}, err
	}
	out.raw, out.Role = c.Value, roleOwner
	switch {
	case visit.Valid:
		out.Role, out.Visit = rolePatient, visit.String
	case account.Valid:
		out.Role, out.Account, out.Name = role.String, int(account.Int64), name.String
	}
	if out.Role != roleOwner && !s.ClinicMode {
		return signedIn{}, nil
	}
	return out, nil
}

// A route is closed to everyone but the owner unless it is listed here.
// encounter marks routes whose {id} must be an encounter the signedIn may see:
// one that belongs to a visit for a clinician, and the session's own for a patient.
type routeRule struct {
	roles     []string
	encounter bool
}

var clinicRoutes = map[string]routeRule{
	"POST /api/logout":                  {roles: []string{roleStaff, roleClinician, rolePatient}},
	"POST /api/reauth":                  {roles: []string{roleStaff, roleClinician}},
	"GET /api/encounters/{id}":          {roles: []string{roleClinician, rolePatient}, encounter: true},
	"POST /api/encounters/{id}/actions": {roles: []string{rolePatient}, encounter: true},
	"GET /api/encounters/{id}/report":   {roles: []string{roleClinician, rolePatient}, encounter: true},
	"GET /api/encounters/{id}/brief":    {roles: []string{roleClinician}, encounter: true},
	"GET /api/encounters/{id}/fhir":     {roles: []string{roleClinician}, encounter: true},
	"GET /api/encounters/{id}/abdm":     {roles: []string{roleClinician}, encounter: true},
	"GET /api/encounters/{id}/export":   {roles: []string{roleClinician}, encounter: true},
	"GET /api/clinic/day":               {roles: []string{roleStaff, roleClinician}},
	"GET /api/clinic/patients":          {roles: []string{roleStaff}},
	"POST /api/clinic/patients":         {roles: []string{roleStaff}},
	"POST /api/clinic/visits":           {roles: []string{roleStaff}},
	"POST /api/clinic/visits/{id}/link": {roles: []string{roleStaff}},
	"GET /api/visit":                    {roles: []string{rolePatient}},
	"POST /api/visit/start":             {roles: []string{rolePatient}},
}

// patientActions are the only encounter actions a visit session may take.
var patientActions = []string{"answer", "correct_answer", "correct_fact", "correct_intake", "report_emergency", "safety_check", "red_flag", "review", "confirm", "continue", "focus_interview", "retry"}

var errForbidden = problem{403, "This sign-in cannot do that."}

// permit applies the rules above to a signedIn who is not the owner, and
// records the access.
func (s *Server) permit(r *http.Request, pattern string, c signedIn) error {
	if c.Role == roleOwner {
		return nil
	}
	rule, ok := clinicRoutes[pattern]
	if !ok || !slices.Contains(rule.roles, c.Role) {
		return errForbidden
	}
	encounter, patient := "", ""
	if rule.encounter {
		encounter = r.PathValue("id")
		visit, p, err := s.Store.VisitForEncounter(r.Context(), c.Owner, encounter)
		if err != nil {
			return err
		}
		// An encounter outside any visit is the owner's own and stays private.
		if visit == "" || c.Role == rolePatient && visit != c.Visit {
			return problem{404, "This record could not be found."}
		}
		patient = p
	}
	return s.audit(r.Context(), c, "access "+pattern, encounter, patient)
}

func (s *Server) audit(ctx context.Context, c signedIn, event, encounter, patient string) error {
	_, err := s.Store.DB.ExecContext(ctx, "INSERT INTO audit_events(owner_id,encounter_id,event,actor,patient_id) VALUES($1,NULLIF($2,''),$3,$4,NULLIF($5,''))",
		c.Owner, encounter, event, c.actor(), patient)
	return err
}

func (s *Server) clinicRoutes(m *http.ServeMux) {
	if !s.ClinicMode {
		return
	}
	s.route(m, "GET /api/clinic/accounts", true, s.clinicAccounts)
	s.route(m, "POST /api/clinic/accounts", true, s.sensitive(s.clinicAccounts))
	s.route(m, "DELETE /api/clinic/accounts/{id}", true, s.sensitive(s.clinicAccounts))
	s.route(m, "GET /api/clinic/audit", true, s.clinicAudit)
	s.route(m, "GET /api/clinic/patients", true, s.clinicPatients)
	s.route(m, "POST /api/clinic/patients", true, s.clinicPatients)
	s.route(m, "DELETE /api/clinic/patients/{id}", true, s.sensitive(s.clinicPatientDelete))
	s.route(m, "POST /api/clinic/visits", true, s.clinicVisit)
	s.route(m, "POST /api/clinic/visits/{id}/link", true, s.clinicVisit)
	s.route(m, "GET /api/clinic/day", true, s.clinicDay)
	s.route(m, "POST /api/visit/open", false, s.visitOpen)
	s.route(m, "GET /api/visit", true, s.visitInfo)
	s.route(m, "POST /api/visit/start", true, s.visitStart)
}

// ---- accounts (owner only) ----

func (s *Server) clinicAccounts(w http.ResponseWriter, r *http.Request, owner int) error {
	ctx := r.Context()
	switch r.Method {
	case http.MethodPost:
		var in struct {
			Username    string `json:"username"`
			Password    string `json:"password"`
			Role        string `json:"role"`
			DisplayName string `json:"displayName"`
		}
		if err := decode(w, r, &in); err != nil {
			return err
		}
		in.Username, in.DisplayName = strings.TrimSpace(in.Username), strings.TrimSpace(in.DisplayName)
		if utf8.RuneCountInString(in.Username) < 2 || len(in.Username) > 80 || utf8.RuneCountInString(in.Password) < 12 || len(in.Password) > 72 {
			return bad("Use a username of 2–80 characters and a password of at least 12 characters (maximum 72 bytes).")
		}
		if in.Role != roleStaff && in.Role != roleClinician {
			return bad("Choose staff or clinician.")
		}
		if in.DisplayName == "" || len(in.DisplayName) > 80 {
			return bad("Give the account a name of up to 80 characters.")
		}
		var taken bool
		if err := s.Store.DB.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM owners WHERE username=$1) OR EXISTS(SELECT 1 FROM clinic_accounts WHERE username=$1)", in.Username).Scan(&taken); err != nil {
			return err
		}
		if taken {
			return problem{409, "That username is already in use."}
		}
		hash, err := bcrypt.GenerateFromPassword([]byte(in.Password), 12)
		if err != nil {
			return err
		}
		var id int
		if err = s.Store.DB.QueryRowContext(ctx, "INSERT INTO clinic_accounts(owner_id,username,password_hash,role,display_name) VALUES($1,$2,$3,$4,$5) RETURNING id",
			owner, in.Username, hash, in.Role, in.DisplayName).Scan(&id); err != nil {
			return err
		}
		if err = s.audit(ctx, callerOf(ctx), "account_created "+in.Role+":"+strconv.Itoa(id), "", ""); err != nil {
			return err
		}
	case http.MethodDelete:
		id, err := strconv.Atoi(r.PathValue("id"))
		if err != nil {
			return bad("Choose an account.")
		}
		// Removing the account ends its sessions through the foreign key.
		res, err := s.Store.DB.ExecContext(ctx, "DELETE FROM clinic_accounts WHERE owner_id=$1 AND id=$2", owner, id)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return sql.ErrNoRows
		}
		if err = s.audit(ctx, callerOf(ctx), "account_removed "+strconv.Itoa(id), "", ""); err != nil {
			return err
		}
	}
	rows, err := s.Store.DB.QueryContext(ctx, "SELECT id,username,role,display_name,created_at FROM clinic_accounts WHERE owner_id=$1 ORDER BY id", owner)
	if err != nil {
		return err
	}
	defer rows.Close()
	accounts := []object{}
	for rows.Next() {
		var id int
		var username, role, name string
		var created time.Time
		if err = rows.Scan(&id, &username, &role, &name, &created); err != nil {
			return err
		}
		accounts = append(accounts, object{"id": id, "username": username, "role": role, "displayName": name, "createdAt": created})
	}
	if err = rows.Err(); err != nil {
		return err
	}
	emit(w, 200, object{"accounts": accounts})
	return nil
}

func (s *Server) clinicAudit(w http.ResponseWriter, r *http.Request, owner int) error {
	rows, err := s.Store.DB.QueryContext(r.Context(), `SELECT occurred_at,actor,event,COALESCE(encounter_id,''),COALESCE(patient_id,'') FROM audit_events
		WHERE owner_id=$1 ORDER BY seq DESC LIMIT 500`, owner)
	if err != nil {
		return err
	}
	defer rows.Close()
	events := []object{}
	for rows.Next() {
		var at time.Time
		var actor, event, encounter, patient string
		if err = rows.Scan(&at, &actor, &event, &encounter, &patient); err != nil {
			return err
		}
		events = append(events, object{"at": at, "actor": actor, "event": event, "encounterId": encounter, "patientId": patient})
	}
	if err = rows.Err(); err != nil {
		return err
	}
	emit(w, 200, object{"events": events})
	return nil
}

// ---- patients and visits (staff) ----

func (s *Server) clinicPatients(w http.ResponseWriter, r *http.Request, owner int) error {
	ctx := r.Context()
	if r.Method == http.MethodPost {
		var in struct {
			Name         string `json:"name"`
			RecordNumber string `json:"recordNumber"`
			BirthYear    int    `json:"birthYear"`
			ABHA         string `json:"abha"`
		}
		if err := decode(w, r, &in); err != nil {
			return err
		}
		p := store.Patient{ID: token(12), Name: strings.TrimSpace(in.Name), RecordNumber: strings.TrimSpace(in.RecordNumber), BirthYear: in.BirthYear}
		if p.Name == "" || len(p.Name) > 120 || len(p.RecordNumber) > 60 || strings.ContainsAny(p.Name+p.RecordNumber, "\n\r") {
			return bad("Enter the patient's name (up to 120 characters) and, if you use one, a record number.")
		}
		if p.BirthYear != 0 && (p.BirthYear < 1900 || p.BirthYear > time.Now().Year()) {
			return bad("Enter a year of birth, or leave it empty.")
		}
		var ok bool
		if p.ABHA, ok = normalizeABHA(in.ABHA); !ok {
			return bad("Enter a 14-digit ABHA number or an ABHA address such as name@abdm, or leave it empty.")
		}
		if err := s.Store.SavePatient(ctx, owner, p); err != nil {
			return err
		}
		if err := s.audit(ctx, callerOf(ctx), "patient_created", "", p.ID); err != nil {
			return err
		}
		emit(w, 200, object{"patient": p})
		return nil
	}
	all, err := s.Store.Patients(ctx, owner)
	if err != nil {
		return err
	}
	q := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("q")))
	out := []store.Patient{}
	for _, p := range all {
		if q == "" || strings.Contains(strings.ToLower(p.Name), q) || strings.Contains(strings.ToLower(p.RecordNumber), q) || p.ABHA != "" && strings.Contains(p.ABHA, q) {
			out = append(out, p)
		}
		if len(out) == 100 {
			break
		}
	}
	emit(w, 200, object{"patients": out})
	return nil
}

var abhaNumber, abhaAddress = regexp.MustCompile(`^\d{14}$`), regexp.MustCompile(`^[a-z0-9][a-z0-9._]{2,62}@[a-z]{2,20}$`)

// normalizeABHA accepts an ABHA number with or without hyphens, or an ABHA
// address. It checks the shape only; nothing is verified with ABDM.
func normalizeABHA(raw string) (string, bool) {
	v := strings.ToLower(strings.TrimSpace(raw))
	if v == "" {
		return "", true
	}
	if digits := strings.NewReplacer("-", "", " ", "").Replace(v); abhaNumber.MatchString(digits) {
		return digits[:2] + "-" + digits[2:6] + "-" + digits[6:10] + "-" + digits[10:], true
	}
	return v, abhaAddress.MatchString(v)
}

// clinicPatientDelete removes a patient record with its visits and histories.
// Only the owner may do it, with a recent password. The audit log keeps who
// deleted which record identifier and when, and nothing about the patient.
func (s *Server) clinicPatientDelete(w http.ResponseWriter, r *http.Request, owner int) error {
	ctx := r.Context()
	removed, err := s.Store.DeletePatient(ctx, owner, r.PathValue("id"), callerOf(ctx).actor(), "patient_deleted")
	if err != nil {
		return err
	}
	for _, id := range removed {
		s.supersede(ctx, id, math.MaxInt)
	}
	emit(w, 200, object{"deleted": true, "histories": len(removed)})
	return nil
}

// SweepRetention deletes patient records older than the installation's
// retention period. It does nothing when no period is set.
func (s *Server) SweepRetention(ctx context.Context) (int, error) {
	if !s.ClinicMode || s.RetentionDays <= 0 {
		return 0, nil
	}
	due, err := s.Store.PatientsPastRetention(ctx, s.RetentionDays)
	if err != nil {
		return 0, err
	}
	n := 0
	for _, p := range due {
		removed, err := s.Store.DeletePatient(ctx, p.Owner, p.ID, "system", "patient_expired")
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return n, err
		}
		for _, id := range removed {
			s.supersede(ctx, id, math.MaxInt)
		}
		n++
	}
	return n, nil
}

// VisitConsent is the notice a patient agrees to before a visit's history.
// The wording is development text for the clinic's counsel to replace; its
// version changes whenever the words shown change.
type VisitConsent struct {
	Version string   `json:"version"`
	Lines   []string `json:"lines"`
}

func (s *Server) visitConsent(destination string) VisitConsent {
	clinic, contact := s.ClinicName, s.ClinicContact
	if clinic == "" {
		clinic = "This clinic"
	}
	if contact == "" {
		contact = "the front desk"
	}
	keep := "The clinic decides how long to keep them."
	if s.RetentionDays > 0 {
		keep = fmt.Sprintf("They are deleted %d days after your last visit.", s.RetentionDays)
	}
	if destination == "" {
		destination = "the model service the clinic has chosen"
	}
	lines := []string{
		clinic + " will keep the answers you give here with your record for this visit, so that the doctor can read them. " + keep,
		"Front desk staff can see your name and whether you have finished. Clinicians at this clinic can read your answers.",
		"To choose the next question, your answers are also sent to: " + destination + ".",
		"You can skip any question, and you can stop at any time and tell the doctor in person instead.",
		"To see, correct or delete what is kept, ask " + contact + ".",
		"If you are answering for a child or for someone who cannot answer, you confirm that you are their parent, guardian or carer.",
	}
	sum := sha256.Sum256([]byte(strings.Join(lines, "\n")))
	return VisitConsent{Version: fmt.Sprintf("visit-consent-development-1-%x", sum[:4]), Lines: lines}
}

const visitLinkLife = 12 * time.Hour

var isoDate = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)

// clinicVisit starts a visit, or issues a new link for one. The link token is
// returned once and stored only as a hash; a new link cancels the old one and
// ends any patient session opened with it.
func (s *Server) clinicVisit(w http.ResponseWriter, r *http.Request, owner int) error {
	ctx, c := r.Context(), callerOf(r.Context())
	raw := token(32)
	digest := sha256.Sum256([]byte(raw))
	expires := time.Now().UTC().Add(visitLinkLife)
	var visit string
	if id := r.PathValue("id"); id != "" {
		res, err := s.Store.DB.ExecContext(ctx, "UPDATE visits SET link_digest=$1, link_expires_at=$2 WHERE owner_id=$3 AND id=$4", digest[:], expires, owner, id)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return sql.ErrNoRows
		}
		if _, err = s.Store.DB.ExecContext(ctx, "DELETE FROM sessions WHERE visit_id=$1", id); err != nil {
			return err
		}
		visit = id
	} else {
		var in struct {
			PatientID string `json:"patientId"`
			Day       string `json:"day"`
		}
		if err := decode(w, r, &in); err != nil {
			return err
		}
		if in.Day == "" {
			in.Day = time.Now().UTC().Format(time.DateOnly)
		}
		if _, err := time.Parse(time.DateOnly, in.Day); err != nil || !isoDate.MatchString(in.Day) {
			return bad("Choose the day of the visit.")
		}
		if _, err := s.Store.Patient(ctx, owner, in.PatientID); err != nil {
			return err
		}
		var configured bool
		if err := s.Store.DB.QueryRowContext(ctx, "SELECT provider->>'kind' <> '' FROM owners WHERE id=$1", owner).Scan(&configured); err != nil {
			return err
		}
		if !configured {
			return problem{409, "The owner has not chosen a model provider yet, so visits cannot be started."}
		}
		visit = token(12)
		var account any
		if c.Account != 0 {
			account = c.Account
		}
		if _, err := s.Store.DB.ExecContext(ctx, "INSERT INTO visits(id,owner_id,patient_id,visit_day,link_digest,link_expires_at,created_by) VALUES($1,$2,$3,$4,$5,$6,$7)",
			visit, owner, in.PatientID, in.Day, digest[:], expires, account); err != nil {
			return err
		}
	}
	v, err := s.Store.Visit(ctx, owner, visit)
	if err != nil {
		return err
	}
	if err = s.audit(ctx, c, "visit_link_issued "+visit, v.EncounterID, v.PatientID); err != nil {
		return err
	}
	emit(w, 200, object{"visitId": visit, "patientId": v.PatientID, "day": v.Day, "token": raw, "expiresAt": expires})
	return nil
}

// clinicDay lists a day's visits. Staff see who and how far along; a
// clinician or the owner also sees warnings, the completeness count and the
// encounter to open.
func (s *Server) clinicDay(w http.ResponseWriter, r *http.Request, owner int) error {
	ctx, c := r.Context(), callerOf(r.Context())
	day := r.URL.Query().Get("date")
	if day == "" {
		day = time.Now().UTC().Format(time.DateOnly)
	}
	if _, err := time.Parse(time.DateOnly, day); err != nil || !isoDate.MatchString(day) {
		return bad("Choose a day.")
	}
	visits, err := s.Store.VisitsOn(ctx, owner, day)
	if err != nil {
		return err
	}
	clinical := c.Role != roleStaff
	out := []object{}
	for _, v := range visits {
		p, err := s.Store.Patient(ctx, owner, v.PatientID)
		if err != nil {
			return err
		}
		row := object{"visitId": v.ID, "patient": p, "startedAt": v.CreatedAt, "status": "not_started", "linkActive": v.LinkExpires.After(time.Now())}
		if v.EncounterID != "" {
			e, err := s.Store.Get(ctx, owner, v.EncounterID)
			if err != nil {
				return err
			}
			row["status"] = visitStatus(e)
			if clinical {
				shown := e.ForDisplay()
				row["encounterId"], row["concern"], row["answeredBy"] = e.ID, e.Concern, e.AnsweredBy
				row["warnings"], row["completeness"], row["scopeReason"] = e.HandoffWarnings(), shown.Completeness, e.ScopeReason
			}
		}
		out = append(out, row)
	}
	emit(w, 200, object{"day": day, "visits": out, "clinical": clinical})
	return nil
}

func visitStatus(e *clinical.Encounter) string {
	if e.ConfirmedRevision == e.HistoryRevision && e.ConfirmedRevision > 0 {
		return "confirmed"
	}
	return "in_progress"
}

// ---- the patient's side of a visit ----

// visitOpen exchanges a visit link for a session that can fill in that one
// history. Any session already on this device ends first, so opening the link
// on a staff member's browser hands over the patient session only.
func (s *Server) visitOpen(w http.ResponseWriter, r *http.Request, _ int) error {
	var in struct {
		Token string `json:"token"`
	}
	if err := decode(w, r, &in); err != nil {
		return err
	}
	if err := s.throttle(w, r); err != nil {
		return err
	}
	denied := problem{401, "This visit link is not valid or has expired. Ask the front desk for a new one."}
	if len(in.Token) != 64 {
		return denied
	}
	ctx := r.Context()
	digest := sha256.Sum256([]byte(in.Token))
	var owner int
	var visit, patient string
	var expires time.Time
	err := s.Store.DB.QueryRowContext(ctx, "SELECT owner_id,id,patient_id,link_expires_at FROM visits WHERE link_digest=$1 AND link_expires_at>now()", digest[:]).Scan(&owner, &visit, &patient, &expires)
	if errors.Is(err, sql.ErrNoRows) {
		return denied
	}
	if err != nil {
		return err
	}
	if old, err := r.Cookie(sessionCookie); err == nil && len(old.Value) == 64 {
		d := sha256.Sum256([]byte(old.Value))
		if _, err := s.Store.DB.ExecContext(ctx, "DELETE FROM sessions WHERE digest=$1", d[:]); err != nil {
			return err
		}
	}
	raw := token(32)
	session := sha256.Sum256([]byte(raw))
	// The session cannot outlive the link.
	if _, err = s.Store.DB.ExecContext(ctx, "INSERT INTO sessions(digest,owner_id,expires_at,visit_id) VALUES($1,$2,$3,$4)", session[:], owner, expires, visit); err != nil {
		return err
	}
	s.clearAttempts(r)
	c := signedIn{Owner: owner, Role: rolePatient, Visit: visit, raw: raw}
	if err = s.audit(ctx, c, "visit_opened", "", patient); err != nil {
		return err
	}
	s.setCookie(w, raw, int(time.Until(expires).Seconds()))
	s.emitCaller(w, false, c)
	return nil
}

func (s *Server) defaultProvider(ctx context.Context, owner int) (clinical.ProviderRef, error) {
	var raw []byte
	if err := s.Store.DB.QueryRowContext(ctx, "SELECT provider FROM owners WHERE id=$1", owner).Scan(&raw); err != nil {
		return clinical.ProviderRef{}, err
	}
	var ref clinical.ProviderRef
	return ref, json.Unmarshal(raw, &ref)
}

// visitInfo tells the patient's screen whose history this is, where their
// words will be sent, and whether the history has been started.
func (s *Server) visitInfo(w http.ResponseWriter, r *http.Request, owner int) error {
	ctx, c := r.Context(), callerOf(r.Context())
	v, err := s.Store.Visit(ctx, owner, c.Visit)
	if err != nil {
		return err
	}
	p, err := s.Store.Patient(ctx, owner, v.PatientID)
	if err != nil {
		return err
	}
	ref, err := s.defaultProvider(ctx, owner)
	if err != nil {
		return err
	}
	age := 0
	if p.BirthYear != 0 {
		age = time.Now().Year() - p.BirthYear
	}
	destination := provider.Config(ref).Destination()
	emit(w, 200, object{"visitId": v.ID, "patientName": p.Name, "suggestedAge": age, "encounterId": v.EncounterID, "provider": ref,
		"destination": destination, "linkExpiresAt": v.LinkExpires, "consent": s.visitConsent(destination)})
	return nil
}

// visitStart creates the visit's history from the patient's intake. It always
// uses the owner's default provider and a full guided interview.
func (s *Server) visitStart(w http.ResponseWriter, r *http.Request, owner int) error {
	ctx, c := r.Context(), callerOf(r.Context())
	var in struct {
		Concern          string `json:"concern"`
		Age              int    `json:"age"`
		PregnancyRelated *bool  `json:"pregnancyRelated"`
		UrgentNow        *bool  `json:"urgentNow"`
		AnsweredBy       string `json:"answeredBy"`
		NoticeVersion    string `json:"noticeVersion"`
		ConsentVersion   string `json:"consentVersion"`
		RequestID        string `json:"requestId"`
	}
	if err := decode(w, r, &in); err != nil {
		return err
	}
	if in.PregnancyRelated == nil || in.UrgentNow == nil {
		return bad("Answer the pregnancy-scope and current-emergency questions before submitting intake.")
	}
	if !requestID.MatchString(in.RequestID) {
		return bad("A submission identifier is required.")
	}
	v, err := s.Store.Visit(ctx, owner, c.Visit)
	if err != nil {
		return err
	}
	if v.EncounterID != "" {
		e, err := s.Store.Get(ctx, owner, v.EncounterID)
		if err != nil {
			return err
		}
		return s.deliver(w, r, owner, e, false)
	}
	ref, err := s.defaultProvider(ctx, owner)
	if err != nil {
		return err
	}
	if err := s.Models.Validate(provider.Config(ref)); err != nil {
		return problem{409, "The clinic's model provider is not ready. Tell the front desk."}
	}
	// The patient must have agreed to the notice as it reads now.
	consent := s.visitConsent(provider.Config(ref).Destination())
	if in.ConsentVersion != consent.Version {
		return problem{409, "The clinic's notice has changed. Reload the page and read it again."}
	}
	intake := clinical.Intake{GuidedHistory: true, NarrativeFirst: true, Concern: in.Concern, Age: in.Age, PregnancyRelated: *in.PregnancyRelated,
		UrgentNow: *in.UrgentNow, AnsweredBy: in.AnsweredBy, NoticeVersion: in.NoticeVersion, Scope: s.Scope}
	e, err := clinical.New(token(16), intake, ref, s.Emergency)
	if err != nil {
		return bad(err.Error())
	}
	digest, err := s.Store.Digest(in)
	if err != nil {
		return err
	}
	e, fresh, err := s.Store.CreateVisit(ctx, owner, e, in.RequestID, digest, ref, nil, s.Emergency)
	if err != nil {
		return err
	}
	// Bind the history to the visit. If two starts raced, the first one wins
	// and this history is removed.
	res, err := s.Store.DB.ExecContext(ctx, "UPDATE visits SET encounter_id=$1, consent_version=$4, consent_at=now() WHERE owner_id=$2 AND id=$3 AND encounter_id IS NULL", e.ID, owner, c.Visit, consent.Version)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		if err := s.Store.Delete(ctx, owner, e.ID, e.Revision); err != nil {
			return err
		}
		return problem{409, "This visit's history was already started. Reload the page."}
	}
	if err = s.audit(ctx, c, "visit_history_started", e.ID, v.PatientID); err != nil {
		return err
	}
	return s.deliver(w, r, owner, e, fresh)
}

// clinicLogin signs in a staff or clinician account.
func (s *Server) clinicLogin(ctx context.Context, username, password string) (int, int, bool, error) {
	if !s.ClinicMode {
		return 0, 0, false, nil
	}
	var owner, id int
	var hash []byte
	err := s.Store.DB.QueryRowContext(ctx, "SELECT owner_id,id,password_hash FROM clinic_accounts WHERE username=$1", username).Scan(&owner, &id, &hash)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, 0, false, nil
	}
	if err != nil {
		return 0, 0, false, err
	}
	return owner, id, bcrypt.CompareHashAndPassword(hash, []byte(password)) == nil, nil
}
