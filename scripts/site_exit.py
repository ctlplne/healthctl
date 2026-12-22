"""Seal the quiescent database of a single-host hospital project without changing the source."""
import argparse
import hashlib
import json
import os
from pathlib import Path
import re
import stat
import subprocess
import tempfile

if __package__:
    from .site_tools import PROJECT
else:
    from site_tools import PROJECT

# Only an initialized, reconciled primary with no application jobs or other
# client sessions is eligible. The operator must still fence external writers.
QUIET = """SELECT position,digest FROM audit_head WHERE singleton
    AND NOT pg_is_in_recovery()
    AND EXISTS (SELECT FROM installation_access WHERE singleton AND NOT pending)
    AND EXISTS (SELECT FROM owners WHERE id=1)
    AND NOT EXISTS (SELECT FROM model_jobs WHERE status IN ('queued','running'))
    AND NOT EXISTS (SELECT FROM pg_prepared_xacts WHERE database=current_database())
    AND NOT EXISTS (SELECT FROM pg_stat_activity WHERE datname=current_database()
        AND pid<>pg_backend_pid() AND backend_type='client backend')"""
VALIDATE = """set -eo pipefail
healthctl-archive open 3</run/secrets/backup_key | pg_restore --exit-on-error --file=/dev/null"""
HEADER = b"healthctl-desktop-backup-1\n"


def export_final(env, project, database_id, destination):
    if not re.fullmatch(r"healthctl-[a-z0-9][a-z0-9-]{0,55}", project):
        raise ValueError("Choose the original healthctl-NAME project.")
    if not re.fullmatch(r"[0-9a-f]{64}", database_id):
        raise ValueError("Check the full original database container ID.")
    folder = destination.parent
    mode = folder.lstat()
    if (not destination.is_absolute() or destination.suffix != ".sealed"
            or not stat.S_ISDIR(mode.st_mode) or mode.st_mode & 0o077
            or mode.st_uid != os.getuid() or destination.is_symlink() or destination.exists()):
        raise ValueError("Use a new absolute .sealed path in a private directory owned by this operator.")
    key = Path(env["HEALTHCTL_SITE_DIR"]) / "backup_key"
    if (not key.is_absolute() or key.parent.is_symlink() or key.parent.stat().st_mode & 0o077
            or key.is_symlink() or not key.is_file() or key.stat().st_size < 32):
        raise ValueError("Check the protected site directory and separate archive key.")
    raw = key.read_bytes().strip()
    if (len(raw)<32 or len(raw)>1024 or not raw.isascii() or
            any(raw == (key.parent/name).read_bytes().strip() for name in
                ("database_password","clinical_data_key","setup_code"))):
        raise ValueError("Use an independent backup key.")
    base = ["docker", "compose", "--env-file", os.devnull, "-p", project, "-f", str(PROJECT)]
    worker = ["run", "--no-deps", "--pull", "never", "--rm", "-T", "--entrypoint", "/bin/sh", "backup"]

    def call(*args, **kwargs):
        kwargs.setdefault("stdout", subprocess.PIPE)
        return subprocess.run([*base, *args], check=True, env=env, stderr=subprocess.PIPE, **kwargs).stdout

    def quiet():
        if (call("ps", "--services", "--status", "running").split()!=[b"db"]
                or call("ps","-q","db").strip()!=database_id.encode()):
            raise ValueError("Only the verified source database may be running. Stop ingress, workers and replicas.")
        point = call("exec", "-T", "db", "psql", "-X", "-U", "clinicalhistory", "-d", "clinicalhistory",
                     "-v", "ON_ERROR_STOP=1", "-Atc", QUIET).strip()
        if not re.fullmatch(rb"[0-9]+\|[a-f0-9]{64}", point):
            raise ValueError("Check the primary, pending restore review, active connections and queued jobs.")
        return point

    point = quiet()
    # Stream through the same exclusion list and sealer as the scheduler.
    # Supplying the script on stdin also prevents an old worker entrypoint
    # from silently running its normal retention loop.
    script = Path(__file__).with_name("backup.sh").read_bytes()
    with tempfile.NamedTemporaryFile(mode="w+b", buffering=0, dir=folder, prefix=".exit-") as archive:
        call(*worker, "-s", "sealed-export", input=script, stdout=archive)
        os.fsync(archive.fileno())
        size = archive.tell()
        archive.seek(0)
        if archive.read(len(HEADER)) != HEADER:
            raise ValueError("The backup worker did not return a sealed archive.")
        archive.seek(0)
        call(*worker, "-ec", VALIDATE, stdin=archive, stdout=subprocess.DEVNULL)
        if archive.tell()!=size:
            raise ValueError("The verifier did not consume the complete archive.")
        archive.seek(0)
        digest = hashlib.file_digest(archive, "sha256").hexdigest()
        if point != quiet():
            raise ValueError("The source changed. Keep access closed and reconcile later writes.")
        # Publish only a complete verified file. Never replace an earlier copy.
        os.link(archive.name, destination)
        directory = os.open(folder, os.O_RDONLY | os.O_DIRECTORY)
        try:
            os.fsync(directory)
        finally:
            os.close(directory)
    return {"format":"healthctl/exit-1","bytes":size,"sha256":digest,"archiveVerified":True,
            "isolatedRestore":"pending","sourceDisposition":"retained"}


def main():
    parser=argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--project", required=True)
    parser.add_argument("--database-id", required=True)
    parser.add_argument("--out", type=Path, required=True)
    args=parser.parse_args()
    try:
        result=export_final(os.environ.copy(), args.project, args.database_id, args.out)
    except ValueError as exc:
        raise SystemExit(str(exc)) from None
    except (OSError, KeyError, subprocess.CalledProcessError):
        raise SystemExit("Final export stopped. Keep the original volumes and keys. Check site settings, images, storage, permissions and the archive key before retrying to a new path.") from None
    print(json.dumps(result,sort_keys=True))


if __name__=="__main__":
    main()
