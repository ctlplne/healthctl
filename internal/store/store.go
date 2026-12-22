// Package store owns PostgreSQL migrations, authenticated record ownership and encryption.
package store

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"time"

	"github.com/ctlplne/healthctl/internal/clinical"
	_ "github.com/jackc/pgx/v5/stdlib"
)

//go:embed migrations/*.sql
var migrations embed.FS

const installationCheck = "Clinical History installation key check"

var ErrConflict = errors.New("record changed or request identifier was reused")
var ErrProviderChanged = errors.New("provider settings changed")

type Store struct {
	DB *sql.DB
	// box encrypts records with the data key. kek is the installation key; it
	// only wraps the data key and the receipt key and seals the key check.
	box        cipher.AEAD
	kek        cipher.AEAD
	key        []byte
	receiptKey []byte
	dataLegacy bool
}

func aead(key []byte) (cipher.AEAD, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCMWithRandomNonce(block)
}

func Open(ctx context.Context, dsn string, key []byte) (*Store, error) {
	if len(key) != 32 {
		return nil, errors.New("expected a 256-bit installation key")
	}
	kek, err := aead(key)
	if err != nil {
		return nil, errors.New("expected a 256-bit installation key")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(12)
	s := &Store{DB: db, kek: kek, key: key}
	if err = s.migrate(ctx); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

// A known prefix can advance in one transaction. Never open an unfamiliar
// later database or try to fill a gap in a divergent installation.
var ErrIncompatibleSchema = errors.New("incompatible migration history")

func pendingMigrations(ctx context.Context, tx *sql.Tx) ([]string, error) {
	files, err := fs.Glob(migrations, "migrations/*.sql")
	if err != nil {
		return nil, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT name FROM schema_migrations ORDER BY name COLLATE "C"`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var name string
		if err = rows.Scan(&name); err != nil {
			return nil, err
		}
		if len(files) == 0 || files[0] != name {
			return nil, ErrIncompatibleSchema
		}
		files = files[1:]
	}
	return files, rows.Err()
}

func (s *Store) migrate(ctx context.Context) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(781341902)"); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "CREATE TABLE IF NOT EXISTS schema_migrations (name text PRIMARY KEY, installed_at timestamptz NOT NULL DEFAULT now())"); err != nil {
		return err
	}
	files, err := pendingMigrations(ctx, tx)
	if err != nil {
		return err
	}
	for _, name := range files {
		content, err := migrations.ReadFile(name)
		if err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, string(content)); err != nil {
			return fmt.Errorf("migration %s: %w", name, err)
		}
		if _, err = tx.ExecContext(ctx, "INSERT INTO schema_migrations(name) VALUES ($1)", name); err != nil {
			return err
		}
	}
	var existing bool
	if err = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM installation_key WHERE id=1)").Scan(&existing); err != nil {
		return err
	}
	const check = installationCheck
	sealed := s.kek.Seal(nil, nil, []byte(check), []byte("key-check"))
	if _, err = tx.ExecContext(ctx, "INSERT INTO installation_key(id, verifier) VALUES(1,$1) ON CONFLICT DO NOTHING", sealed); err != nil {
		return err
	}
	if err = tx.QueryRowContext(ctx, "SELECT verifier FROM installation_key WHERE id=1").Scan(&sealed); err != nil {
		return err
	}
	plain, err := s.kek.Open(nil, nil, sealed, []byte("key-check"))
	if err != nil || string(plain) != check {
		return errors.New("installation data key mismatch")
	}
	if err = s.loadDataKey(ctx, tx, existing); err != nil {
		return err
	}
	if err = s.loadReceiptKey(ctx, tx); err != nil {
		return err
	}
	return tx.Commit()
}

// loadDataKey unwraps the data key, creating it on first use. A new
// installation gets a random key. An installation whose records were written
// before the key hierarchy keeps its original key as the data key.
func (s *Store) loadDataKey(ctx context.Context, tx *sql.Tx, existing bool) error {
	var wrapped []byte
	err := tx.QueryRowContext(ctx, "SELECT wrapped, legacy FROM data_key WHERE id=1").Scan(&wrapped, &s.dataLegacy)
	if errors.Is(err, sql.ErrNoRows) {
		dek := s.key
		s.dataLegacy = existing
		if !existing {
			dek = make([]byte, 32)
			if _, err = rand.Read(dek); err != nil {
				return err
			}
		}
		wrapped = s.kek.Seal(nil, nil, dek, []byte("data-key"))
		if _, err = tx.ExecContext(ctx, "INSERT INTO data_key(id, wrapped, legacy) VALUES(1,$1,$2)", wrapped, s.dataLegacy); err != nil {
			return err
		}
	} else if err != nil {
		return err
	}
	dek, err := s.kek.Open(nil, nil, wrapped, []byte("data-key"))
	if err != nil || len(dek) != 32 {
		return errors.New("installation data key mismatch")
	}
	s.box, err = aead(dek)
	return err
}

// loadReceiptKey unwraps the key for submission receipts. It is random and
// independent of the installation and data keys. An older installation used
// its installation key here; that key is replaced once, which only affects a
// retry of a request submitted before the upgrade.
func (s *Store) loadReceiptKey(ctx context.Context, tx *sql.Tx) error {
	var wrapped []byte
	var independent bool
	err := tx.QueryRowContext(ctx, "SELECT wrapped, independent FROM receipt_key WHERE id=1").Scan(&wrapped, &independent)
	if err == nil {
		if s.receiptKey, err = s.kek.Open(nil, nil, wrapped, []byte("submission-key")); err != nil {
			return err
		}
		if independent {
			return nil
		}
	} else if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if s.receiptKey == nil || hmac.Equal(s.receiptKey, s.key) {
		s.receiptKey = make([]byte, 32)
		if _, err = rand.Read(s.receiptKey); err != nil {
			return err
		}
	}
	wrapped = s.kek.Seal(nil, nil, s.receiptKey, []byte("submission-key"))
	_, err = tx.ExecContext(ctx, "INSERT INTO receipt_key(id, wrapped, independent) VALUES(1,$1,true) ON CONFLICT (id) DO UPDATE SET wrapped=EXCLUDED.wrapped, independent=true", wrapped)
	return err
}

func (s *Store) Digest(v any) ([]byte, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	m := hmac.New(sha256.New, s.receiptKey)
	m.Write([]byte("submission\x00"))
	m.Write(b)
	return m.Sum(nil), nil
}
func aad(owner int, id string) []byte { return []byte(fmt.Sprintf("encounter/v1/%d/%s", owner, id)) }
func (s *Store) encode(owner int, e *clinical.Encounter) ([]byte, error) {
	b, err := clinical.EncodeEncounter(e)
	if err != nil {
		return nil, err
	}
	return s.box.Seal(nil, nil, b, aad(owner, e.ID)), nil
}
func (s *Store) decode(owner int, id string, b []byte) (*clinical.Encounter, error) {
	plain, err := s.box.Open(nil, nil, b, aad(owner, id))
	if err != nil {
		return nil, errors.New("record decryption failed")
	}
	// DecodeEncounter migrates an older payload to the current version.
	e, err := clinical.DecodeEncounter(plain)
	if err != nil {
		return nil, err
	}
	if e.ID != id {
		return nil, errors.New("record identity mismatch")
	}
	e.ApplyInterviewRestrictions()
	return e, nil
}
func (s *Store) Get(ctx context.Context, owner int, id string) (*clinical.Encounter, error) {
	var b []byte
	err := s.DB.QueryRowContext(ctx, "SELECT payload FROM encounters WHERE id=$1 AND owner_id=$2", id, owner).Scan(&b)
	if err != nil {
		return nil, err
	}
	return s.decode(owner, id, b)
}

type Entry struct {
	Pending         string               `json:"pending,omitempty"`
	ID              string               `json:"id"`
	Concern         string               `json:"concern"`
	State           string               `json:"state"`
	Revision        int                  `json:"revision"`
	HistoryRevision int                  `json:"historyRevision"`
	CreatedAt       time.Time            `json:"createdAt"`
	UpdatedAt       time.Time            `json:"updatedAt"`
	Provider        clinical.ProviderRef `json:"provider"`
	Demo            bool                 `json:"demo"`
	// Highest priority active notice, "emergency", "check" or "language".
	Warning string `json:"warning,omitempty"`
}

func listWarning(warnings []clinical.Warning) string {
	highest := ""
	for _, w := range warnings {
		if !w.Active {
			continue
		}
		switch kind := w.DisplayKind(); kind {
		case "language":
			if highest == "" {
				highest = kind
			}
		case "check":
			highest = kind
		default:
			return "emergency"
		}
	}
	return highest
}

func (s *Store) List(ctx context.Context, owner int) ([]Entry, error) {
	rows, err := s.DB.QueryContext(ctx, "SELECT id,payload FROM encounters WHERE owner_id=$1 AND NOT EXISTS (SELECT 1 FROM visits WHERE encounter_id=encounters.id) ORDER BY updated_at DESC,id", owner)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Entry{}
	for rows.Next() {
		var id string
		var b []byte
		if err = rows.Scan(&id, &b); err != nil {
			return nil, err
		}
		e, err := s.decode(owner, id, b)
		if err != nil {
			return nil, err
		}
		warning := listWarning(e.Warnings)
		out = append(out, Entry{e.Pending, e.ID, e.Concern, e.State, e.Revision, e.HistoryRevision, e.CreatedAt, e.UpdatedAt, e.Provider, e.Demo, warning})
	}
	return out, rows.Err()
}

// Create pins the exact disclosed provider in the same transaction as record creation.
// A retry after a settings change still finds the original encounter.
func (s *Store) Create(ctx context.Context, owner int, e *clinical.Encounter, key string, digest []byte, disclosed clinical.ProviderRef) (*clinical.Encounter, bool, error) {
	return s.CreateVisit(ctx, owner, e, key, digest, disclosed, nil, "")
}

var ErrReturnVisit = errors.New("earlier confirmed visit or selected evidence changed")

func (s *Store) CreateVisit(ctx context.Context, owner int, e *clinical.Encounter, key string, digest []byte, disclosed clinical.ProviderRef, v *clinical.ReturnVisit, emergency string) (*clinical.Encounter, bool, error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, false, err
	}
	defer tx.Rollback()
	var cfgJSON []byte
	if err = tx.QueryRowContext(ctx, "SELECT provider FROM owners WHERE id=$1 FOR UPDATE", owner).Scan(&cfgJSON); err != nil {
		return nil, false, err
	}
	var existingID string
	var existing, prev []byte
	err = tx.QueryRowContext(ctx, "SELECT id,payload,create_digest FROM encounters WHERE owner_id=$1 AND create_request=$2 AND NOT EXISTS(SELECT 1 FROM visits WHERE encounter_id=encounters.id)", owner, key).Scan(&existingID, &existing, &prev)
	if err == nil {
		if !bytes.Equal(prev, digest) {
			return nil, false, ErrConflict
		}
		found, err := s.decode(owner, existingID, existing)
		return found, false, err
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return nil, false, err
	}
	var cfg clinical.ProviderRef
	if err = json.Unmarshal(cfgJSON, &cfg); err != nil {
		return nil, false, err
	}
	if cfg != disclosed {
		return nil, false, ErrProviderChanged
	}
	if v != nil && (len(v.DiaryIDs) > 30 || !v.Consent || v.Source == "" && (len(v.DiaryIDs) == 0 || len(v.ReviewIDs)+len(v.Facts)+len(v.Entries)+len(v.Clarifications) > 0)) {
		return nil, false, ErrReturnVisit
	}
	if v != nil && len(v.DiaryIDs) > 0 {
		if err = s.attachDiary(ctx, tx, owner, e, v.DiaryIDs, emergency); err != nil {
			return nil, false, err
		}
	}
	if v != nil && v.Source != "" {
		var sealed []byte
		if err = tx.QueryRowContext(ctx, "SELECT payload FROM encounters WHERE id=$1 AND owner_id=$2 AND NOT EXISTS(SELECT 1 FROM visits WHERE encounter_id=encounters.id) FOR SHARE", v.Source, owner).Scan(&sealed); err != nil {
			return nil, false, err
		}
		prior, err := s.decode(owner, v.Source, sealed)
		if err != nil {
			return nil, false, err
		}
		if err = e.StartReturn(prior, *v, emergency); err != nil {
			return nil, false, ErrReturnVisit
		}
	}
	b, err := s.encode(owner, e)
	if err != nil {
		return nil, false, err
	}
	_, err = tx.ExecContext(ctx, "INSERT INTO encounters(id,owner_id,revision,payload,create_request,create_digest) VALUES($1,$2,$3,$4,$5,$6)", e.ID, owner, e.Revision, b, key, digest)
	if err != nil {
		return nil, false, err
	}
	for _, doc := range e.Documents {
		if doc.PriorEncounter == "" {
			continue
		}
		var original []byte
		if err = tx.QueryRowContext(ctx, "SELECT original FROM encounter_documents WHERE encounter_id=$1 AND document_id=$2", doc.PriorEncounter, doc.ID).Scan(&original); err != nil {
			return nil, false, err
		}
		plain, err := s.box.Open(nil, nil, original, documentAAD(owner, doc.PriorEncounter, doc.ID))
		if err != nil {
			return nil, false, err
		}
		sealed := s.box.Seal(nil, nil, plain, documentAAD(owner, e.ID, doc.ID))
		clear(plain)
		if _, err = tx.ExecContext(ctx, "INSERT INTO encounter_documents(encounter_id,document_id,original) VALUES($1,$2,$3)", e.ID, doc.ID, sealed); err != nil {
			return nil, false, err
		}
	}
	if err = tx.Commit(); err != nil {
		return nil, false, err
	}
	return e, true, nil
}

// Apply persists the patient's mutation and its receipt before inference starts.
func (s *Store) Apply(ctx context.Context, owner int, id string, revision int, key string, digest []byte, mutate func(*clinical.Encounter) error) (*clinical.Encounter, bool, error) {
	return s.apply(ctx, owner, id, "", revision, key, digest, func(_ *sql.Tx, e, _ *clinical.Encounter) error { return mutate(e) })
}

// ApplyRelated reads both sides of a reconciliation under the same ownership
// and revision transaction. Lock order also permits simultaneous opposite joins.
func (s *Store) ApplyRelated(ctx context.Context, owner int, id, source string, revision int, key string, digest []byte, mutate func(*clinical.Encounter, *clinical.Encounter) error) (*clinical.Encounter, bool, error) {
	return s.apply(ctx, owner, id, source, revision, key, digest, func(_ *sql.Tx, e, prior *clinical.Encounter) error { return mutate(e, prior) })
}
func (s *Store) apply(ctx context.Context, owner int, id, source string, revision int, key string, digest []byte, mutate func(*sql.Tx, *clinical.Encounter, *clinical.Encounter) error) (*clinical.Encounter, bool, error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, false, err
	}
	defer tx.Rollback()
	rows, err := tx.QueryContext(ctx, "SELECT id,payload FROM encounters WHERE owner_id=$1 AND (id=$2 OR (id=NULLIF($3,'') AND NOT EXISTS(SELECT 1 FROM visits WHERE encounter_id=encounters.id))) ORDER BY id FOR UPDATE", owner, id, source)
	if err != nil {
		return nil, false, err
	}
	var b, sourcePayload []byte
	for rows.Next() {
		var found string
		var sealed []byte
		if err = rows.Scan(&found, &sealed); err != nil {
			rows.Close()
			return nil, false, err
		}
		if found == id {
			b = sealed
		} else {
			sourcePayload = sealed
		}
	}
	if err = rows.Close(); err != nil {
		return nil, false, err
	}
	if err = rows.Err(); err != nil {
		return nil, false, err
	}
	if b == nil {
		return nil, false, sql.ErrNoRows
	}
	e, err := s.decode(owner, id, b)
	if err != nil {
		return nil, false, err
	}
	var prev []byte
	err = tx.QueryRowContext(ctx, "SELECT digest FROM submissions WHERE encounter_id=$1 AND request_id=$2", id, key).Scan(&prev)
	if err == nil {
		if !bytes.Equal(prev, digest) {
			return nil, false, ErrConflict
		}
		return e, false, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return nil, false, err
	}
	if e.Revision != revision {
		return nil, false, ErrConflict
	}
	var prior *clinical.Encounter
	if source != "" {
		if sourcePayload == nil {
			return nil, false, sql.ErrNoRows
		}
		prior, err = s.decode(owner, source, sourcePayload)
		if err != nil {
			return nil, false, err
		}
	}
	if err = mutate(tx, e, prior); err != nil {
		return nil, false, err
	}
	b, err = s.encode(owner, e)
	if err != nil {
		return nil, false, err
	}
	if _, err = tx.ExecContext(ctx, "UPDATE encounters SET payload=$1,revision=$2,updated_at=now() WHERE owner_id=$3 AND id=$4", b, e.Revision, owner, id); err != nil {
		return nil, false, err
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO submissions VALUES($1,$2,$3)", id, key, digest); err != nil {
		return nil, false, err
	}
	if err = tx.Commit(); err != nil {
		return nil, false, err
	}
	return e, true, nil
}

func (s *Store) Finish(ctx context.Context, owner int, e *clinical.Encounter, expected int) error {
	b, err := s.encode(owner, e)
	if err != nil {
		return err
	}
	res, err := s.DB.ExecContext(ctx, "UPDATE encounters SET payload=$1,revision=$2,updated_at=now() WHERE owner_id=$3 AND id=$4 AND revision=$5", b, e.Revision, owner, e.ID, expected)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return ErrConflict
	}
	return nil
}
func (s *Store) Delete(ctx context.Context, owner int, id string, expected int) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var version int
	if err = tx.QueryRowContext(ctx, "SELECT revision FROM encounters WHERE id=$1 AND owner_id=$2 FOR UPDATE", id, owner).Scan(&version); err != nil {
		return err
	}
	if version != expected {
		return ErrConflict
	}
	if _, err = tx.ExecContext(ctx, "DELETE FROM encounters WHERE id=$1 AND owner_id=$2", id, owner); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO audit_events(owner_id,event) VALUES($1,'encounter_deleted')", owner); err != nil {
		return err
	}
	return tx.Commit()
}

const recoveryLabel = "healthctl-recovery-kit-v1"

// RecoveryFingerprint identifies the installation key that a recovery kit must
// hold. It is derived one way from the key and changes when the key rotates.
// scripts/recovery_kit.py computes the same value.
func (s *Store) RecoveryFingerprint() string {
	m := hmac.New(sha256.New, s.key)
	m.Write([]byte(recoveryLabel))
	h := fmt.Sprintf("%x", m.Sum(nil))[:12]
	return h[0:4] + "-" + h[4:8] + "-" + h[8:12]
}

// FingerprintForTest computes the recovery fingerprint for a raw key.
func FingerprintForTest(key []byte) string { return (&Store{key: key}).RecoveryFingerprint() }

// FinishLease fences the result on the same database row as expiry. Recheck
// the visit session as well as the immutable submission revision at commit.
func (s *Store) FinishLease(ctx context.Context, owner int, e *clinical.Encounter, expected int, job int64, attempt int) error {
	data, err := s.encode(owner, e)
	if err != nil {
		return err
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var task string
	err = tx.QueryRowContext(ctx, `SELECT task FROM model_jobs j WHERE j.id=$1 AND attempts=$2 AND owner_id=$3 AND encounter_id=$4 AND revision=$5
 AND status='running' AND lease_until>clock_timestamp() AND (visit_session IS NULL OR EXISTS(
 SELECT 1 FROM sessions s JOIN visits v ON v.id=s.visit_id WHERE s.digest=j.visit_session AND s.expires_at>now() AND v.encounter_id=j.encounter_id AND v.link_expires_at>now()))
 FOR UPDATE`, job, attempt, owner, e.ID, expected).Scan(&task)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrConflict
	}
	if err != nil {
		return err
	}
	res, err := tx.ExecContext(ctx, "UPDATE encounters SET payload=$1,revision=$2,updated_at=now() WHERE owner_id=$3 AND id=$4 AND revision=$5", data, e.Revision, owner, e.ID, expected)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return ErrConflict
	}
	// A persisted rejection completes the write, but it is still a failed
	// task. Keep its private explanation inside the encrypted history.
	status, reason := "done", ""
	if e.State == clinical.StateFailedRecoverably && e.FailedTask == task {
		status, reason = "failed", "task_failed"
	}
	// Updating the visit can wait on another writer past the deadline.
	// Recheck the actual wall clock and current session after that wait.
	res, err = tx.ExecContext(ctx, `UPDATE model_jobs j SET status=$3,error=$4,finished_at=clock_timestamp(),visit_session=NULL,lease_until=NULL
		WHERE id=$1 AND attempts=$2 AND status='running' AND lease_until>clock_timestamp()
		AND (visit_session IS NULL OR EXISTS(SELECT 1 FROM sessions s JOIN visits v ON v.id=s.visit_id
		WHERE s.digest=j.visit_session AND s.expires_at>clock_timestamp() AND v.encounter_id=j.encounter_id AND v.link_expires_at>clock_timestamp()))`, job, attempt, status, reason)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n != 1 {
		return ErrConflict
	}
	return tx.Commit()
}
