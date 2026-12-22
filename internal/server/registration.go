package server

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/ctlplne/healthctl/internal/store"
)

type registration struct {
	Department   string
	Name         string
	RecordNumber string
	BirthYear    int
	ABHA         string
}

func (s *Server) prepareRegistration(c signedIn, in registration) (store.Patient, error) {
	scope, err := s.registrationScope(c, in.Department)
	if err != nil {
		return store.Patient{}, err
	}
	p := store.Patient{Department: scope, ID: token(12), Name: strings.TrimSpace(in.Name), RecordNumber: strings.TrimSpace(in.RecordNumber), BirthYear: in.BirthYear}
	if p.Name == "" || len(p.Name) > 120 || len(p.RecordNumber) > 60 || strings.ContainsAny(p.Name+p.RecordNumber, "\n\r") {
		return store.Patient{}, bad("Enter the person's name (up to 120 characters) and, if you use one, a record number.")
	}
	if p.BirthYear != 0 && (p.BirthYear < 1900 || p.BirthYear > time.Now().Year()) {
		return store.Patient{}, bad("Enter a year of birth, or leave it empty.")
	}
	var ok bool
	if p.ABHA, ok = normalizeABHA(in.ABHA); !ok {
		return store.Patient{}, bad("Enter a 14-digit ABHA number or an ABHA address such as name@abdm, or leave it empty.")
	}
	return p, nil
}

type visitRequest struct {
	PatientID    string
	Day          string
	Clinician    int `json:"clinicianId"`
	RequestID    string
	Registration *registration
}

var receiptConflict = problem{409, "This submission was already used. Check the original day and assignment before starting another visit."}

// Reserve the submission before inserting anything. The deferred reference
// ties the receipt to this transaction's new visit. A concurrent exact retry
// waits for the first writer and can acknowledge that visit only. Never
// regenerate a link, revoke the original link or restore a deleted visit.
func (s *Server) reserveVisit(ctx context.Context, tx *sql.Tx, c signedIn, in visitRequest, p store.Patient, visit string) (object, error) {
	// Earlier clients supplied only the existing record ID.
	if in.RequestID == "" {
		return nil, nil
	}
	id := sha256.Sum256([]byte(in.RequestID))
	// No free text, health information or link material in either fingerprint.
	action := sha256.Sum256([]byte(fmt.Sprintf("%s/%s/%d/%t", in.RequestID, c.actor(), in.Clinician, in.Registration != nil)))
	res, err := tx.ExecContext(ctx, `INSERT INTO visit_receipts(owner_id,request_hash,action_hash,visit_id)
 VALUES($1,$2,$3,$4) ON CONFLICT(owner_id,request_hash) DO NOTHING`, c.Owner, id[:], action[:], visit)
	if err != nil {
		return nil, err
	}
	n, err := res.RowsAffected()
	if err != nil || n == 1 {
		return nil, err
	}
	var person, original string
	err = tx.QueryRowContext(ctx, `SELECT v.patient_id,v.id FROM visit_receipts r
 JOIN visits v ON v.id=r.visit_id AND v.owner_id=r.owner_id
 WHERE r.owner_id=$1 AND r.request_hash=$2 AND r.action_hash=$3 AND v.visit_day=$4`, c.Owner, id[:], action[:], in.Day).Scan(&person, &original)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, receiptConflict
	}
	if err != nil {
		return nil, err
	}
	scope, err := visitScope(ctx, tx, c, person, "")
	if err != nil {
		return nil, err
	}
	if !s.currentDepartment(c, scope) {
		return nil, receiptConflict
	}
	// Match the registration-before-visit lock order used for deletion and
	// reassignment. Recheck the visit after obtaining the registration lock.
	var accessible bool
	err = tx.QueryRowContext(ctx, `SELECT true FROM visits WHERE owner_id=$1 AND patient_id=$2 AND id=$3
 AND visit_day=$4 AND ($5 OR clinician_id=$6) FOR SHARE`, c.Owner, person, original, in.Day, c.Role != roleClinician, c.Account).Scan(&accessible)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, receiptConflict
	}
	if err != nil {
		return nil, err
	}
	if in.Registration != nil {
		existing, err := s.Store.ReadRegistration(ctx, tx, c.Owner, person)
		if err != nil {
			return nil, err
		}
		p.ID = person
		if existing != p {
			return nil, receiptConflict
		}
	} else if person != in.PatientID {
		return nil, receiptConflict
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO audit_events(owner_id,actor,event,patient_id) VALUES($1,$2,$3,$4)", c.Owner, c.actor(), "access visit_receipt "+original, person); err != nil {
		return nil, err
	}
	return object{"alreadyCreated": true, "visitId": original, "patientId": person, "day": in.Day}, nil
}

func recordVisitLink(ctx context.Context, tx *sql.Tx, c signedIn, id string) error {
	result, err := tx.ExecContext(ctx, `INSERT INTO audit_events(owner_id,actor,event,patient_id,encounter_id)
 SELECT owner_id,$1,$2,patient_id,encounter_id FROM visits WHERE id=$3 AND owner_id=$4`, c.actor(), "visit_link_issued "+id, id, c.Owner)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err == nil && n != 1 {
		return store.ErrConflict
	}
	return err
}
