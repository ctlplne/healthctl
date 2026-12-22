package store

import (
	"context"
	"database/sql"
	"errors"
)

// CheckRollbackScope checks the isolated restore before an older program can
// serve it. Never use Open here: the staged schema belongs to the earlier app.
func CheckRollbackScope(ctx context.Context, dsn string, key []byte) error {
	if len(key) != 32 {
		return errors.New("invalid installation key")
	}
	kek, err := aead(key)
	if err != nil {
		return err
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		return err
	}
	defer db.Close()
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// A filtered view could silently omit another owner's records.
	if _, err = tx.ExecContext(ctx, "SET LOCAL row_security=off"); err != nil {
		return err
	}
	if _, err = pendingMigrations(ctx, tx); err != nil {
		return err
	}
	var sealed []byte
	var wrapped bool
	if err := tx.QueryRowContext(ctx, `SELECT verifier, to_regclass('data_key') IS NOT NULL FROM installation_key WHERE id=1`).Scan(&sealed, &wrapped); err != nil {
		return err
	}
	check, err := kek.Open(nil, nil, sealed, []byte("key-check"))
	if err != nil || string(check) != installationCheck {
		return errors.New("installation data key mismatch")
	}
	s := &Store{kek: kek, key: key}
	if wrapped {
		// Missing key rows cannot be created in this read-only transaction.
		if err = s.loadDataKey(ctx, tx, true); err != nil {
			return err
		}
	} else {
		// Before migration 011 the installation key protected records directly.
		s.box = kek
	}
	rows, err := tx.QueryContext(ctx, "SELECT owner_id,id,payload FROM encounters")
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var owner int
		var id string
		var payload []byte
		if err = rows.Scan(&owner, &id, &payload); err != nil {
			return err
		}
		e, err := s.decode(owner, id, payload)
		if err != nil {
			return err
		}
		if e.Scope.Children || e.Scope.Pregnancy {
			return errors.New("previous specialist permissions require forward recovery")
		}
	}
	return rows.Err()
}
