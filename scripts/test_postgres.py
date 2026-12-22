"""Run selected integration tests in an ephemeral loopback-only database."""
import os
import secrets
import subprocess
import sys
import time
from pathlib import Path
from check_hardening import PG_IMAGE

def run(*args, **opts):
    return subprocess.run(args, check=True, **opts)

def main():
    root = Path(__file__).resolve().parents[1]
    os.chdir(root)
    password = secrets.token_urlsafe(32)
    env = {key: os.environ[key] for key in ('PATH','HOME','TMPDIR','GOCACHE','GOPROXY') if key in os.environ}
    env.update(PGUSER='postgres', PGDATABASE='postgres', PGSSLMODE='disable',
               PGHOST='127.0.0.1', PGPASSWORD=password, CLINICAL_TEST_POSTGRES='1')
    container = run('docker','run','--pull=never','--rm','-d','-e','POSTGRES_PASSWORD',
                    '-p','127.0.0.1::5432',PG_IMAGE,env=dict(env,POSTGRES_PASSWORD=password),
                    capture_output=True,text=True).stdout.strip()
    try:
        env['PGPORT'] = run('docker','port',container,'5432/tcp',capture_output=True,text=True).stdout.strip().split(':')[-1]
        for _ in range(60):
            if subprocess.run(['docker','exec',container,'pg_isready','-h','127.0.0.1','-U','postgres'],capture_output=True).returncode == 0:
                break
            time.sleep(1)
        else:
            raise SystemExit('Disposable PostgreSQL did not start')
        pattern = sys.argv[1] if len(sys.argv)>1 else 'Postgres|^TestObservationPhotoLifecycle$'
        run('go','test','-race','-count=1','-timeout=900s','-v','-run',pattern,'./internal/server',env=env)
    finally:
        run('docker','stop',container,stdout=subprocess.DEVNULL)

if __name__ == '__main__':
    main()
