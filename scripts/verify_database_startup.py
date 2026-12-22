"""Exercise actual Compose readiness commands while the temporary bootstrap server is alive."""
import json
from pathlib import Path
import re
import secrets
import subprocess
import time

from check_hardening import PG_IMAGE

ROOT = Path(__file__).resolve().parents[1]
# A test-only init script holds the socket-only server until the host has
# checked readiness. Even a lost host process releases this barrier.
ENTRY = """cat >/docker-entrypoint-initdb.d/test-startup.sh <<'SH'
touch /tmp/initializing
for i in $(seq 1 90); do
    if test -f /tmp/finish; then break; fi
    sleep 1
done
SH
exec docker-entrypoint.sh postgres"""


def readiness(file):
    text = (ROOT / file).read_text()
    check = re.search(r"^      test: (\[.*pg_isready.*\])$", text, re.M)
    if not check or PG_IMAGE not in text:
        raise ValueError("Check the pinned database and health command in " + file)
    mode, *args = json.loads(check.group(1))
    if mode == "CMD-SHELL" and len(args) == 1:
        return ["sh", "-ec", *args]
    if mode == "CMD":
        return args
    raise ValueError("Unsupported health command in " + file)


def main():
    probes = {file: readiness(file) for file in ("compose.yaml", "deploy/hospital.compose.yaml",
                                                "deploy/hospital-standby.compose.yaml")}
    name = "healthctl-startup-" + secrets.token_hex(8)
    subprocess.run(["docker", "run", "-d", "--rm", "--name", name, "--pull=never", "--network", "none",
                    "--tmpfs", "/var/lib/postgresql/data:rw,size=256m", "-e", "POSTGRES_DB=clinicalhistory",
                    "-e", "POSTGRES_USER=clinicalhistory", "-e", "POSTGRES_PASSWORD=" + secrets.token_hex(24),
                    "--entrypoint", "/bin/sh", PG_IMAGE, "-ec", ENTRY], stdout=subprocess.DEVNULL, check=True)

    def accepts(*args):
        r = subprocess.run(["docker", "exec", name, *args], capture_output=True, timeout=15)
        if r.returncode not in (0, 1, 2):
            raise RuntimeError("Unexpected failure executing the database check")
        return r.returncode == 0

    def wait(*args):
        for _ in range(60):
            if accepts(*args):
                return
            time.sleep(1)
        raise RuntimeError("Database did not reach the test checkpoint")

    try:
        wait("test", "-f", "/tmp/initializing")
        if not accepts("pg_isready", "-U", "clinicalhistory", "-d", "clinicalhistory"):
            raise RuntimeError("Did not reproduce the temporary server")
        print("Reproduced premature socket-only readiness during first initialization", flush=True)
        errors = []
        for file, args in probes.items():
            if accepts(*args):
                errors.append(file)
        if errors:
            raise RuntimeError("Premature readiness in " + ", ".join(errors))
        subprocess.run(["docker", "exec", name, "touch", "/tmp/finish"], check=True)
        wait("pg_isready", "-h", "127.0.0.1", "-U", "clinicalhistory", "-d", "clinicalhistory")
        for file, args in probes.items():
            if not accepts(*args):
                raise RuntimeError("Final database never accepted by " + file)
        if not accepts("psql", "-X", "-v", "ON_ERROR_STOP=1", "-U", "clinicalhistory", "-d", "clinicalhistory",
                       "-c", "BEGIN; CREATE TEMP TABLE synthetic_check(i int); ROLLBACK;"):
            raise RuntimeError("Database did not accept a temporary transaction")
        print("PASS all three readiness commands excluded bootstrap and accepted the serving database")
    finally:
        subprocess.run(["docker", "rm", "-f", name], stdout=subprocess.DEVNULL, check=True)


if __name__ == "__main__":
    main()
