"""Authenticate a hospital snapshot before restoring into an isolated empty DB."""
import argparse
import os
from pathlib import Path
import re
import subprocess
import tempfile

if __package__:
    from .site_tools import PROJECT
else:
    from site_tools import PROJECT


def restore(env, project, snapshot, overlays=()):
    if not re.fullmatch(r"healthctl-[a-z0-9][a-z0-9-]{0,55}-recovery", project):
        raise ValueError("Use a separate healthctl-NAME-recovery project.")
    base = ["docker", "compose", "--env-file", os.devnull, "-p", project, "-f", str(PROJECT), *overlays]

    def call(*args, **kwargs):
        return subprocess.run([*base, *args], env=env, check=True, stderr=subprocess.PIPE, **kwargs)

    def empty():
        active = call("ps", "--services", "--status", "running", stdout=subprocess.PIPE).stdout.split()
        if active != [b"db"]:
            raise ValueError("Only the replacement database may be running.")
        result = call("exec", "-T", "db", "psql", "-X", "-U", "clinicalhistory", "-d", "clinicalhistory",
                      "-Atc", "SELECT NOT pg_is_in_recovery() AND NOT EXISTS "
                      "(SELECT 1 FROM pg_class WHERE relnamespace='public'::regnamespace)",
                      stdout=subprocess.PIPE)
        if result.stdout.strip() != b"t":
            raise ValueError("The destination must be an empty writable database.")

    empty()
    if not snapshot.seekable() or snapshot.tell()!=0:
        raise ValueError("Open the complete archive at its first byte.")
    if os.lseek(snapshot.fileno(),0,os.SEEK_CUR)!=0:
        raise ValueError("Reopen the encrypted archive without buffered reads.")
    # Keep the decrypted dump in an unnamed file on a protected operator
    # volume. Never feed an incomplete or unauthenticated stream to pg_restore.
    # pg_restore reads the inherited kernel descriptor. Buffered reads can
    # otherwise leave that descriptor past the header after seek(0).
    with tempfile.TemporaryFile(buffering=0) as plain:
        call("run", "--no-deps", "--pull", "never", "--rm", "-T", "--entrypoint", "/bin/sh",
             "backup", "-ec", "exec healthctl-archive open 3</run/secrets/backup_key",
             stdin=snapshot, stdout=plain)
        plain.seek(0)
        if plain.read(5) != b"PGDMP":
            raise ValueError("Expected an authenticated PostgreSQL custom dump.")
        plain.seek(0)
        if os.lseek(plain.fileno(),0,os.SEEK_CUR)!=0:
            raise ValueError("Could not rewind the authenticated archive.")
        empty()
        call("exec", "-T", "db", "pg_restore", "--exit-on-error", "--single-transaction",
             "--no-owner", "--no-acl", "-U", "clinicalhistory", "-d", "clinicalhistory", stdin=plain)
    call("run", "--no-deps", "--pull", "never", "--rm", "-T", "app", "prepare-restore")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--project", required=True)
    parser.add_argument("--snapshot", required=True, type=Path)
    args = parser.parse_args()
    try:
        if args.snapshot.is_symlink() or not args.snapshot.is_file():
            raise ValueError("Select a regular protected snapshot file.")
        with args.snapshot.open("rb",buffering=0) as archive:
            restore(os.environ.copy(), args.project, archive)
    except ValueError as exc:
        raise SystemExit(str(exc)) from None
    except (OSError, subprocess.CalledProcessError):
        raise SystemExit("Restore stopped. Keep ingress closed. Check the backup image, archive key, archive integrity, storage, data key and database. Retry with a new empty destination.") from None
    print("Snapshot restored. Keep this project isolated and complete the owner review.")


if __name__ == "__main__":
    main()
