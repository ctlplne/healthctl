"""Upgrade the standard Docker installation from a reviewed local checkout.

  python3 scripts/upgrade.py              # sealed snapshot, retain image, rebuild
  python3 scripts/upgrade.py --rollback   # verify, stage, swap, retain original

Back up .upgrade/archive.key and the installation key separately from dumps.
Stop ingress before maintenance. Use the site guide for replicated deployments.
"""
import argparse
import contextlib
import datetime
import hashlib
import json
import os
from pathlib import Path
import re
import secrets
import subprocess
import sys
import tempfile

ROOT = Path(__file__).resolve().parents[1]
STATE = ROOT / ".upgrade" / "last.json"
IMAGE = "clinical-history-app"
DUMP = ["pg_dump", "-Fc", "-U", "clinicalhistory", "-d", "clinicalhistory", "--no-owner", "--no-acl",
        "--exclude-table-data=public.sessions", "--exclude-table-data=public.installation_access", "--exclude-table-data=public.org_login_attempts", "--exclude-table-data=public.brief_access", "--exclude-table-data=public.consultation_briefs", "--exclude-table-data=public.visit_answer_checks", "--exclude-table-data=public.chatgpt_vault"]


ARCHIVER = "healthctl-archive:local"
DB = "clinicalhistory"


class Failed(Exception):
    pass


def default_run(cmd, stdin=None, stdout=None, env=None):
    result = subprocess.run(cmd, cwd=ROOT, env=env, stdin=stdin, stdout=stdout or subprocess.PIPE, stderr=subprocess.PIPE)
    if result.returncode != 0:
        raise Failed("Docker operation failed. Check the selected installation, images, free space and key custody.")
    return result


def compose(*args):
    return ["docker", "compose", *args]


def backup_folder():
    folder = os.environ.get("CLINICAL_BACKUP_DIRECTORY") or ""
    env = ROOT / ".env"
    if not folder and env.exists():
        for line in env.read_text().splitlines():
            if line.startswith("CLINICAL_BACKUP_DIRECTORY="):
                folder = line.split("=", 1)[1].strip()
    if not folder:
        raise Failed("Set CLINICAL_BACKUP_DIRECTORY (python3 scripts/init.py does) so the snapshot lands outside the database volume.")
    path = Path(folder).expanduser()
    path.mkdir(parents=True, exist_ok=True)
    return path


def protect(state):
    state.parent.mkdir(mode=0o700, parents=True, exist_ok=True)
    if state.parent.is_symlink() or state.parent.stat().st_mode & 0o077:
        raise Failed("Protect the local upgrade directory with mode 0700 before maintenance.")


def write_state(path, state):
    with tempfile.NamedTemporaryFile(dir=path.parent, delete=False) as out:
        out.write(json.dumps(state).encode())
        out.flush()
        os.fsync(out.fileno())
    os.replace(out.name, path)
    sync_folder(path.parent)


def sync_folder(folder):
    fd = os.open(folder, os.O_RDONLY)
    try:
        os.fsync(fd)
    finally:
        os.close(fd)


def archive_key(state, create):
    key = state.parent / "archive.key"
    if create and not state.exists() and not key.exists():
        with os.fdopen(os.open(key, os.O_CREAT | os.O_WRONLY | os.O_EXCL, 0o600), "wb") as out:
            out.write(secrets.token_hex(32).encode())
            out.flush()
            os.fsync(out.fileno())
        sync_folder(key.parent)
    if key.is_symlink() or not key.is_file() or key.stat().st_mode & 0o077 or key.stat().st_size != 64:
        raise Failed("Restore the private .upgrade/archive.key and protect it with mode 0600.")
    return key


def crypt(run, key, image, operation, source, destination):
    if "," in str(key):
        raise Failed("The archive key path must not contain a comma.")
    run(["docker", "run", "--rm", "--pull", "never", "-i", "--network", "none",
         "--read-only", "--cap-drop", "ALL", "--security-opt", "no-new-privileges",
         *(["--user", f"{os.getuid()}:{os.getgid()}"] if sys.platform.startswith("linux") else []),
         "--mount", f"type=bind,src={key.resolve()},dst=/key,readonly",
         "--entrypoint", "/bin/sh", image, "-ec", "exec healthctl-archive " + operation + " 3</key"],
        stdin=source, stdout=destination)


