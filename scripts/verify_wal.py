"""Exercise WAL exhaustion and recovery on disposable, networkless memory volumes."""
import argparse
import base64
import os
import re
import secrets
import subprocess
import time

from check_hardening import PG_IMAGE
from site_tools import recovery_observation


# Run through a pre-staged Python reference image inside the isolated loopback.
# No journal, password, or cookie is passed back to the host.
CLIENT = """
import http.cookiejar, json, os, secrets, sys, urllib.request
client = urllib.request.build_opener(urllib.request.HTTPCookieProcessor(http.cookiejar.CookieJar()))
csrf = ''
def call(path, value=None):
    data = None if value is None else json.dumps(value).encode()
    req = urllib.request.Request('http://127.0.0.1:8080/api/' + path, data=data,
          headers={'Content-Type':'application/json','X-CSRF-Token':csrf})
    with client.open(req, timeout=12) as answer:
        assert answer.status == 200
        return json.load(answer)
first = sys.argv[1] == 'before'
account = dict(username='synthetic-wal', password=os.environ['TEST_LOGIN'])
csrf = call('setup' if first else 'login', account)['csrf']
before = 'Fictional walk before interruption'
later = 'Fictional walk after recovery'
assert [row['text'] for row in call('diary')] == ([] if first else [before])
expected = before if first else later
item = call('diary', dict(id=secrets.token_hex(16), onset='2025-01-13T07:05:00Z', text=expected))
assert item['text'] == expected
assert sorted(row['text'] for row in call('diary')) == sorted([before] if first else [before, later])
"""

