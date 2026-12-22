"""Rehearse a verified native replacement and rollback using only a disposable fictional diary."""
import argparse
from contextlib import ExitStack
import hashlib
import json
import os
from pathlib import Path
import re
import secrets
import socket
import subprocess
import sys
import tempfile
from urllib.parse import urlsplit
import zipfile

from verify_restore import Client, reconcile


def staged(stack, directory, artifact, digest):
    with artifact.open("rb") as stream:
        if hashlib.file_digest(stream, "sha256").hexdigest() != digest:
            raise ValueError("Package digest mismatch")
    directory.mkdir()
    if sys.platform == "darwin":
        subprocess.run(["hdiutil", "attach", "-readonly", "-nobrowse", "-mountpoint", directory, artifact],
                       check=True, stdout=subprocess.DEVNULL)
        stack.callback(subprocess.run, ["hdiutil", "detach", directory], check=True, stdout=subprocess.DEVNULL)
        app = directory / "healthctl.app"
        subprocess.run(["codesign", "--verify", "--deep", "--strict", app], check=True)
        root = app / "Contents/Resources"
        controller = root / "healthctl-local"
    elif os.name == "nt":
        with zipfile.ZipFile(artifact) as release:
            release.extractall(directory)
        candidates = list(directory.rglob("Open healthctl.exe"))
        if len(candidates) != 1:
            raise ValueError("Expected exactly one native launcher")
        root = candidates[0].parent
        controller = root / "healthctl-local.exe"
    else:
        raise ValueError("Run on the native target platform")
    revision = (root / "revision").read_text().strip()
    if not re.fullmatch("[a-f0-9]{40}", revision) or not (root / "model-free").is_file():
        raise ValueError("Expected a revision-bound model-free package")
    expected = json.loads((root / "inventory.json").read_text())
    actual = {p.relative_to(root).as_posix(): hashlib.sha256(p.read_bytes()).hexdigest()
              for p in root.rglob("*") if p.is_file() and p.name != "inventory.json"}
    if expected != actual or controller.name not in actual:
        raise ValueError("Native package inventory mismatch")
    return controller, revision