@contextlib.contextmanager
def authenticated(run, path, key, image, expected=None):
    if path.is_symlink() or not path.is_file() or path.stat().st_mode & 0o077:
        raise Failed("Select the original protected snapshot with mode 0600.")
    with path.open("rb", buffering=0) as sealed, tempfile.TemporaryFile(buffering=0) as plain:
        digest = hashlib.file_digest(sealed, "sha256").hexdigest()
        if expected is not None and digest != expected:
            raise Failed("Snapshot differs from the recorded archive. No switch performed.")
        sealed.seek(0)
        crypt(run, key, image, "open", sealed, plain)
        plain.seek(0)
        if plain.read(5) != b"PGDMP":
            raise Failed("The verified archive is not a PostgreSQL custom dump.")
        plain.seek(0)
        run(compose("exec", "-T", "db", "pg_restore", "--list"), stdin=plain)
        plain.seek(0)
        run(compose("exec", "-T", "db", "pg_restore", "--exit-on-error", "--file=/dev/null"), stdin=plain)
        plain.seek(0)
        yield plain, digest


def snapshot(run, folder, now, key, image):
    path = folder.resolve() / ("pre-upgrade-" + now.strftime("%Y%m%dT%H%M%SZ") + ".dump")
    if path.exists():
        raise Failed("A snapshot with this timestamp already exists. Keep it and retry later.")
    with tempfile.TemporaryFile(buffering=0) as plain:
        run(compose("exec", "-T", "db", *DUMP), stdout=plain)
        plain.seek(0)
        if plain.read(5) != b"PGDMP":
            raise Failed("No PostgreSQL custom dump received.")
        plain.seek(0)
        with tempfile.NamedTemporaryFile(dir=path.parent) as tmp:
            crypt(run, key, image, "seal", plain, tmp)
            tmp.flush()
            os.fsync(tmp.fileno())
            with authenticated(run, Path(tmp.name), key, image) as (_, digest):
                os.link(tmp.name, path)
    sync_folder(path.parent)
    return path, digest


def upgrade(run=default_run, now=None, folder=None, *, state=None, image=IMAGE,
            current=None, cluster=None, archiver=ARCHIVER, workers=("app", "backup")):
    now = now or datetime.datetime.now(datetime.timezone.utc)
    state = state or STATE
    folder = folder or backup_folder()
    protect(state)
    key = archive_key(state, True)
    if folder.resolve() == key.parent.resolve():
        raise Failed("Choose a backup destination separate from the archive key.")
    if state.exists() and json.loads(state.read_text()).get("phase") not in ("upgraded", "restored"):
        raise Failed("The earlier operation did not finish. Check the maintenance record before proceeding.")
    # Stop writers before pg_dump, including the scheduled backup worker.
    # No migrations or image changes before verification. Restart the old
    # containers on failure here, never start an unverified replacement.
    run(compose("stop", *workers))
    try:
        # An unconfigured practice is a valid snapshot. Verify its setup
        # boundary too, without collecting any login or record fields.
        setup = True
        if cluster is not None:
            configured = run(compose("exec", "-T", "db", "psql", "-X", "-U", DB, "-d", DB, "-Atc",
                                     "SELECT EXISTS(SELECT FROM owners WHERE id=1)")).stdout.strip()
            if configured not in (b"t", b"f"):
                raise Failed("Cannot confirm the owner setup state.")
            setup = configured == b"t"
        snap, digest = snapshot(run, folder, now, key, archiver)
        previous = image + ":previous"
        run(["docker", "tag", current or image + ":latest", previous])
        info = dict(snapshot=str(snap), sha256=digest, image=previous, imageID=current,
                    at=now.isoformat(), cluster=cluster, configured=setup, phase="prepared", nonce=secrets.token_hex(12))
        write_state(state, info)
    except Exception:
        run(compose("start", *workers))
        raise
    run(compose("build", "app"))
    if cluster is not None:
        info["scopeImage"] = inspect_image(run, image + ":latest")
        write_state(state, info)
    run(compose("up", "-d", "--no-build", "--pull", "never", "--wait", *workers))
    info["phase"] = "upgraded"
    write_state(state, info)
    print("Upgrade started successfully. Keep the sealed pre-upgrade snapshot and escrow both keys separately.")
    return snap


def control(run, sql):
    return run(compose("exec", "-T", "db", "psql", "-X", "-U", DB, "-d", "postgres",
                       "-v", "ON_ERROR_STOP=1", "-1", "-Atc", sql))


