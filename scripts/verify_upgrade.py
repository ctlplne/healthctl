"""Interrupt upgrade rollback twice in a new disposable Docker Compose lab."""
import argparse
import base64
import json
import os
from pathlib import Path
import secrets
import socket
import subprocess
import tempfile

import upgrade
import secret_files
from verify_restore import Client, owner, reconcile

ROOT = Path(__file__).resolve().parents[1]


def verify(previous, archiver, private, empty=False, files=False, specialist=False):
    if specialist and (empty or previous != "healthctl-1-qa:hospital-7927407e94ad-arm64"):
        raise ValueError("Specialist rehearsal requires the local earlier synthetic image and a configured owner.")
    beta = previous == "healthctl-v1-beta7:core"
    workers = ("app",) if empty else ("app", "backup")
    project = "healthctl-upgrade-" + secrets.token_hex(8)
    image = project + "-app"
    with socket.socket() as sock:
        sock.bind(("127.0.0.1", 0))
        port = str(sock.getsockname()[1])
    base = ["docker", "compose", "--env-file", os.devnull, "-p", project, "-f", "compose.yaml",
            "-f", "compose.practice.yaml" if empty else "compose.preview.yaml"]
    env = {k: os.environ[k] for k in ("PATH", "HOME", "DOCKER_HOST", "DOCKER_CONTEXT", "DOCKER_CONFIG", "TMPDIR") if k in os.environ}
    env.update(CLINICAL_PORT=port, CLINICAL_DATA_KEY=base64.b64encode(secrets.token_bytes(32)).decode(),
               POSTGRES_PASSWORD=secrets.token_hex(32), CLINICAL_DISPLAY_NAME="Fictional upgrade test")
    if files:
        config = private / "fictional"
        config.write_text("".join(k+"="+env[k]+"\n" for k in secret_files.NAMES))
        keys = private / "keys"
        secret_files.write(config, keys)
        overrides = private / "files.yaml"
        overrides.write_text(json.dumps({"secrets": {name + "_file": {"file": str(keys / name)}
                                                 for name in secret_files.NAMES.values()}}))
        base.extend(["-f", "compose.secrets.yaml", "-f", str(overrides)])
    state = private / "maintenance" / "last.json"

    def execute(cmd, **kwargs):
        step = cmd[len(base):][:2] if cmd[:len(base)] == base else cmd[:2]
        print("Running", *(["retained image check"] if step[0] == "-f" else step), flush=True)
        return upgrade.default_run(cmd, **kwargs)

    def call(*args):
        return execute([*base, *args], env=env).stdout.strip()

    def operate(restore, fault=None):
        def interrupt(cmd, **kwargs):
            result = execute(cmd, **kwargs)
            if fault == "restore" and "pg_restore" in cmd and "--single-transaction" in cmd:
                raise InterruptedError("Staged DB ready")
            if fault == "switch" and cmd[-1].startswith("ALTER DATABASE clinicalhistory RENAME"):
                raise InterruptedError("Committed before start")
            return result
        return upgrade.operate(base, env, state, image, private / "snapshots", restore,
                               archiver=archiver, execute=interrupt, workers=workers)

    def db(query):
        return call("exec", "-T", "db", "psql", "-X", "-U", "clinicalhistory", "-d", "postgres", "-Atc", query)

    def identity():
        return db("SELECT oid FROM pg_database WHERE datname='clinicalhistory'")

    def running_image():
        container = call("ps", "-q", "app").decode()
        return execute(["docker", "container", "inspect", "--format={{.Image}}", container], env=env).stdout.strip()

    try:
        if files:
            plan = json.loads(call("config", "--format", "json"))
            for service in ("app", "backup"):
                settings = plan["services"][service]["environment"]
                assert not settings.get("PGPASSWORD")
                assert settings["PGPASSWORD_FILE"] == "/run/secrets/database_password_file"
            app = plan["services"]["app"]["environment"]
            assert not app.get("CLINICAL_DATA_KEY")
            assert app["CLINICAL_DATA_KEY_FILE"] == "/run/secrets/clinical_data_key_file"
            assert all(Path(item["file"]).parent == keys for item in plan["secrets"].values() if "file" in item)
            print("PASS configured file mounts for app and backup", flush=True)
        if specialist:
            env.update(CLINICAL_SCOPE_CHILDREN="on", CLINICAL_SCOPE_PREGNANCY="on")
        execute(["docker", "tag", previous, image + ":latest"], env=env)
        call("up", "--no-build", "--pull", "never", "-d", "--wait", *workers)
        before = identity()
        original = running_image()
        client = Client(port)
        if empty:
            assert client.call("/session")["setupRequired"]
        else:
            client.call("/setup", "POST", owner)
        first = "Fictional diary before local switch"
        later = "Fictional diary written after upgrade"
        def record(text):
            client.call("/diary", "POST", dict(id=secrets.token_hex(16), onset="2025-01-13T07:05:00Z", text=text))
        if not empty:
            record(first)
        if specialist:
            provider = dict(kind="demo", model="synthetic", endpoint="", structured="auto")
            client.call("/settings", "PUT", dict(provider=provider))
            old = client.call("/encounters", "POST", dict(age=12, pregnancyRelated=False, urgentNow=True,
                              concern="My nose is runny and I keep sneezing.", requestId=secrets.token_hex(16),
                              noticeVersion=client.call("/session")["noticeVersion"], disclosedProvider=provider))
            assert old["demo"] and old["scope"]["children"] and not old.get("scopeReason")
            env.update(CLINICAL_SCOPE_CHILDREN="", CLINICAL_SCOPE_PREGNANCY="")
        snap = operate(False)
        assert not snap.read_bytes().startswith(b"PGDMP") and snap.stat().st_mode & 0o777 == 0o600
        assert original != running_image() and identity() == before
        if not empty:
            assert [r["text"] for r in client.call("/diary")] == [first]
            record(later)
        else:
            assert client.call("/session")["setupRequired"]
        print("PASS sealed archive and changed binary, same DB and earlier state", flush=True)
        saved = snap.read_bytes()
        try:
            snap.write_bytes(saved[:-1])
            try:
                operate(True)
            except upgrade.Failed as exc:
                assert "differs" in str(exc)
            else:
                raise AssertionError("truncated archive accepted")
            assert client.call("/session")["setupRequired"] if empty else len(client.call("/diary")) == 2
        finally:
            snap.write_bytes(saved)
        print("PASS incomplete archive refused before stopping the application", flush=True)
        key = state.parent / "archive.key"
        saved_key = key.read_bytes()
        try:
            key.write_bytes(secrets.token_hex(32).encode())
            try:
                operate(True)
            except upgrade.Failed as exc:
                assert "Docker operation failed" in str(exc)
            else:
                raise AssertionError("wrong archive key accepted")
            assert running_image() != original and identity() == before
        finally:
            key.write_bytes(saved_key)
        print("PASS unrelated archive key refused before switch", flush=True)
        if specialist:
            replacement = running_image()
            assert client.call("/encounters/" + old["id"])["scopeReason"]
            try:
                operate(True)
            except upgrade.Failed as exc:
                assert "specialist history check" in str(exc)
            else:
                raise AssertionError("earlier specialist permission was ignored")
            assert identity() == before and not call("ps", "-q", "app")
            assert json.loads(state.read_text())["phase"] == "upgraded"
            assert snap.read_bytes() == saved
            call("up", "--no-build", "--pull", "never", "-d", "--wait", *workers)
            assert running_image() == replacement
            assert len(client.call("/diary")) == 2
            assert client.call("/encounters/" + old["id"])["scopeReason"]
            print("PASS earlier permission refused before switch, later writes and restricted history preserved", flush=True)
            return
        for fault in ("restore", "switch"):
            try:
                operate(True, fault)
            except InterruptedError:
                pass
            else:
                raise AssertionError("interruption was not reached")
            assert (identity() == before) == (fault == "restore")
            assert not call("ps", "-q", "app")
            print("PASS interrupted after", fault, flush=True)
        replaced = identity()
        operate(True)
        assert identity() == replaced and running_image() == original
        info = json.loads(state.read_text())
        assert info["phase"] == "restored" and info["retained"].startswith("healthctl_retained_")
        assert db("SELECT oid FROM pg_database WHERE NOT datallowconn AND datname='" + info["retained"] + "'") == before
        assert not client.call("/session")["authenticated"]
        if empty:
            assert client.call("/session")["setupRequired"]
            client.call("/setup", "POST", owner)
            print("PASS unconfigured practice restored with owner setup still required", flush=True)
            return
        result = client.call("/login", "POST", owner)
        if beta:
            assert "restoreReview" not in result
            assert call("exec", "-T", "db", "psql", "-X", "-U", "clinicalhistory", "-d", "clinicalhistory",
                        "-Atc", "SELECT NOT EXISTS (SELECT FROM visits WHERE link_digest IS NOT NULL) "
                        "AND NOT EXISTS (SELECT FROM model_jobs WHERE status IN ('queued','running'))").strip() == b"t"
            print("PASS beta 7 requires external review, no active links or queued jobs", flush=True)
        else:
            reconcile(client, owner)
            print("PASS owner review", flush=True)
        assert [r["text"] for r in client.call("/diary")] == [first]
        record("Fictional diary after recovery")
        assert len(client.call("/diary")) == 2
        print("PASS original retained offline, exact older image, diary and new write", flush=True)
    finally:
        call("down", "--volumes", "--remove-orphans")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--previous", required=True)
    parser.add_argument("--archive-image", required=True)
    parser.add_argument("--empty-practice", action="store_true")
    parser.add_argument("--secret-files", action="store_true")
    parser.add_argument("--specialist", action="store_true")
    args = parser.parse_args()
    with tempfile.TemporaryDirectory() as folder:
        verify(args.previous, args.archive_image, Path(folder), args.empty_practice, args.secret_files, args.specialist)
