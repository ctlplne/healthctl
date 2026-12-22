package server

import (
	"testing"

	"github.com/ctlplne/healthctl/internal/store"
)

func TestIncompatibleHistoryPostgres(t *testing.T) {
	ctx := t.Context()
	db, dsn, key := testStore(t)
	run := func(q string, args ...any) {
		t.Helper()
		if _, err := db.DB.ExecContext(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	check := func(want bool) {
		t.Helper()
		scanErr := store.CheckRollbackScope(ctx, dsn, key)
		current, openErr := store.Open(ctx, dsn, key)
		if current != nil {
			current.DB.Close()
		}
		if (openErr == nil) != want || (scanErr == nil) != want || !want && (openErr != store.ErrIncompatibleSchema || scanErr != store.ErrIncompatibleSchema) {
			t.Errorf("expected compatibility %t, startup %v, rollback %v", want, openErr, scanErr)
		}
	}
	check(true)
	run("INSERT INTO schema_migrations(name) VALUES ('migrations/999_future.sql')")
	check(false)
	run("DELETE FROM schema_migrations WHERE name='migrations/999_future.sql'")
	var twenty string
	if err := db.DB.QueryRowContext(ctx, "SELECT name FROM schema_migrations WHERE name LIKE 'migrations/020_%'").Scan(&twenty); err != nil {
		t.Fatal(err)
	}
	run("UPDATE schema_migrations SET name='migrations/020_unfamiliar.sql' WHERE name LIKE 'migrations/020_%'")
	check(false)
	var original string
	// Even a valid older change may not be skipped when later ones exist.
	if err := db.DB.QueryRowContext(ctx, "DELETE FROM schema_migrations WHERE name LIKE 'migrations/039_%' RETURNING name").Scan(&original); err != nil {
		t.Fatal(err)
	}
	run("UPDATE schema_migrations SET name=$1 WHERE name='migrations/020_unfamiliar.sql'", twenty)
	check(false)
	var missing bool
	if err := db.DB.QueryRowContext(ctx, "SELECT NOT EXISTS(SELECT 1 FROM schema_migrations WHERE name=$1)", original).Scan(&missing); err != nil || !missing {
		t.Fatal("startup repaired a recorded gap", err)
	}
	run("INSERT INTO schema_migrations(name) VALUES($1)", original)
	check(true)
}
