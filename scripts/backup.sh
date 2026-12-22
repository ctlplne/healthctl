#!/bin/sh
# Scheduled PostgreSQL snapshots. Runs by default with docker compose up.
set -eu
# The database password arrives as a Compose secret file.
if [ -n "${PGPASSWORD_FILE:-}" ] && [ -r "$PGPASSWORD_FILE" ] && [ -z "${PGPASSWORD:-}" ]; then PGPASSWORD=$(cat "$PGPASSWORD_FILE"); export PGPASSWORD; fi
umask 077
cd "${BACKUP_DIR:-/var/lib/postgresql/data}"
fail_config() { echo "backup: FAILED: $1" >&2; exit 2; }
BACKUP_KEEP_DAYS="${BACKUP_KEEP_DAYS:-30}"
case "${BACKUP_KEEP:-}" in ''|*[!0-9]*) fail_config "BACKUP_KEEP must be a whole number";; esac
case "$BACKUP_KEEP_DAYS" in ''|*[!0-9]*) fail_config "BACKUP_KEEP_DAYS must be a whole number";; esac
[ "$BACKUP_KEEP_DAYS" -ge 1 ] && [ "$BACKUP_KEEP_DAYS" -le 3650 ] || fail_config "BACKUP_KEEP_DAYS must be 1 to 3650"
case "${BACKUP_INTERVAL_HOURS:-}" in ''|*[!0-9]*) fail_config "BACKUP_INTERVAL_HOURS must be a whole number";; esac
[ "$BACKUP_KEEP" -ge 1 ] && [ "$BACKUP_KEEP" -le 365 ] || fail_config "BACKUP_KEEP must be 1 to 365"
[ "$BACKUP_INTERVAL_HOURS" -ge 1 ] && [ "$BACKUP_INTERVAL_HOURS" -le 8760 ] || fail_config "BACKUP_INTERVAL_HOURS must be 1 to 8760"
# Record the outcome where the app can show it. The values are fixed codes and
# times, never clinical content. A failure to record never stops a backup.
status() {
    kind=host
    case "${BACKUP_DESTINATION:-clinical_backups}" in /*) ;; *) kind=docker_volume;; esac
    # The app creates the status table on start, so retry briefly on a new install.
    for attempt in 1 2 3 4 5 6; do
        record "$1" "$kind" && return 0
        sleep 10
    done
    echo "backup: could not record backup status" >&2
}
record() {
    psql -q -v ON_ERROR_STOP=1 -v outcome="$1" -v kind="$2" >/dev/null 2>&1 <<'SQL'
INSERT INTO backup_status(id, last_attempt, last_success, last_error, destination_kind)
VALUES (1, now(), CASE WHEN :'outcome' = 'ok' THEN now() END, CASE WHEN :'outcome' = 'ok' THEN '' ELSE :'outcome' END, :'kind')
ON CONFLICT (id) DO UPDATE SET last_attempt = now(),
  last_success = CASE WHEN :'outcome' = 'ok' THEN now() ELSE backup_status.last_success END,
  last_error = CASE WHEN :'outcome' = 'ok' THEN '' ELSE :'outcome' END,
  destination_kind = :'kind';
SQL
}
suffix=dump
if [ "${BACKUP_KEY_REQUIRED:-0}" = 1 ] || [ -n "${BACKUP_KEY_FILE:-}" ]; then
    [ -r "${BACKUP_KEY_FILE:-}" ] || fail_config "supply a separate backup encryption key"
    command -v healthctl-archive >/dev/null || fail_config "stage the hospital backup image"
    # The hospital image uses Alpine ash. A failed upstream dump or
    # authentication step must also fail the downstream pipeline.
    set -o pipefail
    suffix=dump.sealed
fi
dump_database() {
    pg_dump -Fc --no-owner --no-acl --exclude-table-data=public.sessions --exclude-table-data=public.installation_access --exclude-table-data=public.org_login_attempts --exclude-table-data=public.brief_access --exclude-table-data=public.consultation_briefs --exclude-table-data=public.visit_answer_checks --exclude-table-data=public.chatgpt_vault
}
# A quiescent installation can hand a final archive to a second operator.
# Keep the source read-only and all earlier snapshots intact. The operator
# command authenticates and checks the entire stream before publication.
if [ "${1:-}" = sealed-export ]; then
    [ "$suffix" = dump.sealed ] || fail_config "final export requires a separate backup key"
    dump_database | healthctl-archive seal 3<"$BACKUP_KEY_FILE"
    exit 0
fi
snapshot() {
    if [ "$suffix" = dump.sealed ]; then
        dump_database | healthctl-archive seal 3<"$BACKUP_KEY_FILE" > "$tmp" &&
        healthctl-archive open 3<"$BACKUP_KEY_FILE" < "$tmp" | pg_restore --exit-on-error --file=/dev/null
    else
        dump_database > "$tmp" && pg_restore --exit-on-error --file=/dev/null < "$tmp"
    fi
}
# Never pass a directory listing or an arbitrary filename to the retention
# loop. Only the scheduler's own regular, UTC-named files are candidates.
rotate() (
    export LC_ALL=C
    for path in clinical-[0-9][0-9][0-9][0-9][0-9][0-9][0-9][0-9]T[0-9][0-9][0-9][0-9][0-9][0-9]Z."$suffix"; do
        if [ -f "$path" ] && [ ! -L "$path" ]; then printf '%s\n' "$path"; fi
    done | sort -r | awk -v keep="$BACKUP_KEEP" -v now="$stamp" '
        {
            t=substr($0,10,16)
            y=substr(t,1,4)+0; m=substr(t,5,2)+0; d=substr(t,7,2)+0
            leap=(y%4==0 && (y%100!=0 || y%400==0))
            days=(m==2 ? 28+leap : (m==4 || m==6 || m==9 || m==11 ? 30 : 31))
            if (t>now || y<1 || m<1 || m>12 || d<1 || d>days) next
            if (substr(t,10,2)+0>23 || substr(t,12,2)+0>59 || substr(t,14,2)+0>59) next
            if (++count>keep) print
        }
    ' | while IFS= read -r candidate; do
        if [ -f "$candidate" ] && [ ! -L "$candidate" ] &&
           [ -n "$(find "./$candidate" -type f -mtime "+$BACKUP_KEEP_DAYS" -print)" ]; then
            rm -f "./$candidate"
        fi
    done
)
while :; do
    stamp=$(date -u '+%Y%m%dT%H%M%SZ')
    tmp=
    trap 'if [ -n "$tmp" ]; then rm -f "$tmp"; fi' EXIT
    trap 'exit 1' HUP INT TERM
    # On a full target mktemp itself may fail. Preserve the old files and
    # last successful time, report this attempt, and retry on the next cycle.
    target="clinical-$stamp.$suffix"
    if tmp=$(mktemp .clinical-XXXXXX) && snapshot &&
       [ ! -e "$target" ] && [ ! -L "$target" ] &&
       ln "$tmp" "$target" && [ ! -L "$target" ] && [ "$target" -ef "$tmp" ]; then
        rm -f "$tmp"
        trap - EXIT HUP INT TERM
        # Retention by age: a snapshot is removed only when it is older than
        # BACKUP_KEEP_DAYS and not among the newest BACKUP_KEEP. Only files
        # created by this scheduler have this fixed name format.
        rotate
        echo "Backup completed $stamp"
        status ok
        rc=0
    else
        if [ -n "$tmp" ]; then rm -f "$tmp"; fi
        trap - EXIT HUP INT TERM
        echo "backup: FAILED at $stamp: could not write, verify or publish the snapshot; the previous snapshots are unchanged" >&2
        status dump_failed
        rc=1
    fi
    [ "${1:-}" != once ] || exit "$rc"
    sleep "$((BACKUP_INTERVAL_HOURS * 3600))"
done
