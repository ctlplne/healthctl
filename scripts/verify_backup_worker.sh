#!/bin/sh
# Run a local QA image with just an isolated temporary PostgreSQL database.
# No host filesystem mounts, remote pulls, ports, models or installation files.
set -eu
if [ "$#" != 1 ] || ! printf '%s' "$1" | grep -Eq '^healthctl-1-qa:hospital-backup(-[a-z0-9][a-z0-9.-]{0,75})?$'; then
    echo "Supply a staged healthctl-1-qa hospital backup image." >&2
    exit 2
fi
docker run -i --rm --pull never --network none --read-only --cap-drop ALL \
    --security-opt no-new-privileges --tmpfs /tmp:rw,mode=1777,size=512m \
    --entrypoint /bin/sh "$1" -s <<'CHECK'
set -eu
set -o pipefail
umask 077
cd /tmp
export PGHOST=/tmp PGDATABASE=postgres BACKUP_KEEP=2 BACKUP_KEEP_DAYS=7 BACKUP_INTERVAL_HOURS=24
initdb -D /tmp/testdb --auth-local=trust --auth-host=reject >/dev/null
pg_ctl -D /tmp/testdb -l /tmp/start.log -o "-k /tmp -c listen_addresses=''" -w start
trap 'pg_ctl -D /tmp/testdb -m fast -w stop' EXIT
psql -q -v ON_ERROR_STOP=1 <<'SQL'
CREATE TABLE backup_status (
 id smallint primary key, last_attempt timestamptz, last_success timestamptz,
 last_error text, destination_kind text);
CREATE TABLE fictional (id int PRIMARY KEY, content text);
INSERT INTO fictional SELECT n, repeat('sample-', 100) || n FROM generate_series(1, 250) AS n;
SQL
# Only this temporary key is used for the fictional sealed copy.
head -c 36 /dev/urandom | base64 >/tmp/key
for mode in plain sealed; do
    export BACKUP_DIR=/tmp/$mode
    mkdir "$BACKUP_DIR"
    cd "$BACKUP_DIR"
    suffix=dump
    if [ "$mode" = sealed ]; then
        suffix=dump.sealed
        export BACKUP_KEY_REQUIRED=1 BACKUP_KEY_FILE=/tmp/key
    fi
    oldest=clinical-20010101T000000Z.$suffix
    keep=clinical-20040229T120000Z.$suffix
    invalid=clinical-20050229T000000Z.$suffix
    for file in "$oldest" "$keep" "$invalid"; do
        echo fixture >"$file"
        touch -t 200601010000 "$file"
    done
    mkdir "clinical-20070101T000000Z.$suffix"
    ln -s "$keep" "clinical-20080101T000000Z.$suffix"
    sh /opt/backup.sh once
    [ ! -e "$oldest" ] && [ -f "$keep" ] && [ -f "$invalid" ] || exit 3
    [ -d "clinical-20070101T000000Z.$suffix" ]
    [ -L "clinical-20080101T000000Z.$suffix" ]
    [ "$(psql -Atc "SELECT last_error='' AND last_success IS NOT NULL FROM backup_status WHERE id=1")" = t ]
    set -- clinical-20[2-9]*."$suffix"
    [ "$#" = 1 ] && [ -s "$1" ] || exit 4
    createdb "restored_$mode"
    if [ "$mode" = sealed ]; then
        healthctl-archive open 3</tmp/key < "$1" | pg_restore --exit-on-error --dbname="restored_$mode"
    else
        pg_restore --exit-on-error --dbname="restored_$mode" "$1"
    fi
    [ "$(psql -At "restored_$mode" -c "SELECT count(*) FROM fictional WHERE content=repeat('sample-',100)||id")" = 250 ]
    echo "PASS $mode archive readback, count and age rotation, preserved unrelated paths and 250 restored rows"
done
CHECK