def rollback(run=default_run, *, state=None, image=IMAGE, cluster=None, archiver=ARCHIVER,
             workers=("app", "backup")):
    state = state or STATE
    if not state.is_file() or state.is_symlink():
        raise Failed("No protected pre-upgrade snapshot is recorded.")
    protect(state)
    info = json.loads(state.read_text())
    if (info.get("image") != image + ":previous" or info.get("cluster") != cluster
            or info.get("phase") not in ("prepared", "upgraded", "switching")
            or not isinstance(info.get("configured"), bool)
            or not re.fullmatch("[0-9a-f]{24}", info.get("nonce", ""))
            or not re.fullmatch("[0-9a-f]{64}", info.get("sha256", ""))):
        raise Failed("This maintenance record is completed, legacy or for another installation. Use isolated recovery.")
    if info["phase"] == "switching" and info.get("scopeChecked") != info["sha256"]:
        raise Failed("No specialist history check recorded before the switch. Keep access closed and use isolated forward recovery.")
    prior = info.get("imageID")
    if cluster is not None:
        if not prior or not re.fullmatch(r"sha256:[0-9a-f]{64}", prior):
            raise Failed("Missing retained image identity.")
        if inspect_image(run, info["image"]) != prior:
            raise Failed("Retained image changed. Recover its exact local image before retrying.")
    stage = "healthctl_stage_" + info["nonce"]
    retained = "healthctl_retained_" + info["nonce"]
    with authenticated(run, Path(info["snapshot"]), archive_key(state, False), archiver, info["sha256"]) as (plain, _):
        run(compose("stop", *workers))
        # If power was lost after COMMIT, never replace the restored DB a
        # second time. A retained name can exist only after the atomic swap.
        switched = False
        if info["phase"] == "switching":
            result = control(run, f"SELECT EXISTS(SELECT FROM pg_database WHERE datname='{retained}')")
            switched = result.stdout.strip() == b"t"
        if not switched:
            # Only discard this operation's disposable, incomplete staging
            # database on retry. Never force a disconnect or drop live data.
            run(compose("exec", "-T", "db", "dropdb", "-U", DB, "--if-exists", stage))
            run(compose("exec", "-T", "db", "createdb", "-U", DB, "-T", "template0", stage))
            run(compose("exec", "-T", "db", "pg_restore", "-U", DB, "-d", stage,
                        "--single-transaction", "--exit-on-error", "--no-owner", "--no-acl"), stdin=plain)
            try:
                result = run(compose("run", "--rm", "--no-deps", "--pull", "never", "-T",
                                     "-e", "PGDATABASE=" + stage, "app", "check-rollback-scope"))
                if result.stdout.strip() != b"rollback-scope-v1-ok":
                    raise Failed("Incomplete review.")
            except Failed:
                raise Failed("Cannot clear the specialist history check. No database switch. "
                             "Keep ingress closed and use isolated forward recovery.") from None
            # Probe the restored schema with the retained code and the
            # installation key. The real Compose runner pins the prior image.
            run(compose("run", "--rm", "--no-deps", "--pull", "never", "-T",
                        "-e", "PGDATABASE=" + stage, "app", "check-key"))
            run(compose("exec", "-T", "db", "psql", "-X", "-U", DB, "-d", stage,
                        "-v", "ON_ERROR_STOP=1", "-c",
                        "DO $$ BEGIN IF EXISTS (SELECT FROM owners WHERE id=1) IS DISTINCT FROM "
                        + ("true " if info["configured"] else "false ") +
                        "OR EXISTS (SELECT FROM sessions) THEN RAISE EXCEPTION 'restore check failed'; END IF; "
                        "IF to_regclass('public.installation_access') IS NOT NULL THEN "
                        "IF EXISTS (SELECT FROM installation_access) THEN RAISE EXCEPTION 'access marker restored'; "
                        "END IF; ELSE "
                        # Older software has no first-start review. Invalidate
                        # its capabilities on the isolated staging DB instead.
                        "IF to_regclass('public.visits') IS NOT NULL THEN "
                        "UPDATE visits SET link_digest=NULL,link_expires_at=NULL WHERE link_digest IS NOT NULL; "
                        "END IF; IF to_regclass('public.model_jobs') IS NOT NULL THEN "
                        "UPDATE model_jobs SET status='superseded',finished_at=now() WHERE status IN ('running','queued'); "
                        "END IF; END IF; END $$"))
            info["scopeChecked"] = info["sha256"]
            info["phase"] = "switching"
            write_state(state, info)
            control(run, f"ALTER DATABASE {DB} RENAME TO {retained}; "
                         f"ALTER DATABASE {retained} ALLOW_CONNECTIONS false; "
                         f"ALTER DATABASE {stage} RENAME TO {DB}")
    run(["docker", "tag", info["image"], image + ":latest"])
    run(compose("up", "-d", "--no-build", "--pull", "never", "--wait", *workers))
    info.update(phase="restored", retained=retained)
    write_state(state, info)
    print("Restored the pre-upgrade snapshot. Keep access restricted until review. Later writes retained in", retained)


