package store

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"sort"
	"strconv"
	"strings"
	"time"
)

// One clinician's local instruction on one confirmed visit. Never added
// to the patient's account, used as a finding or dispatched as a reminder.
type Recheck struct {
	ID           string    `json:"id"`
	Encounter    string    `json:"encounter"`
	Previous     string    `json:"previous,omitempty"`
	Revision     int       `json:"revision"`
	History      int       `json:"history"`
	Measurements int       `json:"measurements"`
	Labs         int       `json:"labs"`
	Actor        string    `json:"actor"`
	Recorded     time.Time `json:"recorded"`
	Simulation   bool      `json:"simulation"`
	Task         string    `json:"task"`
	Due          string    `json:"due"`
	Status       string    `json:"status"`
	On           string    `json:"on,omitempty"`
	Recipient    int       `json:"recipient,omitempty"`
	AcceptedFrom string    `json:"acceptedFrom,omitempty"`
	Replacement  string    `json:"replacement,omitempty"`
}
type RecheckView struct {
	Recheck
	Patient  string `json:"patient"`
	Visit    string `json:"visit"`
	Outdated bool   `json:"outdated"`
	Handoff  bool   `json:"handoff,omitempty"`
	Ended    bool   `json:"ended,omitempty"`
}

func (s *Store) openRecheck(id, encounter string, author, revision int, raw []byte) (Recheck, error) {
	var r Recheck
	b, err := s.box.Open(nil, nil, raw, authoredAAD(id, encounter, author, revision))
	if err != nil {
		return r, err
	}
	if json.Unmarshal(b, &r) != nil || r.Encounter != encounter || r.ID != id || r.Revision != revision || r.Task == "" || r.Due == "" {
		return Recheck{}, ErrConflict
	}
	return r, nil
}

// RecheckSaved verifies the original encrypted record in the same snapshot
// as the authorized current queue. A previous instruction can have a newer
// outcome, including a private one. Never disclose it as part of the receipt.
func (s *Store) RecheckSaved(ctx context.Context, tx *sql.Tx, author int, encounter, id string) (bool, error) {
	var revision int
	var raw []byte
	err := tx.QueryRowContext(ctx, `SELECT revision,payload FROM visit_documents
	  WHERE is_recheck AND author=$1 AND encounter_id=$2 AND id=$3`, author, encounter, id).Scan(&revision, &raw)
	if err == sql.ErrNoRows {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	_, err = s.openRecheck(id, encounter, author, revision, raw)
	return err == nil, err
}

// Current and outdated instructions are kept distinct. The queue includes
// changed visits so a correction cannot silently drop a follow-up obligation.
func (s *Store) Rechecks(ctx context.Context, tx *sql.Tx, owner, author int, encounter string) ([]RecheckView, error) {
	rows, err := tx.QueryContext(ctx, `SELECT d.id,d.encounter_id,d.revision,d.payload,v.id,p.id,p.payload,
 e.revision,v.observation_revision,v.lab_revision,d.author,COALESCE(d.recheck_recipient,0)
 FROM visit_documents d JOIN encounters e ON d.encounter_id=e.id
 JOIN visits v ON v.encounter_id=d.encounter_id JOIN patients p ON p.id=v.patient_id
 WHERE d.is_recheck AND e.owner_id=$1 AND v.owner_id=$1 AND p.owner_id=$1 AND (d.author=$2 OR d.recheck_recipient=$2)
 AND p.department=account_department($2) AND v.clinician_id=$2 AND ($3='' OR e.id=$3)
 AND NOT EXISTS(SELECT 1 FROM visit_documents later WHERE later.previous_id=d.id)
 AND ($3<>'' OR d.previous_id IS NULL)`, owner, author, encounter)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []RecheckView{}
	for rows.Next() {
		var id, eid, visit, person string
		var rev, actual, obs, labs, creator, recipient int
		var raw, patient []byte
		if err = rows.Scan(&id, &eid, &rev, &raw, &visit, &person, &patient, &actual, &obs, &labs, &creator, &recipient); err != nil {
			return nil, err
		}
		task, err := s.openRecheck(id, eid, creator, rev, raw)
		if err != nil {
			return nil, err
		}
		p, err := s.openPatient(owner, person, patient)
		if err != nil {
			return nil, err
		}
		if creator != author && (task.Recipient != author || task.Status != "scheduled" || task.Previous != "") {
			return nil, ErrConflict
		}
		out = append(out, RecheckView{Recheck: task, Patient: p.Name, Visit: visit,
			Outdated: rev != actual || obs != task.Measurements || labs != task.Labs,
			Handoff:  creator != author, Ended: task.Recipient != 0 && task.Recipient != recipient})
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Due == out[j].Due {
			return out[i].ID < out[j].ID
		}
		return out[i].Due < out[j].Due
	})
	return out, nil
}

