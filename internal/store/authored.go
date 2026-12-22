package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
)

func authoredAAD(id, encounter string, author, revision int) []byte {
	return []byte(fmt.Sprintf("healthctl/authored/1/%s/%s/%d/%d", id, encounter, author, revision))
}

// DocumentScope identifies the chart and the inputs actually reviewed.
// A change in any source invalidates the complete document.
type DocumentScope struct {
	Owner, Author, Revision, Measurements, Labs int
	Encounter, Actor                            string
	Directory                                   bool
}

// Lock the account before the visit, as in the recheck workflow. Keep the
// assignment, department and source revisions stable through the audit write.
func (d DocumentScope) lock(ctx context.Context, tx *sql.Tx) error {
	var ok bool
	if err := tx.QueryRowContext(ctx, `SELECT true FROM clinic_accounts
        WHERE id=$1 AND owner_id=$2 AND role='clinician' FOR SHARE`, d.Author, d.Owner).Scan(&ok); err != nil {
		return err
	}
	if d.Directory && d.Owner != 2 {
		if err := tx.QueryRowContext(ctx, "SELECT true FROM org_identities WHERE account=$1 AND active FOR SHARE", d.Author).Scan(&ok); err != nil {
			return err
		}
	}
	var rev, measured, labs int
	err := tx.QueryRowContext(ctx, `SELECT e.revision,v.observation_revision,v.lab_revision
        FROM encounters e JOIN visits v ON e.id=v.encounter_id
        JOIN patients p ON p.id=v.patient_id AND p.owner_id=v.owner_id
        WHERE v.owner_id=$1 AND e.owner_id=$1 AND v.clinician_id=$2 AND e.id=$3
        AND assignable_account($2,$4) AND account_department($2)=p.department
        FOR SHARE OF e,v,p`, d.Owner, d.Author, d.Encounter, d.Directory).Scan(&rev, &measured, &labs)
	if err != nil {
		return err
	}
	if rev != d.Revision || measured != d.Measurements || labs != d.Labs {
		return ErrConflict
	}
	return nil
}

// AuthorizeDocumentOutput is called only for an approved version from the
// assigned author's immutable documents. Repeat the source check at the
// decision point, even if the earlier read already found a current version.
func (s *Store) AuthorizeDocumentOutput(ctx context.Context, d DocumentScope, id, action string) error {
	if action != "copy" && action != "print" {
		return ErrConflict
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = d.lock(ctx, tx); err != nil {
		return err
	}
	var raw []byte
	err = tx.QueryRowContext(ctx, `SELECT payload FROM visit_documents d
      WHERE d.id=$1 AND d.encounter_id=$2 AND d.author=$3 AND d.revision=$4 AND NOT d.is_recheck
      AND NOT EXISTS(SELECT 1 FROM visit_documents newer WHERE newer.previous_id=d.id)
      FOR SHARE`, id, d.Encounter, d.Author, d.Revision).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrConflict
	}
	if err != nil {
		return err
	}
	b, err := s.box.Open(nil, nil, raw, authoredAAD(id, d.Encounter, d.Author, d.Revision))
	if err != nil {
		return err
	}
	var saved struct {
		ID                                         string
		Approved                                   bool
		Revision, MeasurementRevision, LabRevision int
	}
	if err = json.Unmarshal(b, &saved); err != nil {
		return err
	}
	if !saved.Approved || saved.ID != id || saved.Revision != d.Revision ||
		saved.MeasurementRevision != d.Measurements || saved.LabRevision != d.Labs {
		return ErrConflict
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO audit_events(owner_id,encounter_id,actor,event) VALUES($1,$2,$3,$4)", d.Owner, d.Encounter, d.Actor, "document_"+action+"_authorized "+id); err != nil {
		return err
	}
	return tx.Commit()
}

// AppendDocument writes one immutable version and its creation audit event.
func (s *Store) AppendDocument(ctx context.Context, d DocumentScope, id, previous, event string, plain []byte) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = d.lock(ctx, tx); err != nil {
		return err
	}
	data := s.box.Seal(nil, nil, plain, authoredAAD(id, d.Encounter, d.Author, d.Revision))
	result, err := tx.ExecContext(ctx, `INSERT INTO visit_documents(id,encounter_id,author,revision,payload,previous_id) VALUES($1,$2,$3,$4,$5,NULLIF($6,'')) ON CONFLICT DO NOTHING`, id, d.Encounter, d.Author, d.Revision, data, previous)
	if err != nil {
		return err
	}
	if n, _ := result.RowsAffected(); n != 1 {
		return ErrConflict
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO audit_events(owner_id,encounter_id,actor,event) VALUES($1,$2,$3,$4)", d.Owner, d.Encounter, d.Actor, event+" "+id); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) DocumentsBy(ctx context.Context, owner, author int, encounter string) ([][]byte, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT d.id,d.revision,d.payload FROM visit_documents d JOIN visits v ON v.encounter_id=d.encounter_id
 WHERE v.owner_id=$1 AND v.clinician_id=$2 AND d.author=$2 AND d.encounter_id=$3 AND NOT d.is_recheck ORDER BY d.created_at DESC,d.id`, owner, author, encounter)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var docs [][]byte
	for rows.Next() {
		var id string
		var revision int
		var raw []byte
		if err = rows.Scan(&id, &revision, &raw); err != nil {
			return nil, err
		}
		data, err := s.box.Open(nil, nil, raw, authoredAAD(id, encounter, author, revision))
		if err != nil {
			return nil, err
		}
		docs = append(docs, data)
	}
	return docs, rows.Err()
}

func rotateDocuments(ctx context.Context, tx *sql.Tx, reseal func([]byte, []byte) ([]byte, error)) error {
	last := ""
	for {
		var id, encounter string
		var rev, author int
		var raw []byte
		err := tx.QueryRowContext(ctx, `SELECT id,encounter_id,author,revision,payload FROM visit_documents WHERE id>$1 ORDER BY id LIMIT 1 FOR UPDATE`, last).Scan(&id, &encounter, &author, &rev, &raw)
		if err == sql.ErrNoRows {
			return nil
		}
		if err != nil {
			return err
		}
		data, err := reseal(raw, authoredAAD(id, encounter, author, rev))
		if err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, "UPDATE visit_documents SET payload=$1 WHERE id=$2", data, id); err != nil {
			return err
		}
		last = id
	}
}