def inspect_image(run, tag):
    found = run(["docker", "image", "inspect", "--format={{.Id}}", tag]).stdout.strip().decode()
    if not re.fullmatch(r"sha256:[0-9a-f]{64}", found):
        raise Failed("Expected exactly one locally staged image.")
    return found


def operate(base, env, state, image, folder, restore, *, archiver=ARCHIVER,
            workers=("app", "backup"), execute=default_run):
    """Use only this Compose project and local image inventory. Unix Docker hosts."""
    import fcntl
    protect(state)
    if not re.fullmatch(r"[a-z0-9][a-z0-9._-]*-app", image):
        raise Failed("Choose the application's local Compose image.")
    if not re.fullmatch(r"[a-z0-9][a-z0-9._:/@-]*", archiver):
        raise Failed("Choose the staged archive tool.")
    folder.mkdir(mode=0o700, parents=True, exist_ok=True)
    with open(state.parent / "lock", "ab") as lock:
        try:
            fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
        except BlockingIOError:
            raise Failed("Another local maintenance operation is active.") from None

        def run(cmd, stdin=None, stdout=None):
            if cmd[:2] == ["docker", "compose"]:
                additional = []
                if cmd[2] == "run":
                    # Only the read-only checker may use the replacement image.
                    overlay = checker if cmd[-1] == "check-rollback-scope" else retained
                    additional = ["-f", str(overlay)]
                cmd = [*base, *additional, *cmd[2:]]
            return execute(cmd, stdin=stdin, stdout=stdout, env=env)

        marker = control(run, "SELECT system_identifier FROM pg_control_system()")
        cluster = marker.stdout.strip().decode()
        if not re.fullmatch("[0-9]{10,24}", cluster):
            raise Failed("Cannot identify this PostgreSQL installation.")
        archive_id = inspect_image(run, archiver)
        if restore:
            if not state.is_file() or state.is_symlink():
                raise Failed("No protected pre-upgrade snapshot is recorded.")
            info = json.loads(state.read_text())
            scope_id = info.get("scopeImage", "")
            if not re.fullmatch(r"sha256:[0-9a-f]{64}", scope_id) or inspect_image(run, scope_id) != scope_id:
                raise Failed("Missing replacement image for specialist history review. Use isolated forward recovery.")
            with contextlib.ExitStack() as files:
                def pin(reference):
                    probe = files.enter_context(tempfile.NamedTemporaryFile(mode="w", dir=state.parent, suffix=".yaml"))
                    probe.write("services:\n  app:\n    image: " + reference + "\n"
                                "    build: !reset null\n    pull_policy: never\n"
                                "    environment:\n      DATABASE_URL: ''\n")
                    probe.flush()
                    return Path(probe.name)
                checker, retained = pin(scope_id), pin(image + ":previous")
                return rollback(run, state=state, image=image, cluster=cluster,
                                archiver=archive_id, workers=workers)
        container = run(compose("ps", "-q", "app")).stdout.strip().decode()
        if not re.fullmatch("[a-f0-9]{12,64}", container):
            raise Failed("Start exactly one healthy application before taking the snapshot.")
        current = run(["docker", "container", "inspect", "--format={{.Image}}", container]).stdout.strip().decode()
        if current != inspect_image(run, image + ":latest"):
            raise Failed("The running app differs from its local tag. Retain and verify the running revision first.")
        return upgrade(run, folder=folder, state=state, image=image, current=current,
                       cluster=cluster, archiver=archive_id, workers=workers)


def main():
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("--rollback", action="store_true")
    parser.add_argument("--archive-image", default=ARCHIVER, help="Reviewed local hospital-backup image")
    parser.add_argument("--secret-files", action="store_true", help="Keep the compose.secrets.yaml overlay active")
    parser.add_argument("--model-free", action="store_true", help="Build the preview without speech weights")
    args = parser.parse_args()
    if sys.platform == "win32":
        parser.error("Use the Linux or macOS Docker operator host.")
    try:
        base = ["docker", "compose", "-p", "clinical-history", "-f", "compose.yaml"]
        if args.secret_files:
            base.extend(["-f", "compose.secrets.yaml"])
        if args.model_free or os.environ.get("HEALTHCTL_MODEL_FREE") == "1":
            base.extend(["-f", "compose.preview.yaml"])
        operate(base, os.environ.copy(), STATE, IMAGE, backup_folder(), args.rollback,
                archiver=args.archive_image)
    except (OSError, ValueError, KeyError, Failed) as exc:
        print(str(exc) if isinstance(exc, Failed) else "Check the local maintenance files and available storage.", file=sys.stderr)
        print("Keep access restricted. Check .upgrade/last.json before retrying.", file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
