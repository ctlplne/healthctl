package store

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/ctlplne/healthctl/internal/clinical"
)

// Patient is the record staff keep for one person. It is encrypted at rest
// with the installation's data key, like every other record.
type Patient struct {
	Department   string `json:"department,omitempty"`
	ID           string `json:"id"`
	Name         string `json:"name"`
	RecordNumber string `json:"recordNumber,omitempty"`
	BirthYear    int    `json:"birthYear,omitempty"`
	// ABHA is the patient's Ayushman Bharat Health Account number or address,
	// as staff typed it. The app does not verify it with ABDM.
	ABHA string `json:"abha,omitempty"`
}

func patientAAD(owner int, id string) []byte {
	return []byte(fmt.Sprintf("healthctl/patient/%d/%s", owner, id))
}

func (s *Store) openPatient(owner int, id string, raw []byte) (Patient, error) {
	var p Patient
	b, err := s.box.Open(nil, nil, raw, patientAAD(owner, id))
	if err != nil {
		return p, errors.New("record decryption failed")
	}
	if err = json.Unmarshal(b, &p); err == nil && p.ID != id {
		err = errors.New("record identity mismatch")
	}
	return p, err
}

func (s *Store) SavePatient(ctx context.Context, owner int, p Patient) error {
	return s.insertRegistration(ctx, s.DB, owner, p)
}

// RegisterForVisit writes the encrypted record and its audit event inside
// the same transaction as the first visit and the one-use receipt.
func (s *Store) RegisterForVisit(ctx context.Context, tx *sql.Tx, owner int, p Patient, actor string) error {
	if err := s.insertRegistration(ctx, tx, owner, p); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, "INSERT INTO audit_events(owner_id,actor,event,patient_id) VALUES($1,$2,'patient_created',$3)", owner, actor, p.ID)
	return err
}

func (s *Store) insertRegistration(ctx context.Context, q interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}, owner int, p Patient) error {
	department := p.Department
	p.Department = "" // Policy metadata is read from its own column.
	b, err := json.Marshal(p)
	if err != nil {
		return err
	}
	_, err = q.ExecContext(ctx, "INSERT INTO patients(id,owner_id,department,payload) VALUES($1,$2,$3,$4)", p.ID, owner, department, s.box.Seal(nil, nil, b, patientAAD(owner, p.ID)))
	return err
}

func (s *Store) Patient(ctx context.Context, owner int, id string) (Patient, error) {
	return s.ReadRegistration(ctx, s.DB, owner, id)
}

// ReadRegistration also supports a transaction holding the registration lock.
func (s *Store) ReadRegistration(ctx context.Context, q interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, owner int, id string) (Patient, error) {
	var raw []byte
	var department string
	if err := q.QueryRowContext(ctx, "SELECT payload,department FROM patients WHERE owner_id=$1 AND id=$2", owner, id).Scan(&raw, &department); err != nil {
		return Patient{}, err
	}
	p, err := s.openPatient(owner, id, raw)
	p.Department = department
	return p, err
}

// Patients lists every patient record, newest first.
func (s *Store) Patients(ctx context.Context, owner int) ([]Patient, error) {
	return s.PatientsIn(ctx, owner, nil)
}

func (s *Store) PatientsIn(ctx context.Context, owner int, department *string) ([]Patient, error) {
	rows, err := s.DB.QueryContext(ctx, "SELECT id,payload,department FROM patients WHERE owner_id=$1 AND ($2::text IS NULL OR department=$2) ORDER BY created_at DESC, id", owner, department)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Patient{}
	for rows.Next() {
		var id string
		var raw []byte
		var scope string
		if err = rows.Scan(&id, &raw, &scope); err != nil {
			return nil, err
		}
		p, err := s.openPatient(owner, id, raw)
		if err != nil {
			return nil, err
		}
		p.Department = scope
		out = append(out, p)
	}
	return out, rows.Err()
}

// Visit is one patient's history for one day.
type Visit struct {
	AssignmentVersion             string `json:"-"`
	Observer, ObservationRevision int
	Clinician                     int
	ID                            string
	PatientID                     string
	EncounterID                   string
	Day                           string
	LinkExpires                   time.Time
	CreatedAt                     time.Time
	// ConsentVersion and ConsentAt record the notice the patient agreed to.
	ConsentVersion string
	ConsentAt      time.Time
}

