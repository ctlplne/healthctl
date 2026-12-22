"""Check new and returning labs in a disposable source tree. No use of installed settings."""
from pathlib import Path
import secrets
import socket
import subprocess
from tempfile import TemporaryDirectory
from unittest.mock import patch

import synthetic
from verify_restore import Client


def exercise(root, revision, clinic):
    base, env = synthetic.installation(True, clinic)
    private = root / "build" / "v1" / ("practice" if clinic else "personal")
    with socket.socket() as listener:
        listener.bind(("127.0.0.1", 0))
        env["CLINICAL_PORT"] = str(listener.getsockname()[1])

    def compose(*cmd):
        return subprocess.check_output([*base, *cmd], cwd=root, env=env, text=True, timeout=240).strip()

    def identity():
        pair = [compose("ps", "-q", name) for name in ("app", "db")]
        assert all(pair) and pair[0] != pair[1]
        assert compose("exec", "-T", "app", "/app", "version").endswith("+git." + revision)
        return pair

    try:
        synthetic.start_lab(base, env, private)
        first = identity()
        account = {"username": "fictional-owner", "password": secrets.token_hex(20)}
        c = Client(env["CLINICAL_PORT"])
        c.call("/setup", "POST", account)
        entry = c.call("/diary", "POST", {"id": secrets.token_hex(16), "onset": "2025-01-13T07:05:00Z",
                                        "text": "Fictional entry before reopening"})
        compose("stop", "app", "db")
        assert not compose("ps", "-q", "app") and not compose("ps", "-q", "db")
        env.pop("HEALTHCTL_SYNTHETIC_REVISION", None)
        with patch.object(synthetic, "source_revision", side_effect=AssertionError("Unexpected rebuild")):
            for _ in range(2):
                synthetic.start_lab(base, env, private)
                assert identity() == first
        again = Client(env["CLINICAL_PORT"])
        again.call("/login", "POST", account)
        assert again.call("/diary") == [entry]
        print("PASS", "practice" if clinic else "personal", "install, stop, reopen, running start, stable IDs and diary", flush=True)
    finally:
        compose("down", "-v", "--remove-orphans")


def main():
    if not __debug__:
        raise SystemExit("Run with Python assertions enabled.")
    with TemporaryDirectory() as tmp:
        root = Path(tmp) / "lab"
        subprocess.run(["git", "clone", "--quiet", "--local", "--no-hardlinks", "--single-branch",
                        str(synthetic.ROOT), str(root)], check=True)
        with patch.object(synthetic, "ROOT", root):
            revision = synthetic.source_revision()
            assert revision
            print(revision, flush=True)
            for clinic in (False, True):
                exercise(root, revision, clinic)


if __name__ == "__main__":
    main()
