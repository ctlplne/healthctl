package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"
)

// Household is a record namespace. The only credential holder is the
// installation owner. Label, relationship and authorization are encrypted.
type Household struct {
	ID           int       `json:"id"`
	Label        string    `json:"label"`
	Carer        string    `json:"carer"`
	Relationship string    `json:"relationship"`
	AuthorizedAt time.Time `json:"authorizedAt"`
	Notice       string    `json:"notice"`
}

func (p Household) Reporter() string { return p.Carer + " (" + p.Relationship + ")" }
func householdAAD(id int) []byte     { return []byte(fmt.Sprintf("healthctl/profile/%d/1", id)) }
func (s *Store) CreateHousehold(ctx context.Context, p Household) (int, error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	if err = tx.QueryRowContext(ctx, "SELECT nextval('household_ids')").Scan(&p.ID); err != nil {
		return 0, err
	}
	p.AuthorizedAt = time.Now().UTC()
	p.Notice = "household-authority-1"
	raw, err := json.Marshal(p)
	if err != nil {
		return 0, err
	}
	sealed := s.box.Seal(nil, nil, raw, householdAAD(p.ID))
	if _, err = tx.ExecContext(ctx, "INSERT INTO owners(id,username,password_hash,profile_payload) VALUES($1,gen_random_uuid()::text,'',$2)", p.ID, sealed); err != nil {
		return 0, err
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO audit_events(owner_id,event) VALUES(1,$1)", fmt.Sprintf("profile_authorized %d", p.ID)); err != nil {
		return 0, err
	}
	return p.ID, tx.Commit()
}
func (s *Store) Households(ctx context.Context, id int) ([]Household, error) {
	rows, err := s.DB.QueryContext(ctx, "SELECT id,profile_payload FROM owners WHERE id>=3 AND ($1=0 OR id=$1) ORDER BY id", id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Household{}
	for rows.Next() {
		var key int
		var payload []byte
		if err = rows.Scan(&key, &payload); err != nil {
			return nil, err
		}
		data, err := s.box.Open(nil, nil, payload, householdAAD(key))
		if err != nil {
			return nil, err
		}
		var p Household
		if err = json.Unmarshal(data, &p); err != nil || p.ID != key {
			return nil, fmt.Errorf("invalid encrypted profile")
		}
		out = append(out, p)
	}
	return out, rows.Err()
}
func (s *Store) Household(ctx context.Context, id int) (Household, error) {
	if id < 3 {
		return Household{}, sql.ErrNoRows
	}
	all, err := s.Households(ctx, id)
	if err != nil {
		return Household{}, err
	}
	if len(all) != 1 {
		return Household{}, sql.ErrNoRows
	}
	return all[0], nil
}
func rotateHouseholds(ctx context.Context, tx *sql.Tx, reseal func([]byte, []byte) ([]byte, error)) error {
	last := 2
	for {
		var raw []byte
		var id int
		err := tx.QueryRowContext(ctx, "SELECT id,profile_payload FROM owners WHERE id>$1 ORDER BY id LIMIT 1 FOR UPDATE", last).Scan(&id, &raw)
		if err == sql.ErrNoRows {
			return nil
		}
		if err != nil {
			return err
		}
		next, err := reseal(raw, householdAAD(id))
		if err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, "UPDATE owners SET profile_payload=$1 WHERE id=$2", next, id); err != nil {
			return err
		}
		last = id
	}
}
