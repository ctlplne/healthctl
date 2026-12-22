#!/bin/sh
# This profile assumes the compose-internal, single-host rehearsal network.
set -eu
umask 077
export PGPASSFILE=/tmp/standby.pass
printf 'db:5432:replication:healthctl_standby:%s\n' "$(cat /run/secrets/standby_password)" >"$PGPASSFILE"
if [ ! -f "$PGDATA/healthctl_replica_ready" ]; then
    test -z "$(ls -A "$PGDATA")" || { echo 'Incomplete replica. Preserve this volume and stage a fresh one.' >&2; exit 1; }
    chmod 0700 "$PGDATA"
    pg_basebackup --no-password --dbname="host=db port=5432 user=healthctl_standby passfile=$PGPASSFILE application_name=healthctl_rehearsal" \
        --pgdata="$PGDATA" --write-recovery-conf --wal-method=stream
    test -f "$PGDATA/standby.signal"
    touch "$PGDATA/healthctl_replica_ready"
fi
test "$(cat "$PGDATA/PG_VERSION")" = 16
exec postgres -D "$PGDATA" -c "listen_addresses=*"