# The database process can exit on a full WAL disk. Keep the disposable
# namespace and memory filesystems alive independently of that process.
INIT = """
umask 077
printf '%s\n' "$PGPASSWORD" > /tmp/password
initdb -D "$PGDATA" --waldir=/wal/segments --auth-local=peer --auth-host=scram-sha-256 --pwfile=/tmp/password >/dev/null
printf '%s\n' "listen_addresses='127.0.0.1'" "unix_socket_directories='/tmp'" "restart_after_crash=off" >> "$PGDATA/postgresql.conf"
"""
START = 'pg_ctl -w -t 45 -D "$PGDATA" -l /tmp/postgres.log start'
FAULT = """
test "$(readlink -f "$PGDATA/pg_wal")" = /wal/segments
grep -q ' /wal tmpfs ' /proc/mounts
test ! -e /wal/qa-reservation
# Ensure the only space reservation is on this small, private tmpfs.
blocks=$(df -kP /wal | awk 'NR==2 {print $2}')
test "$blocks" -le 98304
if dd if=/dev/zero of=/wal/qa-reservation bs=65536 count=1537 2>/tmp/dd-status; then exit 11; fi
grep -q 'No space left on device' /tmp/dd-status
for i in 1 2 3 4 5 6 7; do
    psql -X -v ON_ERROR_STOP=1 -h /tmp -d postgres -c "INSERT INTO qa_wal VALUES ($i)" -c 'SELECT pg_switch_wal()' >/dev/null 2>&1 || break
done
for i in $(seq 1 30); do
    if ! pg_ctl -D "$PGDATA" status >/dev/null; then break; fi
    sleep 1
done
grep -E 'PANIC:.*pg_wal.*No space left on device' /tmp/postgres.log >/dev/null
if pg_ctl -D "$PGDATA" status >/dev/null; then exit 12; fi
"""


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--image', required=True)
    parser.add_argument('--fixture', required=True)
    parser.add_argument('--objectives', type=int, nargs=2, metavar=('RTO_SECONDS','RPO_SECONDS'))
    args = parser.parse_args()
    if not __debug__ or (args.objectives and min(args.objectives) < 0):
        parser.error('Use Python assertions and nonnegative whole seconds')
    for role, name in (('hospital', args.image), ('fixture', args.fixture)):
        if not re.fullmatch('healthctl-1-qa:' + role + '-[a-z0-9-]+', name):
            parser.error('Use only staged synthetic images')
    env = {k:os.environ[k] for k in ('PATH','HOME','DOCKER_CONFIG','DOCKER_HOST','DOCKER_CONTEXT','TMPDIR') if k in os.environ}
    env.update(PGPASSWORD=secrets.token_urlsafe(32), TEST_LOGIN=secrets.token_urlsafe(32),
               CLINICAL_DATA_KEY=base64.b64encode(secrets.token_bytes(32)).decode())

    def docker(*cmd, data=None, check=True):
        return subprocess.run(['docker', *cmd], env=env, text=True, input=data, capture_output=True,
                              check=check, timeout=180)

    def image(tag):
        return docker('image','inspect','--format','{{.Id}}',tag).stdout.strip()

    db_image, app_image, client = map(image, (PG_IMAGE,args.image,args.fixture))
    name = 'healthctl-test-wal-' + secrets.token_hex(8)
    created = []
    def start(*cmd):
        ident = docker('run','--pull=never','--detach','--cap-drop=ALL','--read-only',
                       '--security-opt=no-new-privileges',*cmd).stdout.strip()
        if not re.fullmatch('[a-f0-9]{64}', ident):
            raise RuntimeError('Missing temporary container id')
        created.append(ident)
        return ident

    try:
        db = start('--name',name,'--network=none','--user=postgres','-e','PGPASSWORD',
                   '-e','PGDATA=/var/lib/postgresql/data/cluster',
                   '--tmpfs','/tmp:rw,size=16m,mode=1777',
                   '--tmpfs','/var/lib/postgresql/data:rw,size=384m,mode=1777',
                   '--tmpfs','/wal:rw,size=96m,mode=1777',
                   '--entrypoint','sleep',db_image,'900')
        assert docker('inspect','--format','{{.HostConfig.NetworkMode}}',db).stdout.strip() == 'none'
        def execute(script):
            docker('exec','-i',db,'sh','-eu',data=script)
        execute(INIT + START)
        namespace = 'container:' + db
        app = start('--name',name+'-app','--network',namespace,'--tmpfs','/tmp:rw,size=64m',
                    '-e','PGUSER=postgres','-e','PGDATABASE=postgres','-e','PGPASSWORD','-e','PGHOST=127.0.0.1',
                    '-e','PGSSLMODE=disable','-e','CLINICAL_DATA_KEY','-e','CLINICAL_LISTEN=127.0.0.1:8080',
                    '-e','HEALTHCTL_ROUTING_MODE=blocked',app_image)
        def ready():
            for _ in range(45):
                if docker('exec',app,'/app','healthcheck',check=False).returncode == 0:
                    return
                time.sleep(1)
            raise RuntimeError('The disposable server did not become ready')
        def exercise(phase):
            docker('run','--rm','-i','--pull=never','--network',namespace,'--read-only','--cap-drop=ALL',
                   '-e','TEST_LOGIN','--entrypoint','python',client,'-B','-',phase,data=CLIENT)

        ready()
        exercise('before')
        execute("psql -X -v ON_ERROR_STOP=1 -h /tmp -d postgres -c 'CREATE TABLE qa_wal (n integer)' -c CHECKPOINT")
        print('PASS isolated setup, acknowledged diary entry and checkpoint',flush=True)
        started = time.monotonic()
        execute(FAULT)
        assert docker('exec',app,'/app','healthcheck',check=False).returncode == 1
        docker('exec',app,'/app','livecheck')
        print('PASS PostgreSQL WAL exhausted, panic and shutdown observed, local liveness and readiness refusal',flush=True)
        execute('test -f /wal/qa-reservation && : > /wal/qa-reservation\n' + START)
        ready()
        exercise('after')
        result = recovery_observation('wal_recovery',time.monotonic()-started,0,0,*(args.objectives or [None,None]))
        print('PASS earlier entry intact, new write verified once', result, flush=True)
        if result['outcome'] == 'missed':
            raise SystemExit('Declared WAL recovery objective missed')
    finally:
        if created:
            docker('rm','-f','-v',*reversed(created))


if __name__ == '__main__':
    main()
