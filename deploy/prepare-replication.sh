#!/bin/sh
# Run once inside the disposable test primary. Use a separate restricted
# replication login, never the application account, for the WAL stream.
set -eu
test -s /run/secrets/standby_password
test -f "$PGDATA/PG_VERSION"
test ! -f "$PGDATA/standby.signal"
psql -X -U clinicalhistory -d clinicalhistory -v ON_ERROR_STOP=1 <<'SQL'
SET password_encryption='scram-sha-256';
DO $body$
DECLARE secret text := btrim(pg_read_file('/run/secrets/standby_password'), E'\r\n');
BEGIN
 IF secret !~ '^[a-zA-Z0-9_-]{40,80}$' THEN
  RAISE EXCEPTION 'invalid standby secret';
 END IF;
 IF pg_is_in_recovery() OR EXISTS(SELECT 1 FROM pg_roles WHERE rolname='healthctl_standby') THEN
  RAISE EXCEPTION 'use a new isolated primary';
 END IF;
 EXECUTE format('CREATE ROLE healthctl_standby LOGIN REPLICATION CONNECTION LIMIT 2 PASSWORD %L',secret);
END $body$;
SQL
printf '\nhost replication healthctl_standby samenet scram-sha-256\n' >> "$PGDATA/pg_hba.conf"
pg_ctl -D "$PGDATA" reload