func scanVisit(row interface{ Scan(...any) error }) (Visit, error) {
	var v Visit
	var encounter sql.NullString
	var expires sql.NullTime
	var day time.Time
	var consent sql.NullString
	var consentAt sql.NullTime
	err := row.Scan(&v.ID, &v.PatientID, &encounter, &day, &expires, &v.CreatedAt, &consent, &consentAt, &v.Clinician, &v.Observer, &v.ObservationRevision, &v.AssignmentVersion)
	v.EncounterID, v.LinkExpires, v.Day = encounter.String, expires.Time, day.Format(time.DateOnly)
	v.ConsentVersion, v.ConsentAt = consent.String, consentAt.Time
	return v, err
}

const visitColumns = "id,patient_id,encounter_id,visit_day,link_expires_at,created_at,consent_version,consent_at,COALESCE(clinician_id,0),COALESCE(observer_id,0),observation_revision,assignment_version::text"

func (s *Store) Visit(ctx context.Context, owner int, id string) (Visit, error) {
	return scanVisit(s.DB.QueryRowContext(ctx, "SELECT "+visitColumns+" FROM visits WHERE owner_id=$1 AND id=$2", owner, id))
}

// VisitsOn lists a day's visits in the order they were started.
func (s *Store) VisitsOn(ctx context.Context, owner int, day string) ([]Visit, error) {
	rows, err := s.DB.QueryContext(ctx, "SELECT "+visitColumns+" FROM visits WHERE owner_id=$1 AND visit_day=$2 ORDER BY created_at, id", owner, day)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Visit{}
	for rows.Next() {
		v, err := scanVisit(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// VisitForEncounter reports the visit an encounter belongs to, if any.
func (s *Store) VisitForEncounter(ctx context.Context, owner int, encounter string) (string, string, error) {
	var visit, patient string
	err := s.DB.QueryRowContext(ctx, "SELECT id,patient_id FROM visits WHERE owner_id=$1 AND encounter_id=$2", owner, encounter).Scan(&visit, &patient)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", nil
	}
	return visit, patient, err
}

// DeletePatient removes a patient record, its visits and every history taken
// for those visits, and leaves one audit row naming who did it. It returns the
// removed histories so the caller can stop any model call still running.
func (s *Store) DeletePatient(ctx context.Context, owner int, id, actor, event string) ([]string, error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	var found string
	if err = tx.QueryRowContext(ctx, "SELECT id FROM patients WHERE owner_id=$1 AND id=$2 FOR UPDATE", owner, id).Scan(&found); err != nil {
		return nil, err
	}
	rows, err := tx.QueryContext(ctx, "DELETE FROM encounters WHERE owner_id=$1 AND id IN (SELECT encounter_id FROM visits WHERE owner_id=$1 AND patient_id=$2 AND encounter_id IS NOT NULL) RETURNING id", owner, id)
	if err != nil {
		return nil, err
	}
	var removed []string
	for rows.Next() {
		var e string
		if err = rows.Scan(&e); err != nil {
			rows.Close()
			return nil, err
		}
		removed = append(removed, e)
	}
	if err = rows.Close(); err != nil {
		return nil, err
	}
	// Visits and patient sessions go with the patient through foreign keys.
	if _, err = tx.ExecContext(ctx, "DELETE FROM patients WHERE owner_id=$1 AND id=$2", owner, id); err != nil {
		return nil, err
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO audit_events(owner_id,event,actor,patient_id) VALUES($1,$2,$3,$4)", owner, event, actor, id); err != nil {
		return nil, err
	}
	return removed, tx.Commit()
}

// PatientRef names one patient record of one owner.
type PatientRef struct {
	Owner int
	ID    string
}

// PatientsPastRetention lists patient records whose newest visit day (or, with
// no visit, whose registration) is more than days old.
func (s *Store) PatientsPastRetention(ctx context.Context, days int) ([]PatientRef, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT p.owner_id,p.id FROM patients p
		WHERE GREATEST(p.created_at::date, COALESCE((SELECT max(v.visit_day) FROM visits v WHERE v.patient_id=p.id), p.created_at::date)) < current_date - $1::int
		ORDER BY p.id`, days)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []PatientRef
	for rows.Next() {
		var r PatientRef
		if err = rows.Scan(&r.Owner, &r.ID); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// ResumeClinic checks the existing visit and submission in one snapshot.
// Compare with the original receipt, never the possibly corrected history.
func (s *Store) ResumeClinic(ctx context.Context, owner int, v Visit, session [32]byte, digest func(string) ([]byte, error)) (*clinical.Encounter, error) {
	var key sql.NullString
	var previous, data []byte
	err := s.DB.QueryRowContext(ctx, `SELECT e.create_request, e.create_digest, e.payload
 FROM visits v JOIN encounters e ON e.owner_id=v.owner_id AND e.id=v.encounter_id
 JOIN sessions s ON s.owner_id=v.owner_id AND s.visit_id=v.id
 WHERE v.owner_id=$1 AND v.id=$2 AND v.encounter_id=$3 AND v.link_expires_at>now()
 AND s.digest=$4 AND s.expires_at>now()`, owner, v.ID, v.EncounterID, session[:]).Scan(&key, &previous, &data)
	if err != nil {
		return nil, err
	}
	id, ok := strings.CutPrefix(key.String, "clinic:"+v.ID+":")
	if !ok || id == "" || len(previous) == 0 {
		return nil, ErrConflict
	}
	actual, err := digest(id)
	if err != nil {
		return nil, err
	}
	if !bytes.Equal(previous, actual) {
		return nil, ErrConflict
	}
	return s.decode(owner, v.EncounterID, data)
}

// StartClinic binds consent and the new encounter under the same lock as
// invitation revocation. A repeated request can only replay its own visit.
func (s *Store) StartClinic(ctx context.Context, owner int, e *clinical.Encounter, request string, digest []byte, ref clinical.ProviderRef, visit, consent string, session [32]byte) (*clinical.Encounter, bool, error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, false, err
	}
	defer tx.Rollback()
	var data []byte
	if err = tx.QueryRowContext(ctx, "SELECT provider FROM owners WHERE id=$1 FOR SHARE", owner).Scan(&data); err != nil {
		return nil, false, err
	}
	var actual clinical.ProviderRef
	if json.Unmarshal(data, &actual) != nil || actual != ref {
		return nil, false, ErrProviderChanged
	}
	var current sql.NullString
	if err = tx.QueryRowContext(ctx, `SELECT encounter_id FROM visits WHERE owner_id=$1 AND id=$2 AND link_expires_at>now() AND EXISTS
 (SELECT 1 FROM sessions WHERE digest=$3 AND visit_id=$2 AND expires_at>now()) FOR UPDATE`, owner, visit, session[:]).Scan(&current); err != nil {
		return nil, false, err
	}
	if current.Valid {
		var prev []byte
		if err = tx.QueryRowContext(ctx, "SELECT payload,create_digest FROM encounters WHERE id=$1 AND owner_id=$2", current.String, owner).Scan(&data, &prev); err != nil {
			return nil, false, err
		}
		if !bytes.Equal(prev, digest) {
			return nil, false, ErrConflict
		}
		prior, err := s.decode(owner, current.String, data)
		return prior, false, err
	}
	data, err = s.encode(owner, e)
	if err != nil {
		return nil, false, err
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO encounters(id,owner_id,revision,payload,create_request,create_digest) VALUES($1,$2,$3,$4,$5,$6)", e.ID, owner, e.Revision, data, "clinic:"+visit+":"+request, digest); err != nil {
		return nil, false, err
	}
	if _, err = tx.ExecContext(ctx, "UPDATE visits SET encounter_id=$1,consent_version=$2,consent_at=now() WHERE owner_id=$3 AND id=$4", e.ID, consent, owner, visit); err != nil {
		return nil, false, err
	}
	return e, true, tx.Commit()
}

// WalkVisitHistories reads one workspace at one database snapshot. The
// callback must not issue queries while the transaction is streaming rows.
// Unstarted visits still count, with no decrypted history.
func (s *Store) WalkVisitHistories(ctx context.Context, tx *sql.Tx, owner int, visit func(time.Time, *clinical.Encounter) error) error {
	rows, err := tx.QueryContext(ctx, `SELECT v.created_at, v.encounter_id, e.payload
		FROM visits v LEFT JOIN encounters e ON e.id=v.encounter_id AND e.owner_id=v.owner_id
		WHERE v.owner_id=$1 ORDER BY v.created_at, v.id`, owner)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var opened time.Time
		var id sql.NullString
		var raw []byte
		if err := rows.Scan(&opened, &id, &raw); err != nil {
			return err
		}
		var history *clinical.Encounter
		if id.Valid {
			if raw == nil {
				return sql.ErrNoRows
			}
			history, err = s.decode(owner, id.String, raw)
			if err != nil {
				return err
			}
		}
		if err := visit(opened, history); err != nil {
			return err
		}
	}
	return rows.Err()
}
