package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// Patient is the record staff keep for one person. It is encrypted at rest
// with the installation's data key, like every other record.
type Patient struct {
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
	b, err := json.Marshal(p)
	if err != nil {
		return err
	}
	_, err = s.DB.ExecContext(ctx, "INSERT INTO patients(id,owner_id,payload) VALUES($1,$2,$3)", p.ID, owner, s.box.Seal(nil, nil, b, patientAAD(owner, p.ID)))
	return err
}

func (s *Store) Patient(ctx context.Context, owner int, id string) (Patient, error) {
	var raw []byte
	if err := s.DB.QueryRowContext(ctx, "SELECT payload FROM patients WHERE owner_id=$1 AND id=$2", owner, id).Scan(&raw); err != nil {
		return Patient{}, err
	}
	return s.openPatient(owner, id, raw)
}

// Patients lists every patient record, newest first.
func (s *Store) Patients(ctx context.Context, owner int) ([]Patient, error) {
	rows, err := s.DB.QueryContext(ctx, "SELECT id,payload FROM patients WHERE owner_id=$1 ORDER BY created_at DESC, id", owner)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Patient{}
	for rows.Next() {
		var id string
		var raw []byte
		if err = rows.Scan(&id, &raw); err != nil {
			return nil, err
		}
		p, err := s.openPatient(owner, id, raw)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// Visit is one patient's history for one day.
type Visit struct {
	ID          string
	PatientID   string
	EncounterID string
	Day         string
	LinkExpires time.Time
	CreatedAt   time.Time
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
	err := row.Scan(&v.ID, &v.PatientID, &encounter, &day, &expires, &v.CreatedAt, &consent, &consentAt)
	v.EncounterID, v.LinkExpires, v.Day = encounter.String, expires.Time, day.Format(time.DateOnly)
	v.ConsentVersion, v.ConsentAt = consent.String, consentAt.Time
	return v, err
}

const visitColumns = "id,patient_id,encounter_id,visit_day,link_expires_at,created_at,consent_version,consent_at"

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
