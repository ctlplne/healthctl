package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"github.com/ctlplne/healthctl/internal/clinical"
)

type Observation = clinical.Observation

func observationAAD(visit string, revision int) []byte {
	return []byte(fmt.Sprintf("healthctl/observation/1/%s/%d", visit, revision))
}

// A write-only observer gets a receipt, never another person's entries.
func (s *Store) RecordMeasurement(ctx context.Context, owner, account int, visit string, clinician bool, v Observation) (int, error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	var previous int
	var person string
	if err = tx.QueryRowContext(ctx, `SELECT observation_revision,patient_id FROM visits WHERE owner_id=$1 AND id=$2 AND
 (($3 AND clinician_id=$4) OR (NOT $3 AND observer_id=$4)) FOR UPDATE`, owner, visit, clinician, account).Scan(&previous, &person); err != nil {
		return 0, err
	}
	var prior int
	var blob []byte
	err = tx.QueryRowContext(ctx, "SELECT revision,payload FROM visit_observations WHERE visit_id=$1 AND request_id=$2 AND author=$3", visit, v.RequestID, account).Scan(&prior, &blob)
	if err == nil {
		data, err := s.box.Open(nil, nil, blob, observationAAD(visit, prior))
		if err != nil {
			return 0, err
		}
		var old Observation
		if err = json.Unmarshal(data, &old); err != nil {
			return 0, err
		}
		if old.Kind != v.Kind || old.Value != v.Value || old.Unit != v.Unit || !old.Measured.Equal(v.Measured) || old.Context != v.Context || old.Replaces != v.Replaces {
			return 0, ErrConflict
		}
		return prior, nil
	}
	if err != sql.ErrNoRows {
		return 0, err
	}
	if previous != v.Revision || previous >= 200 {
		return 0, ErrConflict
	}
	if v.Replaces != 0 {
		if !clinician || v.Replaces < 1 || v.Replaces > previous {
			return 0, ErrConflict
		}
		// Only a current entry of the same kind can be corrected.
		rows, err := tx.QueryContext(ctx, "SELECT revision,payload FROM visit_observations WHERE visit_id=$1 AND revision>=$2 ORDER BY revision", visit, v.Replaces)
		if err != nil {
			return 0, err
		}
		all, err := s.readMeasurements(rows, visit)
		if err != nil {
			return 0, err
		}
		if len(all) == 0 || all[0].Revision != v.Replaces || all[0].Kind != v.Kind {
			return 0, ErrConflict
		}
		for _, m := range all {
			if m.Replaces == v.Replaces {
				return 0, ErrConflict
			}
		}
	}
	v.Revision++
	v.Recorded = time.Now().UTC()
	plain, err := json.Marshal(v)
	if err != nil {
		return 0, err
	}
	payload := s.box.Seal(nil, nil, plain, observationAAD(visit, v.Revision))
	if _, err = tx.ExecContext(ctx, "INSERT INTO visit_observations(visit_id,revision,request_id,author,payload) VALUES($1,$2,$3,$4,$5)", visit, v.Revision, v.RequestID, account, payload); err != nil {
		return 0, err
	}
	if _, err = tx.ExecContext(ctx, "UPDATE visits SET observation_revision=$1 WHERE id=$2", v.Revision, visit); err != nil {
		return 0, err
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO audit_events(owner_id,actor,event,patient_id) VALUES($1,$2,$3,$4)", owner, v.Author, fmt.Sprintf("observation_saved %s %d", visit, v.Revision), person); err != nil {
		return 0, err
	}
	return v.Revision, tx.Commit()
}
func (s *Store) readMeasurements(rows *sql.Rows, visit string) ([]Observation, error) {
	defer rows.Close()
	out := []Observation{}
	for rows.Next() {
		var revision int
		var blob []byte
		if err := rows.Scan(&revision, &blob); err != nil {
			return nil, err
		}
		plain, err := s.box.Open(nil, nil, blob, observationAAD(visit, revision))
		if err != nil {
			return nil, err
		}
		var v Observation
		if err = json.Unmarshal(plain, &v); err != nil || v.Revision != revision {
			return nil, fmt.Errorf("observation mismatch")
		}
		out = append(out, v)
	}
	return out, rows.Err()
}
func (s *Store) Measurements(ctx context.Context, owner, account int, visit string) ([]Observation, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT m.revision,m.payload FROM visit_observations m JOIN visits v ON m.visit_id=v.id WHERE v.owner_id=$1 AND v.id=$2 AND v.clinician_id=$3 ORDER BY revision`, owner, visit, account)
	if err != nil {
		return nil, err
	}
	return s.readMeasurements(rows, visit)
}
func rotateMeasurements(ctx context.Context, tx *sql.Tx, reseal func([]byte, []byte) ([]byte, error)) error {
	last, previous := "", 0
	for {
		var visit string
		var revision int
		var raw []byte
		err := tx.QueryRowContext(ctx, `SELECT visit_id,revision,payload FROM visit_observations WHERE (visit_id,revision)>($1,$2) ORDER BY visit_id,revision LIMIT 1 FOR UPDATE`, last, previous).Scan(&visit, &revision, &raw)
		if err == sql.ErrNoRows {
			return nil
		}
		if err != nil {
			return err
		}
		data, err := reseal(raw, observationAAD(visit, revision))
		if err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, "UPDATE visit_observations SET payload=$3 WHERE visit_id=$1 AND revision=$2", visit, revision, data); err != nil {
			return err
		}
		last, previous = visit, revision
	}
}
