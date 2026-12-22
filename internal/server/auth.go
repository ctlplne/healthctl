package server

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/ctlplne/healthctl/internal/clinical"
	"golang.org/x/crypto/bcrypt"
)

const sessionCookie = "clinical_session"

type credentials struct {
	Username  string `json:"username"`
	Password  string `json:"password"`
	SetupCode string `json:"setupCode,omitempty"`
}

// The UI pins requests to its current actor across login in another tab.
// This opaque hint grants no permission. Authorization still uses the cookie.
func (c signedIn) actorScope() string {
	if c.Owner == 0 {
		return ""
	}
	sum := sha256.Sum256([]byte(strconv.Itoa(c.Owner) + ":" + c.actor()))
	return hex.EncodeToString(sum[:])
}

func csrf(raw string) string {
	h := sha256.Sum256([]byte("csrf-v1:" + raw))
	return hex.EncodeToString(h[:])
}
func (s *Server) identity(r *http.Request) (int, string, error) {
	owner, raw, _, err := s.identityAt(r)
	return owner, raw, err
}

// identityAt also returns when the password was last entered. A session idle
// for longer than the idle limit has ended.
// Only the owner's own session counts here: a staff, clinician or patient
// session is never the owner. Routes use who and permit instead.
func (s *Server) identityAt(r *http.Request) (int, string, time.Time, error) {
	c, err := s.who(r)
	if err != nil || c.Role != roleOwner {
		return 0, "", time.Time{}, err
	}
	return c.Owner, c.raw, c.authenticated, nil
}

var errSessionStore = errors.New("session store unavailable")

func (s *Server) session(w http.ResponseWriter, r *http.Request, _ int) error {
	c, err := s.who(r)
	if err != nil {
		return err
	}
	var setup bool
	ctx, cancel := context.WithTimeout(r.Context(), 4*time.Second)
	defer cancel()
	if err = s.Store.DB.QueryRowContext(ctx, "SELECT NOT EXISTS(SELECT 1 FROM owners)").Scan(&setup); err != nil {
		return errors.Join(errSessionStore, err)
	}
	s.emitCaller(w, setup, c)
	return nil
}

