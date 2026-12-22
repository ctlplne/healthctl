package store

import (
	"context"
	"database/sql"

	"github.com/ctlplne/healthctl/internal/clinical"
)

// Lock the exact confirmed snapshot until the disclosure audit commits.
// The registration is available only to the handler after authorization.
func (s *Store) EmergencySnapshot(ctx context.Context, tx *sql.Tx, visit string, recipient int, directory bool) (*clinical.Encounter, Patient, error) {
	var raw, identity []byte
	var encounter, person string
	err := tx.QueryRowContext(ctx, `SELECT e.id,e.payload,p.id,p.payload FROM visits v
 JOIN patients p ON p.id=v.patient_id AND p.owner_id=1
 JOIN encounters e ON e.id=v.encounter_id AND e.owner_id=1
 JOIN clinic_accounts a ON a.id=$2 AND a.owner_id=1 AND a.role='clinician'
 WHERE v.id=$1 AND v.owner_id=1 AND v.clinician_id<>$2
 AND assignable_account(a.id,$3) AND account_department(a.id)=p.department
 FOR UPDATE OF v FOR SHARE OF e,p,a`, visit, recipient, directory).Scan(&encounter, &raw, &person, &identity)
	if err != nil {
		return nil, Patient{}, err
	}
	e, err := s.decode(1, encounter, raw)
	if err != nil {
		return nil, Patient{}, err
	}
	if e.HistoryRevision == 0 || e.ConfirmedRevision != e.HistoryRevision {
		return nil, Patient{}, ErrConflict
	}
	p, err := s.openPatient(1, person, identity)
	return e, p, err
}
