package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/ctlplne/healthctl/internal/ehr"
)

type ReceivedResult struct {
	Result   ehr.LabResult `json:"result"`
	Revision int           `json:"revision"`
	Replaces int           `json:"replaces,omitempty"`
	Author   int           `json:"author"`
	At       time.Time     `json:"at"`
}

var ErrLabConflict = errors.New("result conflict")

func resultAAD(visit string, revision int) []byte {
	return []byte(fmt.Sprintf("healthctl/lab/1/%s/%d", visit, revision))
}

func (s *Store) openResult(visit string, revision int, cipher []byte) (ReceivedResult, error) {
	var row ReceivedResult
	data, err := s.box.Open(nil, nil, cipher, resultAAD(visit, revision))
	if err != nil {
		return row, err
	}
	if json.Unmarshal(data, &row) != nil || revision != row.Revision {
		return row, errors.New("invalid result record")
	}
	return row, nil
}

func (s *Store) LabHistory(ctx context.Context, owner, account int, visit string) ([]ReceivedResult, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT r.revision,r.payload FROM received_results r JOIN visits v ON v.id=r.visit_id
 WHERE r.owner_id=$1 AND v.owner_id=$1 AND v.clinician_id=$2 AND r.visit_id=$3 ORDER BY r.revision`, owner, account, visit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []ReceivedResult{}
	for rows.Next() {
		var rev int
		var raw []byte
		if err = rows.Scan(&rev, &raw); err != nil {
			return nil, err
		}
		row, err := s.openResult(visit, rev, raw)
		if err != nil {
			return nil, err
		}
		result = append(result, row)
	}
	return result, rows.Err()
}

// A message control ID is unique across visits. Only a later correction
// on the same order, specimen time, test and visit can supersede a result.
func (s *Store) AcceptLab(ctx context.Context, owner, account int, visit string, revision int, r ehr.LabResult) (bool, error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	// Serialize the external order namespace, even for two different patients.
	var locked int
	if err = tx.QueryRowContext(ctx, "SELECT id FROM owners WHERE id=$1 FOR UPDATE", owner).Scan(&locked); err != nil {
		return false, err
	}
	var current int
	var patient string
	if err = tx.QueryRowContext(ctx, `SELECT lab_revision,patient_id FROM visits WHERE owner_id=$1 AND id=$2 AND clinician_id=$3 FOR UPDATE`, owner, visit, account).Scan(&current, &patient); err != nil {
		return false, err
	}
	message, err := s.Digest([]any{"test-oru-1", owner, r.Control})
	if err != nil {
		return false, err
	}
	order, err := s.Digest([]any{"test-order-1", owner, r.Order})
	if err != nil {
		return false, err
	}
	var previousVisit string
	var rev int
	var raw []byte
	err = tx.QueryRowContext(ctx, "SELECT visit_id,revision,payload FROM received_results WHERE owner_id=$1 AND message_key=$2", owner, message).Scan(&previousVisit, &rev, &raw)
	if err == nil {
		if previousVisit != visit {
			return false, ErrLabConflict
		}
		old, err := s.openResult(visit, rev, raw)
		if err != nil {
			return false, err
		}
		if old.Result != r {
			return false, ErrLabConflict
		}
		return true, nil
	}
	if err != sql.ErrNoRows {
		return false, err
	}
	if current != revision || current >= 100 {
		return false, ErrConflict
	}
	row := ReceivedResult{Result: r, Revision: revision + 1, Author: account, At: time.Now().UTC()}
	err = tx.QueryRowContext(ctx, "SELECT visit_id,revision,payload FROM received_results WHERE owner_id=$1 AND order_key=$2 ORDER BY id DESC LIMIT 1", owner, order).Scan(&previousVisit, &rev, &raw)
	switch err {
	case sql.ErrNoRows:
		if r.Status != "F" {
			return false, ErrLabConflict
		}
	case nil:
		if previousVisit != visit || r.Status != "C" {
			return false, ErrLabConflict
		}
		old, err := s.openResult(visit, rev, raw)
		if err != nil {
			return false, err
		}
		a := old.Result
		if a.Code != r.Code || a.Label != r.Label || !a.Collected.Equal(r.Collected) || !r.Sent.After(a.Sent) {
			return false, ErrLabConflict
		}
		row.Replaces = rev
	default:
		return false, err
	}
	data, err := json.Marshal(row)
	if err != nil {
		return false, err
	}
	blob := s.box.Seal(nil, nil, data, resultAAD(visit, row.Revision))
	if _, err = tx.ExecContext(ctx, `INSERT INTO received_results(owner_id,visit_id,revision,message_key,order_key,payload) VALUES($1,$2,$3,$4,$5,$6)`, owner, visit, row.Revision, message, order, blob); err != nil {
		return false, err
	}
	if _, err = tx.ExecContext(ctx, "UPDATE visits SET lab_revision=lab_revision+1 WHERE id=$1", visit); err != nil {
		return false, err
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO audit_events(owner_id,actor,event,patient_id) VALUES($1,$2,'test_lab_accepted',$3)", owner, fmt.Sprintf("clinician:%d", account), patient); err != nil {
		return false, err
	}
	return false, tx.Commit()
}

func rotateResults(ctx context.Context, tx *sql.Tx, reseal func([]byte, []byte) ([]byte, error)) error {
	var last int64
	for {
		var visit string
		var revision int
		var raw []byte
		err := tx.QueryRowContext(ctx, "SELECT id,visit_id,revision,payload FROM received_results WHERE id>$1 ORDER BY id LIMIT 1 FOR UPDATE", last).Scan(&last, &visit, &revision, &raw)
		if err == sql.ErrNoRows {
			return nil
		}
		if err != nil {
			return err
		}
		rotated, err := reseal(raw, resultAAD(visit, revision))
		if err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, "UPDATE received_results SET payload=$1 WHERE id=$2", rotated, last); err != nil {
			return err
		}
	}
}

// AssignedResults resolves the current patient and every compared source
// in one snapshot. Reassignment removes a visit from both sides. Return
// only the newest accepted version of each order, never the old value.
func (s *Store) AssignedResults(ctx context.Context, owner, account int, encounter string) ([]ComparedResult, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT v.encounter_id,v.id,r.revision,r.payload FROM visits origin
 JOIN visits v ON v.patient_id=origin.patient_id AND v.owner_id=origin.owner_id AND v.clinician_id=origin.clinician_id
 JOIN received_results r ON r.visit_id=v.id AND r.owner_id=v.owner_id
 WHERE origin.encounter_id=$1 AND origin.owner_id=$2 AND origin.clinician_id=$3 AND v.encounter_id IS NOT NULL
 AND NOT EXISTS (SELECT 1 FROM received_results newer WHERE newer.owner_id=r.owner_id AND newer.order_key=r.order_key AND newer.id>r.id)
 ORDER BY r.id DESC`, encounter, owner, account)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ComparedResult{}
	for rows.Next() {
		var entry ComparedResult
		var raw []byte
		var visit string
		var revision int
		if err = rows.Scan(&entry.Encounter, &visit, &revision, &raw); err != nil {
			return nil, err
		}
		if entry.Record, err = s.openResult(visit, revision, raw); err != nil {
			return nil, err
		}
		out = append(out, entry)
	}
	return out, rows.Err()
}

type ComparedResult struct {
	Encounter string
	Record    ReceivedResult
}