// emitCaller describes the session to the app, including who is signed in.
func (s *Server) emitCaller(w http.ResponseWriter, setup bool, c signedIn) {
	t := ""
	if c.Owner != 0 {
		t = csrf(c.raw)
	}
	emit(w, 200, object{"setupRequired": setup, "setupCodeRequired": setup && s.setupCodeRequired(), "authenticated": c.Owner != 0, "csrf": t, "displayName": s.Name, "notice": clinical.Notice, "noticeVersion": clinical.NoticeVersion, "assessmentNotice": clinical.AssessmentNotice, "modelGuidance": clinical.ModelGuidance(), "emergency": s.Emergency,
		"restoreReview": s.ReviewPending.Load(), "orgLogin": s.Identity != nil && !s.ReviewPending.Load(), "registration": c.Registration, "role": c.Role, "actorScope": c.actorScope(), "accountName": c.Name, "profileId": c.Owner, "clinicMode": (s.ClinicMode && c.Owner < 3) || c.Owner == evaluationID, "evaluation": c.Owner == evaluationID})
}
func (s *Server) emitSession(w http.ResponseWriter, setup bool, owner int, raw string) {
	c := signedIn{Owner: owner, raw: raw}
	if owner != 0 {
		c.Role = roleOwner
	}
	s.emitCaller(w, setup, c)
}
func (s *Server) setCookie(w http.ResponseWriter, raw string, maxAge int) {
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: raw, Path: "/", MaxAge: maxAge, HttpOnly: true, SameSite: http.SameSiteStrictMode, Secure: s.Secure})
}
func (s *Server) setup(w http.ResponseWriter, r *http.Request, _ int) error {
	var in credentials
	if err := decode(w, r, &in); err != nil {
		return err
	}
	in.Username = strings.TrimSpace(in.Username)
	if utf8.RuneCountInString(in.Username) < 2 || len(in.Username) > 80 || utf8.RuneCountInString(in.Password) < 12 || len(in.Password) > 72 {
		return bad("Use a username of 2–80 characters and a password of at least 12 characters (maximum 72 bytes).")
	}
	if err := s.throttle(w, r); err != nil {
		return err
	}
	if !s.checkSetupCode(in.SetupCode) {
		return problem{403, "Enter the one-time setup code from the private operator file to create the owner account."}
	}
	tx, err := s.Store.DB.BeginTx(r.Context(), nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(r.Context(), "SELECT pg_advisory_xact_lock(781341903)"); err != nil {
		return err
	}
	var exists bool
	if err = tx.QueryRowContext(r.Context(), "SELECT EXISTS(SELECT 1 FROM owners)").Scan(&exists); err != nil {
		return err
	}
	if exists {
		return problem{409, "The owner account already exists. Sign in."}
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(in.Password), 12)
	if err != nil {
		return err
	}
	if _, err = tx.ExecContext(r.Context(), "INSERT INTO owners(id,username,password_hash) VALUES(1,$1,$2)", in.Username, hash); err != nil {
		return err
	}
	client, _ := clientKey(r)
	if _, err = tx.ExecContext(r.Context(), "DELETE FROM login_attempts WHERE client=$1", client); err != nil {
		return err
	}
	return s.finishLogin(w, r, tx, 1)
}
func (s *Server) finishLogin(w http.ResponseWriter, r *http.Request, tx *sql.Tx, owner int) error {
	raw := token(32)
	digest := sha256.Sum256([]byte(raw))
	if _, err := tx.ExecContext(r.Context(), "DELETE FROM sessions WHERE expires_at<=now()"); err != nil {
		return err
	}
	if _, err := tx.ExecContext(r.Context(), "INSERT INTO sessions VALUES($1,$2,now()+interval '12 hours')", digest[:], owner); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	s.setCookie(w, raw, int(SessionLife.Seconds()))
	s.emitSession(w, false, owner, raw)
	return nil
}
func (s *Server) login(w http.ResponseWriter, r *http.Request, _ int) error {
	var in credentials
	if err := decode(w, r, &in); err != nil {
		return err
	}
	// Attempts are counted per client: a remote client is locked out after ten
	// failures, while this machine is only slowed down, so the owner can always
	// sign in locally.
	if err := s.throttle(w, r); err != nil {
		return err
	}
	// One bcrypt comparison at the stored cost for each login, including an
	// unknown username. The fallback hash can never authorize a name mismatch.
	username := strings.TrimSpace(in.Username)
	var owner, account int
	var matched bool
	var hash []byte
	err := s.Store.DB.QueryRowContext(r.Context(), `SELECT COALESCE(a.owner_id,o.id),COALESCE(a.id,0),
	  o.username=$1 OR a.id IS NOT NULL, COALESCE(a.password_hash,o.password_hash)
	  FROM owners o LEFT JOIN clinic_accounts a ON a.username=$1 AND o.username<>$1
	    AND (a.owner_id=2 OR (a.owner_id=1 AND $2))
	    AND NOT EXISTS (SELECT 1 FROM org_identities i WHERE i.account=a.id)
	  WHERE o.id=1`, username, s.ClinicMode && s.Identity == nil).Scan(&owner, &account, &matched, &hash)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	denied := problem{401, "The username or password did not match."}
	if owner == 0 || bcrypt.CompareHashAndPassword(hash, []byte(in.Password)) != nil || !matched || (s.ReviewPending.Load() && (owner != 1 || account != 0)) {
		return denied
	}
	tx, err := s.Store.DB.BeginTx(r.Context(), nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// Never create a session if recovery or offboarding changed the principal
	// while the password comparison was running.
	var ok bool
	query := "SELECT true FROM owners WHERE id=$1 AND username=$2 AND password_hash=$3 FOR SHARE"
	principal := owner
	if account != 0 {
		query = "SELECT true FROM clinic_accounts WHERE id=$1 AND username=$2 AND password_hash=$3 FOR SHARE"
		principal = account
	}
	if err = tx.QueryRowContext(r.Context(), query, principal, username, hash).Scan(&ok); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return denied
		}
		return err
	}
	if _, err = tx.ExecContext(r.Context(), "DELETE FROM login_budget WHERE id=1"); err != nil {
		return err
	}
	client, _ := clientKey(r)
	if _, err = tx.ExecContext(r.Context(), "DELETE FROM login_attempts WHERE client=$1", client); err != nil {
		return err
	}
	if account != 0 {
		return s.finishClinicLogin(w, r, tx, owner, account)
	}
	return s.finishLogin(w, r, tx, owner)
}

// finishClinicLogin starts a session for a staff or clinician account.
func (s *Server) finishClinicLogin(w http.ResponseWriter, r *http.Request, tx *sql.Tx, owner, account int) error {
	raw := token(32)
	digest := sha256.Sum256([]byte(raw))
	if _, err := tx.ExecContext(r.Context(), "DELETE FROM sessions WHERE expires_at<=now()"); err != nil {
		return err
	}
	if _, err := tx.ExecContext(r.Context(), "INSERT INTO sessions(digest,owner_id,expires_at,account_id) VALUES($1,$2,now()+interval '12 hours',$3)", digest[:], owner, account); err != nil {
		return err
	}
	var c signedIn
	if err := tx.QueryRowContext(r.Context(), "SELECT role,display_name,registration FROM clinic_accounts WHERE id=$1", account).Scan(&c.Role, &c.Name, &c.Registration); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	c.Owner, c.Account, c.raw = owner, account, raw
	if err := s.audit(r.Context(), c, "signed_in", "", ""); err != nil {
		return err
	}
	s.setCookie(w, raw, int(SessionLife.Seconds()))
	s.emitCaller(w, false, c)
	return nil
}
func (s *Server) logout(w http.ResponseWriter, r *http.Request, owner int) error {
	c, err := r.Cookie(sessionCookie)
	if err != nil {
		return err
	}
	digest := sha256.Sum256([]byte(c.Value))
	if _, err = s.Store.DB.ExecContext(r.Context(), "DELETE FROM sessions WHERE owner_id=$1 AND digest=$2", owner, digest[:]); err != nil {
		return err
	}
	s.setCookie(w, "", -1)
	s.emitSession(w, false, 0, "")
	return nil
}