func (s *Store) SaveRecheck(ctx context.Context, owner, author int, r Recheck, directory, accept bool, expectedRecipient *int) error {
	if (r.Status == "replace") != (expectedRecipient != nil) {
		return ErrConflict
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// Serialize nomination with directory suspension and account removal.
	// Lock before reading scope or taking the visit lock. A suspension after
	// commit clears the nomination even if the identity is later reinstated.
	for _, id := range []int{author, r.Recipient} {
		if id == 0 {
			continue
		}
		if r.Recipient == author {
			return ErrConflict
		}
		var valid bool
		if err = tx.QueryRowContext(ctx, `SELECT true FROM clinic_accounts
		 WHERE id=$1 AND owner_id=$2 AND role='clinician' FOR SHARE`, id, owner).Scan(&valid); err != nil {
			return err
		}
		if directory && owner != 2 {
			if err = tx.QueryRowContext(ctx, "SELECT true FROM org_identities WHERE account=$1 AND active FOR SHARE", id).Scan(&valid); err != nil {
				return err
			}
		}
	}
	var raw []byte
	var rev, obs, labs int
	if err = tx.QueryRowContext(ctx, `SELECT e.payload,e.revision,v.observation_revision,v.lab_revision FROM encounters e
 JOIN visits v ON e.id=v.encounter_id JOIN patients p ON v.patient_id=p.id AND p.owner_id=v.owner_id
 WHERE e.owner_id=$1 AND v.owner_id=$1 AND v.clinician_id=$2 AND e.id=$3
 AND assignable_account($2,$4) AND account_department($2)=p.department
 AND ($5=0 OR (assignable_account($5,$4) AND account_department($5)=p.department))
 FOR UPDATE OF e,v FOR SHARE OF p`, owner, author, r.Encounter, directory, r.Recipient).Scan(&raw, &rev, &obs, &labs); err != nil {
		return err
	}
	if rev != r.Revision || r.Measurements != obs || r.Labs != labs {
		return ErrConflict
	}
	e, err := s.decode(owner, r.Encounter, raw)
	if err != nil {
		return err
	}
	r.History = e.HistoryRevision
	r.Simulation = e.Demo
	r.Recorded = time.Now().UTC()
	event := "recheck_scheduled"
	if r.Status == "replace" {
		// An offer grants no delegation rights. Only the assigned author
		// can close and reissue it. The old offer may already have ended.
		if accept || r.Previous == "" || r.Task != "" || r.Due != "" || r.On != "" ||
			r.Recipient == *expectedRecipient || r.History == 0 || e.ConfirmedRevision != r.History {
			return ErrConflict
		}
		var original, current int
		var data []byte
		if err = tx.QueryRowContext(ctx, `SELECT revision, payload, COALESCE(recheck_recipient,0)
		 FROM visit_documents WHERE id=$1 AND author=$2 AND encounter_id=$3
		 AND is_recheck AND previous_id IS NULL FOR UPDATE`, r.Previous, author, r.Encounter).Scan(&original, &data, &current); err != nil {
			return err
		}
		prior, err := s.openRecheck(r.Previous, r.Encounter, author, original, data)
		if err != nil {
			return err
		}
		if prior.Status != "scheduled" || prior.Previous != "" || original != rev || prior.History != r.History ||
			prior.Measurements != obs || prior.Labs != labs || current != *expectedRecipient ||
			(current != 0 && prior.Recipient != current) {
			return ErrConflict
		}
		// The unique successor constraint serializes this with completion,
		// cancellation and other replacements. A later failure rolls back
		// this closure and the audit entry too. Only the author can read
		// the link, so a recipient sees no prior handoff metadata.
		r.Task, r.Due = prior.Task, prior.Due
		closed := r
		closed.ID, closed.Status, closed.Recipient = rand.Text(), "replaced", 0
		closed.On, closed.Replacement = r.Recorded.Format(time.DateOnly), r.ID
		if err := s.insertRecheck(ctx, tx, owner, author, closed, "recheck_replaced"); err != nil {
			return err
		}
		r.Previous, r.Status = "", "scheduled"
		event = "recheck_reissued"
	}
	if r.Status == "scheduled" {
		if accept || r.Previous != "" || r.On != "" || r.History == 0 || e.ConfirmedRevision != r.History {
			return ErrConflict
		}
		open, err := tx.QueryContext(ctx, `SELECT d.id,d.revision,d.payload,d.author FROM visit_documents d WHERE d.is_recheck AND (d.author=$1 OR d.recheck_recipient=$1)
 AND d.encounter_id=$2 AND d.previous_id IS NULL AND NOT EXISTS(SELECT 1 FROM visit_documents later WHERE later.previous_id=d.id)`, author, r.Encounter)
		if err != nil {
			return err
		}
		defer open.Close()
		for open.Next() {
			var id string
			var original, creator int
			var data []byte
			if err = open.Scan(&id, &original, &data, &creator); err != nil {
				return err
			}
			prior, err := s.openRecheck(id, r.Encounter, creator, original, data)
			if err != nil {
				return err
			}
			if creator != author && prior.Recipient != author {
				return ErrConflict
			}
			if strings.EqualFold(r.Task, prior.Task) && r.Due == prior.Due {
				return ErrConflict
			}
		}
		if err = open.Err(); err != nil {
			return err
		}
	} else {
		if (r.Status != "completed" && r.Status != "cancelled") || r.Previous == "" || r.Recipient != 0 {
			return ErrConflict
		}
		var original, creator int
		var data []byte
		if err = tx.QueryRowContext(ctx, `SELECT revision,payload,author FROM visit_documents WHERE id=$1 AND (author=$2 OR recheck_recipient=$2) AND encounter_id=$3
 AND is_recheck AND previous_id IS NULL FOR UPDATE`, r.Previous, author, r.Encounter).Scan(&original, &data, &creator); err != nil {
			return err
		}
		prior, err := s.openRecheck(r.Previous, r.Encounter, creator, original, data)
		if err != nil {
			return err
		}
		if accept != (creator != author) || prior.Status != "scheduled" || (creator != author && prior.Recipient != author) {
			return ErrConflict
		}
		if creator != author {
			r.AcceptedFrom = prior.Actor
		}
		if r.Status == "completed" && (original != rev || prior.Measurements != obs || prior.Labs != labs || e.ConfirmedRevision != r.History) {
			return ErrConflict
		}
		r.Task, r.Due = prior.Task, prior.Due
		event = "recheck_" + r.Status
	}
	if err := s.insertRecheck(ctx, tx, owner, author, r, event); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) insertRecheck(ctx context.Context, tx *sql.Tx, owner, author int, r Recheck, event string) error {
	b, err := json.Marshal(r)
	if err != nil {
		return err
	}
	sealed := s.box.Seal(nil, nil, b, authoredAAD(r.ID, r.Encounter, author, r.Revision))
	var saved string
	err = tx.QueryRowContext(ctx, `INSERT INTO visit_documents(id,encounter_id,author,revision,payload,previous_id,is_recheck,recheck_recipient)
 VALUES($1,$2,$3,$4,$5,NULLIF($6,''),true,NULLIF($7,0)) ON CONFLICT DO NOTHING RETURNING id`, r.ID, r.Encounter, author, r.Revision, sealed, r.Previous, r.Recipient).Scan(&saved)
	if err == sql.ErrNoRows {
		return ErrConflict
	}
	if err != nil {
		return err
	}
	if r.Recipient != 0 {
		event += " recipient:" + strconv.Itoa(r.Recipient)
	}
	if r.AcceptedFrom != "" {
		event += " accepted_from:" + r.AcceptedFrom
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO audit_events(owner_id,encounter_id,actor,event) VALUES($1,$2,$3,$4)", owner, r.Encounter, r.Actor, event+" "+r.ID); err != nil {
		return err
	}
	return nil
}