def client_at(url):
    parsed = urlsplit(url)
    if not parsed.port or url != f"http://127.0.0.1:{parsed.port}/":
        raise ValueError("Expected a local journal")
    return Client(str(parsed.port))


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("previous", type=Path)
    parser.add_argument("package", type=Path)
    parser.add_argument("--previous-sha256", required=True)
    parser.add_argument("--sha256", required=True)
    args = parser.parse_args()
    if not __debug__:
        raise RuntimeError("Verification needs assertions")
    with tempfile.TemporaryDirectory() as tmp, ExitStack() as stack:
        work = Path(tmp)
        original, before = staged(stack, work / "previous", args.previous.resolve(), args.previous_sha256)
        replacement, after = staged(stack, work / "replacement", args.package.resolve(), args.sha256)
        if before == after:
            raise ValueError("Use distinct native builds")
        print("Verified inventory", before, "to", after, flush=True)
        state = work / "state"
        env = {k: os.environ[k] for k in ("HOME","PATH","TMPDIR","LANG","SystemRoot","TEMP","TMP","LOCALAPPDATA","APPDATA") if k in os.environ}
        env["HEALTHCTL_DESKTOP_STATE"] = str(state)

        def run(tool, *command, password=b"", success=True):
            r = subprocess.run([tool, *command], input=password, env=env, capture_output=True, timeout=240)
            if success != (r.returncode == 0):
                raise RuntimeError(f"Unexpected result for {command[0]} on this revision ({r.returncode})")
            return (r.stdout if success else r.stderr).decode().strip()

        owner = {"username": "fictional-update", "password": secrets.token_urlsafe(24)}
        password = secrets.token_urlsafe(24).encode() + b"\n"
        backup = work / "before.healthctl"
        retained = work / "later.healthctl"

        def add(client, text):
            return client.call("/diary", "POST", {"id": secrets.token_hex(16),
                               "onset": "2025-01-13T07:05:00Z", "text": text})

        def restored(url, revision, entries):
            client = client_at(url)
            assert not client.call("/session")["authenticated"]
            client.call("/login", "POST", owner)
            reconcile(client, owner)
            assert client.call("/installation/operations")["appVersion"].endswith("+git." + revision)
            assert sorted(client.call("/diary"), key=lambda e:e["id"]) == sorted(entries, key=lambda e:e["id"])
            return client

        try:
            url = run(original, "start")
            client = client_at(url)
            client.call("/setup", "POST", owner)
            first = add(client, "Fictional entry before replacement.")
            assert client.call("/installation/operations")["appVersion"].endswith("+git." + before)
            old = (state / "active").read_bytes()
            assert "Update" in run(replacement, "start", success=False)
            assert "Update" in run(replacement, "preflight")
            assert "Update" in run(replacement, "reset-password", password=password, success=False)
            assert "Update" in run(replacement, "platform-key", password=b"\n", success=False)
            inside = state / "unsafe.healthctl"
            run(replacement, "update", inside, password=password, success=False)
            assert not inside.exists() and client.call("/diary") == [first]
            assert url == run(original, "start")
            # A protected file cannot be replaced. No silent switch on failure.
            backup.write_bytes(b"keep")
            run(replacement, "update", backup, password=password, success=False)
            assert backup.read_bytes() == b"keep" and (state / "active").read_bytes() == old
            backup = work / "before-update.healthctl"
            run(replacement, "update", backup, password=b"short\n", success=False)
            assert not backup.exists() and client.call("/diary") == [first]
            print("Blocked a cross-build launch, occupied destination and short passphrase", flush=True)
            target = run(replacement, "update", backup, password=password)
            assert target != url and (state / "active").read_bytes() != old
            assert (state / old.decode() / "data/PG_VERSION").is_file()
            assert backup.stat().st_size > 0 and first["text"].encode() not in backup.read_bytes()
            with socket.socket() as probe:
                assert probe.connect_ex(("127.0.0.1",urlsplit(url).port)) != 0
            dest = restored(target, after, [first])
            assert run(replacement, "start") == target
            selector = (state / "active").read_bytes()
            directories = set(state.glob("native-*"))
            archived = backup.read_bytes()
            result = run(replacement, "check-rollback", backup, password=password)
            assert result.startswith("No saved specialist permissions were found.")
            assert result.count("\n") == 0 and str(state) not in result
            run(replacement, "check-rollback", backup, password=b"different passphrase\n", success=False)
            damaged = work / "incomplete.healthctl"
            damaged.write_bytes(archived[:-1])
            run(replacement, "check-rollback", damaged, password=password, success=False)
            assert (state / "active").read_bytes() == selector and set(state.glob("native-*")) == directories
            assert backup.read_bytes() == archived and dest.call("/diary") == [first]
            print("Verified isolated rollback check, passphrase and incomplete archive refusal, cleanup and continued access", flush=True)
            later = add(dest, "Fictional entry after replacement.")
            run(replacement, "update", work / "repeat.healthctl", password=password, success=False)
            assert not (work / "repeat.healthctl").exists()
            print("Verified separate upgrade, review, diary and exact replacement version", flush=True)
            run(replacement, "backup", retained, password=password)
            run(replacement, "stop")
            # Use a separate restore under the matching old binary. Never open
            # the upgraded database with a previous application.
            restored(run(original, "restore", backup, password=password), before, [first])
            run(original, "stop")
            restored(run(replacement, "restore", retained, password=password), after, [first, later])
            print("Verified original snapshot rollback and independent recovery of later writes", flush=True)
        finally:
            if (state / "active").is_file():
                run(replacement, "uninstall")


if __name__ == "__main__":
    main()
