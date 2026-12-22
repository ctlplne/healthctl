package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"reflect"
	"time"

	"github.com/ctlplne/healthctl/internal/clinical"
)

type Calculation struct {
	Data     clinical.ArithmeticResult `json:"data"`
	At       time.Time                 `json:"at"`
	Actor    string                    `json:"actor"`
	Outdated bool                      `json:"outdated"`
}

func arithmeticAAD(id, actor, request string) []byte {
	return []byte("healthctl/arithmetic/1/" + id + "/" + actor + "/" + request)
}

func (s *Store) Arithmetic(ctx context.Context, owner, clinician, revision int, id, actor, request string, result *clinical.ArithmeticResult) ([]Calculation, error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	var actual int
	err = tx.QueryRowContext(ctx, "SELECT revision FROM encounters WHERE id=$1 AND owner_id=$2 FOR UPDATE", id, owner).Scan(&actual)
	if err != nil {
		return nil, err
	}
	if actual != revision {
		return nil, ErrConflict
	}
	var obs int
	if clinician > 0 {
		if err = tx.QueryRowContext(ctx, `SELECT observation_revision FROM visits WHERE owner_id=$1 AND encounter_id=$2 AND clinician_id=$3 FOR SHARE`, owner, id, clinician).Scan(&obs); err != nil {
			return nil, err
		}
	} else {
		var clinic bool
		if err = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM visits WHERE encounter_id=$1)", id).Scan(&clinic); err != nil || clinic {
			return nil, sql.ErrNoRows
		}
	}
	if result != nil {
		if result.Observations != obs {
			return nil, ErrConflict
		}
		b, err := json.Marshal(result)
		if err != nil {
			return nil, err
		}
		raw := s.box.Seal(nil, nil, b, arithmeticAAD(id, actor, request))
		saved, err := tx.ExecContext(ctx, `INSERT INTO calculation_history(encounter_id,actor,request_id,input_revision,observation_revision,payload) VALUES($1,$2,$3,$4,$5,$6) ON CONFLICT DO NOTHING`, id, actor, request, result.History, obs, raw)
		if err != nil {
			return nil, err
		}
		n, err := saved.RowsAffected()
		if err != nil {
			return nil, err
		}
		event := "arithmetic_exercise"
		if n == 0 {
			// The original result stays immutable. The equality check
			// below rolls back this read if the receipt was repurposed.
			event = "access arithmetic_replay"
		}
		if _, err = tx.ExecContext(ctx, `INSERT INTO audit_events(owner_id,encounter_id,actor,event) VALUES($1,$2,$3,$4)`, owner, id, actor, event); err != nil {
			return nil, err
		}
	}
	rows, err := tx.QueryContext(ctx, `SELECT request_id,created_at,payload FROM calculation_history WHERE encounter_id=$1 AND actor=$2 ORDER BY id DESC LIMIT 101`, id, actor)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Calculation{}
	for rows.Next() {
		var item Calculation
		var key string
		var raw []byte
		if err = rows.Scan(&key, &item.At, &raw); err != nil {
			return nil, err
		}
		data, err := s.box.Open(nil, nil, raw, arithmeticAAD(id, actor, key))
		if err != nil {
			return nil, err
		}
		if err = json.Unmarshal(data, &item.Data); err != nil {
			return nil, err
		}
		if result != nil && key == request && !reflect.DeepEqual(item.Data, *result) {
			return nil, ErrConflict
		}
		item.Actor = actor
		item.Outdated = item.Data.Observations != obs
		out = append(out, item)
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	if len(out) > 100 {
		return nil, ErrConflict
	}
	return out, tx.Commit()
}
func rotateCalculations(ctx context.Context, tx *sql.Tx, reseal func([]byte, []byte) ([]byte, error)) error {
	var last int64
	for {
		var id int64
		var encounter, actor, request string
		var raw []byte
		err := tx.QueryRowContext(ctx, `SELECT id,encounter_id,actor,request_id,payload FROM calculation_history WHERE id>$1 ORDER BY id LIMIT 1 FOR UPDATE`, last).Scan(&id, &encounter, &actor, &request, &raw)
		if err == sql.ErrNoRows {
			return nil
		}
		if err != nil {
			return err
		}
		data, err := reseal(raw, arithmeticAAD(encounter, actor, request))
		if err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, "UPDATE calculation_history SET payload=$1 WHERE id=$2", data, id); err != nil {
			return fmt.Errorf("rotate calculation: %w", err)
		}
		last = id
	}
}
