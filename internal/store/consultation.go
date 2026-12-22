package store

import (
	"context"
	"database/sql"
	"time"

	"github.com/ctlplne/healthctl/internal/clinical"
)

// ConsultationTarget is used only inside the locked handoff transaction.
// The registered name is checked locally and is never returned by pairing.
type ConsultationTarget struct {
	Visit, Encounter, RegisteredName, Clinician string
	Revision, Recipient                         int
	Expires                                     time.Time
}

func (s *Store) LockConsultation(ctx context.Context, tx *sql.Tx, id string, directory bool) (ConsultationTarget, error) {
	var t ConsultationTarget
	var raw, identity []byte
	var person string
	err := tx.QueryRowContext(ctx, `SELECT v.id,e.id,e.revision,e.payload,p.id,p.payload,a.id,a.display_name,v.link_expires_at
 FROM visits v JOIN encounters e ON e.id=v.encounter_id AND e.owner_id=1
 JOIN patients p ON p.id=v.patient_id AND p.owner_id=1
 JOIN clinic_accounts a ON a.id=v.clinician_id AND a.owner_id=1 AND a.role='clinician'
 WHERE v.owner_id=1 AND e.id=$1 AND v.link_digest IS NOT NULL AND v.link_expires_at>clock_timestamp()
 AND v.consent_at IS NOT NULL AND v.consent_version<>'' AND assignable_account(a.id,$2)
 AND account_department(a.id)=p.department
 FOR UPDATE OF v FOR SHARE OF e,p,a`, id, directory).Scan(&t.Visit, &t.Encounter, &t.Revision, &raw, &person, &identity, &t.Recipient, &t.Clinician, &t.Expires)
	if err != nil {
		return t, err
	}
	e, err := s.decode(1, id, raw)
	if err != nil {
		return t, err
	}
	if !shareableHistory(e) {
		return t, ErrConflict
	}
	p, err := s.openPatient(1, person, identity)
	t.RegisteredName = p.Name
	return t, err
}

func shareableHistory(e *clinical.Encounter) bool {
	return !e.Demo && !e.DemoPractice && e.Provider.Kind != "demo" && e.HistoryRevision > 0 && e.ConfirmedRevision == e.HistoryRevision && e.PendingTask() == ""
}

func (s *Store) LockPersonalHistory(ctx context.Context, tx *sql.Tx, id string, revision int) (*clinical.Encounter, error) {
	var raw []byte
	if err := tx.QueryRowContext(ctx, `SELECT payload FROM encounters e
 WHERE e.owner_id=1 AND e.id=$1 AND e.revision=$2
 AND NOT EXISTS (SELECT 1 FROM visits v WHERE v.encounter_id=e.id) FOR SHARE OF e`, id, revision).Scan(&raw); err != nil {
		return nil, err
	}
	e, err := s.decode(1, id, raw)
	if err != nil {
		return nil, err
	}
	if !shareableHistory(e) {
		return nil, ErrConflict
	}
	return e, nil
}

// AnswerReview holds the evidence and authorization snapshot for one visit.
// Binding stays inside the transaction. It is never returned by the API.
type AnswerReview struct {
	Visit, Patient string
	Clinician      int
	Binding        []byte
	History        *clinical.Encounter
}

func (s *Store) LockAnswerReview(ctx context.Context, tx *sql.Tx, owner int, id string, directory bool) (AnswerReview, error) {
	var t AnswerReview
	var link, raw []byte
	var assignment, consent string
	var agreed, expires time.Time
	var revision int
	err := tx.QueryRowContext(ctx, `SELECT v.id,p.id,a.id,v.assignment_version::text,v.link_digest,
 v.link_expires_at,v.consent_version,v.consent_at,e.revision,e.payload
 FROM visits v JOIN encounters e ON e.id=v.encounter_id AND e.owner_id=v.owner_id
 JOIN patients p ON p.id=v.patient_id AND p.owner_id=v.owner_id
 JOIN clinic_accounts a ON a.id=v.clinician_id AND a.owner_id=v.owner_id AND a.role='clinician'
 WHERE v.owner_id=$1 AND e.id=$2 AND v.link_digest IS NOT NULL AND v.link_expires_at>clock_timestamp()
 AND v.consent_at IS NOT NULL AND v.consent_version<>'' AND assignable_account(a.id,$3)
 AND account_department(a.id)=p.department
 FOR UPDATE OF v FOR SHARE OF e,p,a`, owner, id, directory).Scan(&t.Visit, &t.Patient, &t.Clinician, &assignment, &link, &expires, &consent, &agreed, &revision, &raw)
	if err != nil {
		return t, err
	}
	t.History, err = s.decode(owner, id, raw)
	if err != nil {
		return t, err
	}
	if t.History.Revision != revision {
		return t, ErrConflict
	}
	t.Binding, err = s.Digest([]any{"answer-review-v1", owner, t.Visit, t.Patient, id, revision, t.Clinician, assignment, link, expires.UTC(), consent, agreed.UTC()})
	return t, err
}
