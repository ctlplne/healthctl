"""Exercise live and lost worker leases in separate model-free app containers."""
import argparse
import base64
import os
from pathlib import Path
import secrets
import subprocess
import time

from check_hardening import PG_IMAGE
import preview_bundle

ROOT = Path(__file__).resolve().parents[1]


def drill(image, fixture):
    revision = preview_bundle.inspect(image)["Config"]["Labels"]["org.opencontainers.image.revision"]
    core = preview_bundle.check_image(image, revision)
    if not fixture.startswith("healthctl-1-qa:fixture-"):
        raise ValueError("Use the staged synthetic protocol fixture")
    protocol = preview_bundle.inspect(fixture)["Id"]
    db_image = preview_bundle.inspect(PG_IMAGE)["Id"]
    env = {k: os.environ[k] for k in ("HOME", "PATH", "DOCKER_CONFIG", "DOCKER_HOST", "DOCKER_CONTEXT", "TMPDIR")
           if k in os.environ}
    env.update(POSTGRES_PASSWORD=secrets.token_urlsafe(24),
               CLINICAL_DATA_KEY=base64.b64encode(secrets.token_bytes(32)).decode())
    env["PGPASSWORD"] = env["POSTGRES_PASSWORD"]
    tag = "healthctl-replicas-" + secrets.token_hex(8)
    created = []

    def docker(*args, check=True):
        result = subprocess.run(["docker", *args], env=env, check=check, timeout=120,
                                stdout=subprocess.PIPE, text=True)
        return result.stdout.strip()

    def start(name, network, *args):
        identity = docker("run", "--pull=never", "--detach", "--name", tag + "-" + name,
                          "--network", network, *args)
        created.append(identity)
        assert docker("inspect", "--format", "{{.HostConfig.NetworkMode}}", identity) == network
        return identity

    def ready(container, *probe):
        deadline = time.monotonic() + 45
        while time.monotonic() < deadline:
            if docker("inspect", "--format", "{{.State.Running}}", container) != "true":
                raise RuntimeError("Disposable service stopped unexpectedly")
            try:
                docker("exec", container, *probe)
                return
            except subprocess.CalledProcessError:
                time.sleep(0.5)
        raise TimeoutError("Service did not become ready")

    try:
        print("Revision", revision, "fixture", protocol, flush=True)
        db = start("db", "none", "-e", "POSTGRES_PASSWORD", "-e", "POSTGRES_DB=clinicalhistory",
                   "-e", "POSTGRES_USER=clinicalhistory", "--tmpfs", "/var/lib/postgresql/data:rw,size=512m", db_image)
        ready(db, "pg_isready", "-h", "127.0.0.1", "-U", "clinicalhistory", "-d", "clinicalhistory")
        network = "container:" + db
        assert not docker("exec", db, "ip", "route") and not docker("exec", db, "ip", "-6", "route")

        def app(name, port):
            instance = start(name, network, "-e", "PGHOST=127.0.0.1", "-e", "PGUSER=clinicalhistory",
                             "-e", "PGDATABASE=clinicalhistory", "-e", "PGPASSWORD", "-e", "PGSSLMODE=disable",
                             "-e", "CLINICAL_DATA_KEY", "-e", "CLINICAL_LISTEN=127.0.0.1:" + port,
                             "-e", "CLINICAL_MODEL_WORKERS=1", "-e", "CLINICAL_ALLOWED_ENDPOINTS=http://127.0.0.1:8090/v1",
                             "--read-only", "--tmpfs", "/tmp:rw,size=128m", "--cap-drop=ALL", core)
            ready(instance, "/app", "healthcheck")
            return instance

        def jobs():
            return docker("exec", db, "psql", "-XAt", "-U", "clinicalhistory", "-d", "clinicalhistory",
                          "-c", "SELECT status, attempts, coalesce(error,'') FROM model_jobs ORDER BY id").splitlines()

        first = app("a", "8080")
        driver = start("driver", network, "--read-only", "--tmpfs", "/tmp:rw,size=8m,mode=1777", "--cap-drop=ALL",
                       "-v", str(ROOT / "tests/replica_drill.py") + ":/qa/replica_drill.py:ro",
                       "-v", str(ROOT / "scripts/verify_restore.py") + ":/qa/verify_restore.py:ro",
                       protocol, "sh", "-ec", "touch /tmp/disconnected-drill && exec python -Bu /qa/replica_drill.py")

        def wait(marker):
            deadline = time.monotonic() + 75
            while time.monotonic() < deadline:
                if "WAIT " + marker in docker("logs", driver).splitlines():
                    return
                if docker("inspect", "--format", "{{.State.Running}}", driver) != "true":
                    raise RuntimeError("Replica driver stopped before " + marker)
                time.sleep(0.5)
            raise TimeoutError(marker)

        try:
            wait("second-ready")
            assert jobs() == ["running|1|", "queued|0|"]
            second = app("b", "8081")
            # Observe a real renewal, not a manually extended or simulated deadline.
            deadline = time.monotonic() + 25
            while docker("exec", db, "psql", "-XAt", "-U", "clinicalhistory", "-d", "clinicalhistory",
                         "-c", "SELECT lease_until > started_at + interval '50 seconds' FROM model_jobs ORDER BY id LIMIT 1") != "t":
                if time.monotonic() > deadline:
                    raise TimeoutError("The original worker did not renew its lease")
                time.sleep(0.5)
            assert jobs() == ["running|1|", "done|1|"]
            print("PASS first lease renewed across replica startup and independent queue pickup", flush=True)
            docker("exec", driver, "touch", "/tmp/second-ready")
            wait("second-stopped")
            assert jobs() == ["done|1|", "done|1|"]
            # Ensure only A can claim the next request. Do not edit leases.
            docker("stop", "-t", "10", second)
            docker("exec", driver, "touch", "/tmp/second-stopped")
            wait("worker-lost")
            assert jobs() == ["done|1|", "done|1|", "running|1|"]
            started = time.monotonic()
            docker("kill", "--signal=KILL", first)
            assert docker("inspect", "--format", "{{.State.ExitCode}}", first) == "137"
            docker("start", second)
            ready(second, "/app", "healthcheck")
            docker("exec", driver, "touch", "/tmp/worker-lost")
            print("Survivor ready after %.1fs, waiting for natural expiry" % (time.monotonic() - started), flush=True)
            assert docker("wait", driver) == "0"
            assert jobs() == ["done|1|", "done|1|", "failed|1|outcome_unknown", "done|1|"]
            assert not docker("exec", db, "ip", "route") and not docker("exec", db, "ip", "-6", "route")
            print("PASS four one-attempt job records including one unknown outcome, no external routes")
        finally:
            print(docker("logs", driver))
    finally:
        for identity in reversed(created):
            docker("rm", "-f", "-v", identity, check=False)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--image", required=True)
    parser.add_argument("--fixture", required=True)
    args = parser.parse_args()
    if not __debug__:
        parser.error("Run with Python assertions enabled")
    drill(args.image, args.fixture)
