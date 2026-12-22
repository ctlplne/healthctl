package server

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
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
	"github.com/skip2/go-qrcode"
	"golang.org/x/crypto/bcrypt"
)

// Clinic mode lets staff start a history for a patient's visit, the patient
// fill it in through a visit link, and a clinician read it. See
// docs/decisions/0007-clinic-mode.md. It is off unless the installation sets
// CLINICAL_CLINIC_MODE=on, and a single-user installation is unaffected.

const (
	roleOwner     = "owner"
	roleOperator  = "operator"
	roleAuditor   = "auditor"
	roleLead      = "clinical_lead"
	roleStaff     = "staff"
	roleClinician = "clinician"
	rolePatient   = "patient"
)

// signedIn is who a signed-in request comes from.
type signedIn struct {
	Department    string
	Registration  bool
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
	case roleStaff, roleClinician, roleVitals, roleOperator, roleAuditor, roleLead:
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
	var policy []byte
	var enabled bool
	var account sql.NullInt64
	var group string
	var visit, role, name sql.NullString
	// An established TCP connection can survive a database network outage.
	// Give the sign-in check its own deadline, independent of long-running
	// model requests. No protected handler may run if the lookup failed.
	ctx, cancel := context.WithTimeout(r.Context(), 4*time.Second)
	defer cancel()
	// Checking a displayed QR or an open visit tab is background work.
	// Apply the same expiry and identity rules without renewing an idle login.
	const liveSession = " WHERE digest=$1 AND expires_at>now() AND last_seen>now()-make_interval(secs => $2)"
	const columns = "owner_id, authenticated_at, account_id, visit_id,identity_policy"
	session := "UPDATE sessions SET last_seen=now()" + liveSession + " RETURNING " + columns
	if r.Pattern == linkStatusRoute || (r.Pattern == "GET /api/session" && r.URL.Query().Get("passive") == "1") {
		session = "SELECT " + columns + " FROM sessions" + liveSession
	}
	err = s.Store.DB.QueryRowContext(ctx, `WITH s AS (`+session+`)
		SELECT s.owner_id, s.authenticated_at, s.account_id, s.visit_id, a.role, a.display_name,COALESCE(a.registration,false),s.identity_policy,COALESCE(i.active,false),COALESCE(i.department,''),COALESCE(i.group_key,'') FROM s LEFT JOIN clinic_accounts a ON a.id=s.account_id LEFT JOIN org_identities i ON i.account=a.id`,
		digest[:], idleLimit().Seconds()).Scan(&out.Owner, &out.authenticated, &account, &visit, &role, &name, &out.Registration, &policy, &enabled, &out.Department, &group)
	if errors.Is(err, sql.ErrNoRows) {
		return signedIn{}, nil
	}
	if err != nil {
		return signedIn{}, errors.Join(errSessionStore, err)
	}
	out.raw, out.Role = c.Value, roleOwner
	switch {
	case visit.Valid:
		out.Role, out.Visit = rolePatient, visit.String
	case account.Valid:
		if out.Owner == 1 && (s.Identity != nil || len(policy) > 0 || enabled) {
			if !enabled || s.Identity == nil || !bytes.Equal(policy, s.Identity.policy[:]) || out.Department == "" || s.Identity.cfg.Groups[group] != (departmentRole{role.String, out.Department}) {
				return signedIn{}, nil
			}
		}
		out.Role, out.Account, out.Name = role.String, int(account.Int64), name.String
	}
	if out.Role != roleOwner && !s.ClinicMode && out.Owner != evaluationID {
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
	"GET /api/clinic/arithmetic-examples":                          {roles: []string{roleClinician}},
	"POST /api/encounters/{id}/consultation-brief":                 {roles: []string{rolePatient, roleClinician}, encounter: true},
	"GET /api/encounters/{id}/lab-comparison":                      {roles: []string{roleClinician}, encounter: true},
	"GET /api/clinic/emergency":                                    {roles: []string{roleClinician, roleAuditor}},
	"POST /api/clinic/emergency":                                   {roles: []string{roleClinician, roleAuditor}},
	"GET /api/clinic/rechecks":                                     {roles: []string{roleClinician}},
	"GET /api/encounters/{id}/rechecks":                            {roles: []string{roleClinician}, encounter: true},
	"POST /api/encounters/{id}/rechecks":                           {roles: []string{roleClinician}, encounter: true},
	"POST /api/encounters/{id}/rechecks/receipt":                   {roles: []string{roleClinician}, encounter: true},
	"GET /api/installation/operations":                             {roles: []string{roleOperator}},
	"GET /api/clinic/accounts":                                     {roles: []string{roleOperator}},
	"POST /api/clinic/accounts":                                    {roles: []string{roleOperator}},
	"DELETE /api/clinic/accounts/{id}":                             {roles: []string{roleOperator}},
	"GET /api/clinic/audit":                                        {roles: []string{roleAuditor}},
	"POST /api/clinic/audit/verify":                                {roles: []string{roleAuditor}},
	"GET /api/clinic/audit/export":                                 {roles: []string{roleAuditor}},
	"GET /api/clinic/collections":                                  {roles: []string{roleLead}},
	"GET /api/evidence/collections/{collection}/{version}/review":  {roles: []string{roleLead}},
	"POST /api/evidence/collections/{collection}/{version}/status": {roles: []string{roleLead}},
	"GET /api/encounters/{id}/bmi":                                 {roles: []string{roleClinician}, encounter: true},
	"GET /api/encounters/{id}/test-lab":                            {roles: []string{roleClinician}, encounter: true},
	"POST /api/encounters/{id}/bmi":                                {roles: []string{roleClinician}, encounter: true},
	"POST /api/encounters/{id}/test-lab":                           {roles: []string{roleClinician}, encounter: true},
	"POST /api/encounters/{id}/document-output":                    {roles: []string{roleClinician}, encounter: true},
	"GET /api/clinic/visits/{id}/measurements":                     {roles: []string{roleClinician}},
	"GET /api/clinic/visits/{id}/measurements/fhir":                {roles: []string{roleClinician}},
	"POST /api/clinic/visits/{id}/measurements":                    {roles: []string{roleClinician, roleVitals}},
	"GET /api/encounters/{id}/medicine-checks":                     {roles: []string{roleClinician}, encounter: true},
	"POST /api/medicines/search":                                   {roles: []string{rolePatient, roleClinician}},
	"POST /api/disclosure/preview":                                 {roles: []string{rolePatient}},
	"GET /api/clinic/roster":                                       {roles: []string{roleStaff}},
	"GET /api/evidence":                                            {roles: []string{roleClinician}},
	"GET /api/evidence/revision":                                   {roles: []string{roleClinician}},
	"POST /api/evidence/search":                                    {roles: []string{roleClinician}},
	"GET /api/evidence/{collection}/{version}/{passage}":           {roles: []string{roleClinician}},
	"GET /api/encounters/{id}/answer-check":                        {roles: []string{roleClinician, rolePatient}, encounter: true},
	"POST /api/encounters/{id}/answer-check":                       {roles: []string{roleClinician, rolePatient}, encounter: true},
	"GET /api/encounters/{id}/research":                            {roles: []string{roleClinician}, encounter: true},
	"POST /api/encounters/{id}/research":                           {roles: []string{roleClinician}, encounter: true},
	"GET /api/encounters/{id}/drafts":                              {roles: []string{roleClinician}, encounter: true},
	"POST /api/encounters/{id}/drafts":                             {roles: []string{roleClinician}, encounter: true},
	"POST /api/logout":                                             {roles: []string{roleStaff, roleClinician, roleVitals, rolePatient, roleOperator, roleAuditor, roleLead}},
	"POST /api/reauth":                                             {roles: []string{roleStaff, roleClinician, roleVitals, roleOperator, roleAuditor, roleLead}},
	"GET /api/encounters/{id}":                                     {roles: []string{roleClinician, rolePatient}, encounter: true},
	"POST /api/encounters/{id}/actions":                            {roles: []string{rolePatient}, encounter: true},
	"GET /api/encounters/{id}/report":                              {roles: []string{roleClinician, rolePatient}, encounter: true},
	"GET /api/encounters/{id}/brief":                               {roles: []string{roleClinician}, encounter: true},
	"GET /api/encounters/{id}/fhir":                                {roles: []string{roleClinician}, encounter: true},
	"GET /api/encounters/{id}/abdm":                                {roles: []string{roleClinician}, encounter: true},
	"GET /api/encounters/{id}/abdm-health":                         {roles: []string{roleClinician}, encounter: true},
	"GET /api/encounters/{id}/export":                              {roles: []string{roleClinician}, encounter: true},
	"GET /api/clinic/day":                                          {roles: []string{roleStaff, roleClinician, roleVitals}},
	"POST /api/clinic/registrations/search":                        {roles: []string{roleStaff}},
	"GET /api/clinic/patients":                                     {roles: []string{roleStaff}},
	"POST /api/clinic/patients":                                    {roles: []string{roleStaff}},
	"POST /api/clinic/visits":                                      {roles: []string{roleStaff}},
	linkStatusRoute:                                                {roles: []string{roleStaff}},
	"DELETE /api/clinic/visits/{id}/link":                          {roles: []string{roleStaff}},
	"POST /api/clinic/visits/{id}/link":                            {roles: []string{roleStaff}},
	"GET /api/visit":                                               {roles: []string{rolePatient}},
	"POST /api/visit/request":                                      {roles: []string{rolePatient}},
	"POST /api/visit/start":                                        {roles: []string{rolePatient}},
}

// patientActions are the only encounter actions a visit session may take.
var patientActions = []string{"answer", "correct_answer", "correct_fact", "correct_intake", "report_emergency", "safety_check", "red_flag", "review", "confirm", "continue", "focus_interview", "retry"}

var errForbidden = problem{403, "This sign-in cannot do that."}

// permit applies the rules above to a signedIn who is not the owner, and
// records the access.
func (s *Server) permit(r *http.Request, pattern string, c signedIn) error {
	if c.Role == roleOwner {
		return s.ownerPermission(r, pattern, c)
	}
	if delegatedRole(c.Role) && (c.Owner != 1 || c.Account < 1) {
		return errForbidden
	}
	rule, ok := clinicRoutes[pattern]
	if !ok || !(slices.Contains(rule.roles, c.Role) || c.Role == roleClinician && c.Registration && slices.Contains(rule.roles, roleStaff)) {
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
		if c.Role == roleClinician {
			if err := s.assigned(r.Context(), c, visit); err != nil {
				return err
			}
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
	s.route(m, "GET /api/clinic/arithmetic-examples", true, s.scoreExamples)
	s.route(m, "POST /api/encounters/{id}/consultation-brief", true, func(w http.ResponseWriter, r *http.Request, owner int) error {
		if callerOf(r.Context()).Role == rolePatient {
			return s.consultationBrief(w, r, owner)
		}
		return s.sensitive(s.consultationBrief)(w, r, owner)
	})
	s.route(m, "GET /api/encounters/{id}/bmi", true, s.bmi)
	s.route(m, "GET /api/encounters/{id}/test-lab", true, s.sensitive(s.testLab))
	s.route(m, "POST /api/encounters/{id}/bmi", true, s.bmi)
	s.route(m, "POST /api/encounters/{id}/test-lab", true, s.sensitive(s.testLab))
	s.consultationRoutes(m)
	s.route(m, "GET /api/encounters/{id}/lab-comparison", true, s.labComparison)
	s.route(m, "GET /api/clinic/emergency", true, s.emergency)
	s.route(m, "POST /api/clinic/emergency", true, s.sensitive(s.emergency))
	s.route(m, "GET /api/clinic/rechecks", true, s.rechecks)
	s.route(m, "GET /api/encounters/{id}/rechecks", true, s.rechecks)
	s.route(m, "POST /api/encounters/{id}/rechecks", true, s.sensitive(s.rechecks))
	s.route(m, "POST /api/encounters/{id}/rechecks/receipt", true, s.sensitive(s.recheckReceipt))
	s.observationRoutes(m)
	s.route(m, "GET /api/clinic/roster", true, s.roster)
	s.route(m, "GET /api/clinic/accounts", true, s.clinicAccounts)
	s.route(m, "GET /api/clinic/accounts/{id}/departure", true, s.sensitive(s.departure))
	s.route(m, "POST /api/clinic/accounts", true, s.sensitive(s.clinicAccounts))
	s.route(m, "DELETE /api/clinic/accounts/{id}", true, s.sensitive(s.clinicAccounts))
	s.route(m, "GET /api/clinic/audit", true, s.clinicAudit)
	s.route(m, "POST /api/clinic/audit/verify", true, s.sensitive(s.auditIntegrity))
	s.route(m, "GET /api/clinic/audit/export", true, s.sensitive(s.auditIntegrity))
	s.route(m, "GET /api/clinic/patients", true, s.registrationSearch)
	s.route(m, "POST /api/clinic/registrations/search", true, s.registrationSearch)
	s.route(m, "POST /api/clinic/patients", true, s.clinicPatients)
	s.route(m, "PUT /api/clinic/patients/{id}/department", true, s.sensitive(s.scopeRegistration))
	s.route(m, "DELETE /api/clinic/patients/{id}", true, s.sensitive(s.clinicPatientDelete))
	s.route(m, "POST /api/clinic/visits", true, s.clinicVisit)
	s.route(m, linkStatusRoute, true, s.visitLinkStatus)
	s.route(m, "POST /api/clinic/visits/{id}/link", true, s.clinicVisit)
	s.route(m, "DELETE /api/clinic/visits/{id}/link", true, s.clinicVisit)
	s.route(m, "PUT /api/clinic/visits/{id}/assignment", true, s.sensitive(s.assignVisit))
	s.route(m, "GET /api/clinic/day", true, s.clinicDay)
	s.route(m, "POST /api/visit/open", false, s.visitOpen)
	s.route(m, "POST /api/visit/request", true, func(w http.ResponseWriter, r *http.Request, owner int) error {
		if callerOf(r.Context()).Role != rolePatient {
			return errForbidden
		}
		return s.submitRequest(w, r, owner)
	})
	s.route(m, "GET /api/visit", true, s.visitInfo)
	s.route(m, "POST /api/visit/start", true, s.visitStart)
}

// Delegation applies only to primary clinic accounts.
func delegatedRole(role string) bool {
	return role == roleOperator || role == roleAuditor || role == roleLead
}
func accountRole(role string, owner int) bool {
	return role == roleStaff || role == roleVitals || role == roleClinician || owner == 1 && delegatedRole(role)
}

// Serialize a delegated mutation with offboarding. A slow password hash
// or a concurrent directory change must not extend the old grant.
func holdGrant(ctx context.Context, tx *sql.Tx, c signedIn) error {
	if !delegatedRole(c.Role) {
		return errForbidden
	}
	digest := sha256.Sum256([]byte(c.raw))
	var ok bool
	err := tx.QueryRowContext(ctx, `SELECT true FROM clinic_accounts a JOIN sessions s ON s.account_id=a.id
 WHERE a.owner_id=1 AND s.owner_id=1 AND a.id=$1 AND a.role=$2 AND s.digest=$3
 AND s.expires_at>now() AND s.authenticated_at>now()-make_interval(secs => $4)
 FOR SHARE OF a,s`, c.Account, c.Role, digest[:], recentAuth.Seconds()).Scan(&ok)
	if errors.Is(err, sql.ErrNoRows) {
		return errForbidden
	}
	return err
}

func (s *Server) clinicAccounts(w http.ResponseWriter, r *http.Request, owner int) error {
	ctx := r.Context()
	c := callerOf(ctx)
	delegated := c.Role == roleOperator
	if delegated && (s.Identity != nil || owner != 1) {
		return errForbidden
	}
	// Hash before beginning the transaction. Revalidate the grant once locked.
	begin := func() (*sql.Tx, error) {
		tx, err := s.Store.DB.BeginTx(ctx, nil)
		if err == nil && delegated {
			if err = holdGrant(ctx, tx, c); err != nil {
				tx.Rollback()
				return nil, err
			}
		}
		return tx, err
	}
	commit := func(tx *sql.Tx, event string) error {
		if _, err := tx.ExecContext(ctx, "INSERT INTO audit_events(owner_id,actor,event) VALUES($1,$2,$3)", owner, c.actor(), event); err != nil {
			return err
		}
		return tx.Commit()
	}
	switch r.Method {
	case http.MethodPost:
		if owner == 1 && s.Identity != nil {
			return bad("Use the organization directory to create clinic accounts.")
		}
		var in struct {
			Registration bool   `json:"registration"`
			Username     string `json:"username"`
			Password     string `json:"password"`
			Role         string `json:"role"`
			DisplayName  string `json:"displayName"`
		}
		if err := decode(w, r, &in); err != nil {
			return err
		}
		in.Username, in.DisplayName = strings.TrimSpace(in.Username), strings.TrimSpace(in.DisplayName)
		if utf8.RuneCountInString(in.Username) < 2 || len(in.Username) > 80 || utf8.RuneCountInString(in.Password) < 12 || len(in.Password) > 72 {
			return bad("Use a username of 2–80 characters and a password of at least 12 characters (maximum 72 bytes).")
		}
		if delegated && (in.Registration || (in.Role != roleStaff && in.Role != roleVitals)) {
			return errForbidden
		}
		if (in.Registration && in.Role != roleClinician) || !accountRole(in.Role, owner) {
			return bad("Choose a valid clinic role. Extra registration access is only for a clinician.")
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
		tx, err := begin()
		if err != nil {
			return err
		}
		defer tx.Rollback()
		var id int
		if err = tx.QueryRowContext(ctx, "INSERT INTO clinic_accounts(owner_id,username,password_hash,role,display_name,registration) VALUES($1,$2,$3,$4,$5,$6) RETURNING id",
			owner, in.Username, hash, in.Role, in.DisplayName, in.Registration).Scan(&id); err != nil {
			return err
		}
		if err = commit(tx, "account_created "+in.Role+":"+strconv.Itoa(id)); err != nil {
			return err
		}
	case http.MethodDelete:
		id, err := strconv.Atoi(r.PathValue("id"))
		if err != nil {
			return bad("Choose an account.")
		}
		// Removing the account ends its sessions through the foreign key.
		tx, err := begin()
		if err != nil {
			return err
		}
		defer tx.Rollback()
		res, err := tx.ExecContext(ctx, `DELETE FROM clinic_accounts WHERE owner_id=$1 AND id=$2 AND
 (NOT $3 OR (role IN ('staff','vitals') AND NOT EXISTS(SELECT 1 FROM org_identities WHERE account=$2)))`, owner, id, delegated)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return sql.ErrNoRows
		}
		if err = commit(tx, "account_removed "+strconv.Itoa(id)); err != nil {
			return err
		}
	}
	rows, err := s.Store.DB.QueryContext(ctx, "SELECT id,username,role,display_name,created_at,registration,COALESCE(i.department,''),assignable_account(a.id,$2) FROM clinic_accounts a LEFT JOIN org_identities i ON a.id=i.account WHERE owner_id=$1 AND (NOT $3 OR (role IN ('staff','vitals') AND i.account IS NULL)) ORDER BY id", owner, s.Identity != nil, delegated)
	if err != nil {
		return err
	}
	defer rows.Close()
	accounts := []object{}
	for rows.Next() {
		var id int
		var username, role, name string
		var created time.Time
		var registration, available bool
		var department string
		if err = rows.Scan(&id, &username, &role, &name, &created, &registration, &department, &available); err != nil {
			return err
		}
		accounts = append(accounts, object{"id": id, "username": username, "role": role, "displayName": name, "createdAt": created, "department": department, "available": available, "registration": registration})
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

	var in registration
	if err := decode(w, r, &in); err != nil {
		return err
	}
	c := callerOf(ctx)
	p, err := s.prepareRegistration(c, in)
	if err != nil {
		return err
	}
	tx, err := s.Store.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = s.lockRegistrar(ctx, tx, c); err != nil {
		return err
	}
	if err = s.Store.RegisterForVisit(ctx, tx, owner, p, c.actor()); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	emit(w, 200, object{"patient": p})
	return nil
}

// Keep typed registration details out of the URL. Older clients may
// still use the original GET contract with the same role filtering.
func (s *Server) registrationSearch(w http.ResponseWriter, r *http.Request, owner int) error {
	ctx := r.Context()
	q := r.URL.Query().Get("q")
	if r.Method == http.MethodPost {
		var in struct{ Query string }
		if err := decode(w, r, &in); err != nil {
			return err
		}
		q = in.Query
	}
	q = strings.ToLower(strings.TrimSpace(q))
	c := callerOf(ctx)
	var scope *string
	if c.Role != roleOwner {
		scope = &c.Department
	}
	all, err := s.Store.PatientsIn(ctx, owner, scope)
	if err != nil {
		return err
	}

	out := []store.Patient{}
	for _, p := range all {
		if q == "" || strings.Contains(strings.ToLower(p.Name), q) || strings.Contains(strings.ToLower(p.RecordNumber), q) || p.ABHA != "" && strings.Contains(p.ABHA, q) {
			out = append(out, p)
		}
		if len(out) == 100 {
			break
		}
	}
	emit(w, 200, object{"patients": out, "departments": s.departments(c), "mayClassify": c.Role == roleOwner && s.Identity != nil && owner == 1})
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
// retention period. Closed request metadata expires separately at 30 days.
func (s *Server) SweepRetention(ctx context.Context) (int, error) {
	if _, err := s.Store.DB.ExecContext(ctx, "DELETE FROM service_requests WHERE owner_id=1 AND state IN ('completed','declined','closed') AND updated_at<now()-interval '30 days'"); err != nil {
		return 0, err
	}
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

func (s *Server) visitConsent(ref clinical.ProviderRef) VisitConsent {
	destination := provider.Config(ref).Destination()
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
	transfer := "To choose the next question, your answers are sent to " + destination + " using " + ref.Model + ". Recognized identifiers are masked. Other details could still identify you."
	if ref.Kind == "demo" {
		transfer = "This fictional visit uses scripted replies on this installation. No external model receives your answers."
	}
	lines := []string{
		clinic + " will keep the answers you give here with your record for this visit, so that the doctor can read them. " + keep,
		"Front desk staff can see your name and whether you have finished. Clinicians at this clinic can read your answers. The assigned clinician can open your history. In an emergency the clinic owner can authorize another clinician in the same department to read a limited summary once. This is logged for review.",
		transfer,
		"You can skip any question, and you can stop at any time and tell the doctor in person instead.",
		"To see, correct or delete what is kept, ask " + contact + ".",
		"If you are answering for a child or for someone who cannot answer, you confirm that you are their parent, guardian or carer.",
	}
	selection, _ := json.Marshal(ref)
	sum := sha256.Sum256(append([]byte(strings.Join(lines, "\n")), selection...))
	return VisitConsent{Version: fmt.Sprintf("visit-consent-development-1-%x", sum[:4]), Lines: lines}
}

const visitLinkLife = 12 * time.Hour

var isoDate = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)

// Prevent reissue after a directory deactivation or session revocation.
// Hold the same principal until the visit grant is committed.
func (s *Server) lockRegistrar(ctx context.Context, tx *sql.Tx, c signedIn) error {
	if c.Role == roleOwner {
		return nil
	}
	if c.Role != roleStaff && !(c.Role == roleClinician && c.Registration) {
		return errForbidden
	}
	digest := sha256.Sum256([]byte(c.raw))
	var ok bool
	err := tx.QueryRowContext(ctx, `SELECT true FROM clinic_accounts a JOIN sessions s ON s.account_id=a.id
 WHERE a.id=$1 AND a.owner_id=$2 AND s.owner_id=$2 AND s.digest=$3 AND s.expires_at>now()
 AND a.role=$4 AND (a.role='staff' OR a.registration) AND assignable_account(a.id,$5)
 FOR SHARE OF a,s`, c.Account, c.Owner, digest[:], c.Role, s.Identity != nil).Scan(&ok)
	if errors.Is(err, sql.ErrNoRows) {
		return errForbidden
	}
	return err
}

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
		tx, err := s.Store.DB.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		defer tx.Rollback()
		if err = s.lockRegistrar(ctx, tx, c); err != nil {
			return err
		}
		scope, err := visitScope(ctx, tx, c, "", id)
		if err != nil {
			return err
		}
		revoke := r.Method == "DELETE"
		if !revoke && !s.currentDepartment(c, scope) {
			return errForbidden
		}
		if c.Role == roleClinician {
			var assigned bool
			if err = tx.QueryRowContext(ctx, "SELECT clinician_id=$1 FROM visits WHERE owner_id=$2 AND id=$3 FOR UPDATE", c.Account, owner, id).Scan(&assigned); err != nil || !assigned {
				return errForbidden
			}
		}
		res, err := tx.ExecContext(ctx, "UPDATE visits SET link_issuer=CASE WHEN $5 THEN NULL ELSE NULLIF($6::integer,0) END, link_digest=CASE WHEN $5 THEN NULL ELSE $1::bytea END, link_expires_at=CASE WHEN $5 THEN NULL ELSE $2::timestamptz END WHERE owner_id=$3 AND id=$4", digest[:], expires, owner, id, revoke, c.Account)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return sql.ErrNoRows
		}
		if _, err = tx.ExecContext(ctx, "DELETE FROM sessions WHERE visit_id=$1", id); err != nil {
			return err
		}
		if revoke {
			if _, err = tx.ExecContext(ctx, "INSERT INTO audit_events(owner_id,actor,event) VALUES($1,$2,$3)", owner, c.actor(), "visit_revoked "+id); err != nil {
				return err
			}
		}
		if !revoke {
			if err = recordVisitLink(ctx, tx, c, id); err != nil {
				return err
			}
		}
		if err = tx.Commit(); err != nil {
			return err
		}
		if revoke {
			emit(w, 200, object{"revoked": true})
			return nil
		}
		visit = id
	} else {
		var in visitRequest
		if err := decode(w, r, &in); err != nil {
			return err
		}
		if (in.Registration != nil) == (in.PatientID != "") || in.RequestID != "" && !requestID.MatchString(in.RequestID) || in.Registration != nil && in.RequestID == "" {
			return bad("Choose an existing registration or submit new details with a unique request ID.")
		}
		var p store.Patient
		if in.Registration != nil {
			var err error
			p, err = s.prepareRegistration(c, *in.Registration)
			if err != nil {
				return err
			}
		}
		if in.Day == "" {
			in.Day = time.Now().UTC().Format(time.DateOnly)
		}
		if _, err := time.Parse(time.DateOnly, in.Day); err != nil || !isoDate.MatchString(in.Day) {
			return bad("Choose the day of the visit.")
		}
		if c.Role == roleClinician {
			if in.Clinician != 0 && in.Clinician != c.Account {
				return errForbidden
			}
			in.Clinician = c.Account
		}
		if in.Clinician != 0 {
			var ok bool
			if err := s.Store.DB.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM clinic_accounts WHERE owner_id=$1 AND id=$2 AND role='clinician' AND assignable_account(clinic_accounts.id,$3))", owner, in.Clinician, s.Identity != nil).Scan(&ok); err != nil {
				return err
			}
			if !ok {
				return errForbidden
			}
		}
		var configured bool
		if err := s.Store.DB.QueryRowContext(ctx, "SELECT provider->>'kind' NOT IN ('','chatgpt') FROM owners WHERE id=$1", owner).Scan(&configured); err != nil {
			return err
		}
		if !configured {
			return problem{409, "Choose a clinic provider or fictional practice before starting visits. Personal subscriptions cannot process clinic visits."}
		}
		visit = token(12)
		var account any
		if c.Account != 0 {
			account = c.Account
		}
		tx, err := s.Store.DB.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		defer tx.Rollback()
		if err = s.lockRegistrar(ctx, tx, c); err != nil {
			return err
		}
		prior, err := s.reserveVisit(ctx, tx, c, in, p, visit)
		if err != nil {
			return err
		}
		if prior != nil {
			if err = tx.Commit(); err != nil {
				return err
			}
			emit(w, 200, prior)
			return nil
		}
		if in.Registration != nil {
			if err = s.Store.RegisterForVisit(ctx, tx, owner, p, c.actor()); err != nil {
				return err
			}
			in.PatientID = p.ID
		}
		scope, err := visitScope(ctx, tx, c, in.PatientID, "")
		if err != nil {
			return err
		}
		if in.Registration == nil {
			if _, err = s.Store.ReadRegistration(ctx, tx, owner, in.PatientID); err != nil {
				return err
			}
		}
		if !s.currentDepartment(c, scope) {
			return bad("Assign this registration to an active department before creating visits.")
		}
		if in.Clinician != 0 {
			var same bool
			if err = tx.QueryRowContext(ctx, "SELECT account_department($1)=$2", in.Clinician, scope).Scan(&same); err != nil {
				return err
			}
			if !same {
				return errForbidden
			}
		}
		if _, err := tx.ExecContext(ctx, "INSERT INTO visits(id,owner_id,patient_id,visit_day,link_digest,link_expires_at,created_by,link_issuer,clinician_id) VALUES($1,$2,$3,$4,$5,$6,$7,$7,COALESCE(NULLIF($8,0),(SELECT CASE WHEN count(*)=1 THEN min(id) END FROM clinic_accounts WHERE owner_id=$2 AND role='clinician' AND assignable_account(clinic_accounts.id,$9) AND account_department(id)=$10)))",
			visit, owner, in.PatientID, in.Day, digest[:], expires, account, in.Clinician, s.Identity != nil, scope); err != nil {
			return err
		}
		if err = recordVisitLink(ctx, tx, c, visit); err != nil {
			return err
		}
		if err = tx.Commit(); err != nil {
			return err
		}
	}
	v, err := s.Store.Visit(ctx, owner, visit)
	if err != nil {
		return err
	}
	origin := s.PublicOrigin
	if origin == "" {
		origin = "http://" + r.Host
	}
	png, err := qrcode.Encode(origin+"/visit#"+raw, qrcode.Medium, 320)
	if err != nil {
		return err
	}
	emit(w, 200, object{"qr": "data:image/png;base64," + base64.StdEncoding.EncodeToString(png), "url": origin + "/visit#" + raw, "visitId": visit, "patientId": v.PatientID, "day": v.Day, "token": raw, "expiresAt": expires, "linkVersion": visitLinkVersion(digest[:])})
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
	clinical := c.Role == roleClinician
	out := []object{}
	for _, v := range visits {
		if c.Role == roleVitals && c.Account != v.Observer {
			continue
		}
		if c.Role == roleClinician {
			if err = s.assigned(ctx, c, v.ID); errors.Is(err, sql.ErrNoRows) {
				continue
			} else if err != nil {
				return err
			}
		}
		p, err := s.Store.Patient(ctx, owner, v.PatientID)
		if err != nil {
			return err
		}
		if c.Role != roleOwner && c.Department != p.Department {
			continue
		}
		row := object{"visitId": v.ID, "patient": p, "startedAt": v.CreatedAt, "status": "not_started", "linkActive": v.LinkExpires.After(time.Now())}
		if c.Role == roleOwner {
			row["clinicianId"] = v.Clinician
			row["assignmentVersion"] = v.AssignmentVersion
			row["observerId"] = v.Observer
		}
		if c.Role == roleVitals {
			out = append(out, object{"visitId": v.ID, "patient": object{"name": p.Name}, "status": "assigned", "observationRevision": v.ObservationRevision})
			continue
		}
		if clinical {
			row["observationRevision"] = v.ObservationRevision
		}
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
	tx, err := s.Store.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	err = tx.QueryRowContext(ctx, "SELECT owner_id,id,patient_id,link_expires_at FROM visits WHERE link_digest=$1 AND link_expires_at>now() FOR UPDATE", digest[:]).Scan(&owner, &visit, &patient, &expires)
	if !s.ClinicMode && owner != evaluationID {
		return sql.ErrNoRows
	}
	if errors.Is(err, sql.ErrNoRows) {
		return denied
	}
	if err != nil {
		return err
	}
	if old, err := r.Cookie(sessionCookie); err == nil && len(old.Value) == 64 {
		d := sha256.Sum256([]byte(old.Value))
		if _, err := tx.ExecContext(ctx, "DELETE FROM sessions WHERE digest=$1", d[:]); err != nil {
			return err
		}
	}
	raw := token(32)
	session := sha256.Sum256([]byte(raw))
	// The session cannot outlive the link.
	if _, err = tx.ExecContext(ctx, "INSERT INTO sessions(digest,owner_id,expires_at,visit_id) VALUES($1,$2,$3,$4)", session[:], owner, expires, visit); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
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
	var ref clinical.ProviderRef
	if v.EncounterID == "" {
		ref, err = s.defaultProvider(ctx, owner)
		if err != nil {
			return err
		}
	} else {
		encounter, err := s.Store.Get(ctx, owner, v.EncounterID)
		if err != nil {
			return err
		}
		ref = encounter.Provider
	}
	consent := s.visitConsent(ref)
	// A clinic may have changed its contact or retention since intake.
	// Never attribute the new wording to an earlier acceptance.
	if v.EncounterID != "" && consent.Version != v.ConsentVersion {
		consent = VisitConsent{Version: v.ConsentVersion, Lines: []string{}}
	}
	age := 0
	if p.BirthYear != 0 {
		age = time.Now().Year() - p.BirthYear
	}
	destination := provider.Config(ref).Destination()
	var mailbox string
	if owner == 1 {
		if err = s.Store.DB.QueryRowContext(ctx, "SELECT mailbox FROM service_desk WHERE owner_id=1").Scan(&mailbox); err != nil && err != sql.ErrNoRows {
			return err
		}
	}
	emit(w, 200, object{"privacyContact": mailbox, "visitId": v.ID, "patientName": p.Name, "suggestedAge": age, "encounterId": v.EncounterID, "provider": ref,
		"destination": destination, "linkExpiresAt": v.LinkExpires, "consent": consent})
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
		// A retry can have a new request ID. Only the original submitted
		// fields may resolve to success, even after a later correction.
		e, err := s.Store.ResumeClinic(ctx, owner, v, browserSession(r), func(original string) ([]byte, error) {
			in.RequestID = original
			return s.Store.Digest(in)
		})
		if errors.Is(err, store.ErrConflict) {
			return problem{409, "This visit already has a history. This submission was not saved. Reload to review the saved answers and make corrections. Tell staff directly about any urgent concern."}
		}
		if err != nil {
			return err
		}
		return s.deliver(w, r, owner, e, false)
	}
	ref, err := s.defaultProvider(ctx, owner)
	if err != nil {
		return err
	}
	if err := s.Models.Validate(provider.Config(ref)); err != nil || ref.Kind == "chatgpt" {
		return problem{409, "The clinic's model provider is not ready. Tell the front desk."}
	}
	// The patient must have agreed to the notice as it reads now.
	consent := s.visitConsent(ref)
	if in.ConsentVersion != consent.Version {
		return problem{409, "The clinic's notice has changed. Reload the page and read it again."}
	}
	intake := clinical.Intake{GuidedHistory: true, NarrativeFirst: true, Concern: in.Concern, Age: in.Age, PregnancyRelated: *in.PregnancyRelated,
		UrgentNow: *in.UrgentNow, AnsweredBy: in.AnsweredBy, NoticeVersion: in.NoticeVersion}
	e, err := clinical.New(token(16), intake, ref, s.Emergency)
	if err != nil {
		return bad(err.Error())
	}
	digest, err := s.Store.Digest(in)
	if err != nil {
		return err
	}
	e, fresh, err := s.Store.StartClinic(ctx, owner, e, in.RequestID, digest, ref, c.Visit, consent.Version, browserSession(r))
	if err != nil {
		return err
	}
	if err = s.audit(ctx, c, "visit_history_started", e.ID, v.PatientID); err != nil {
		return err
	}
	return s.deliver(w, r, owner, e, fresh)
}
