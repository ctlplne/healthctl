"""Isolated loopback installations for synthetic manual tests. Never load .env."""
import argparse
import base64
import json
import os
from pathlib import Path
import re
import secrets
import subprocess

if __package__:
    from . import upgrade
else:
    import upgrade

ROOT = Path(__file__).resolve().parents[1]
STATE = ROOT / "build" / "v1" / "personal"


def source_revision():
    # A dirty checkout is useful for development but cannot claim HEAD.
    try:
        inputs = ("Dockerfile", "cmd", "internal", "evaluation", "web", "go.mod", "go.sum",
                  "scripts", "compose.yaml", "compose.synthetic.yaml", "compose.practice.yaml",
                  "docs/use-notice.md", "PRIVACY.md", "LICENSE", "THIRD_PARTY_NOTICES.md")
        if subprocess.check_output(["git", "status", "--porcelain", "--", *inputs],
                                   cwd=ROOT, stderr=subprocess.DEVNULL):
            return ""
        revision = subprocess.check_output(["git", "rev-parse", "HEAD"], cwd=ROOT, text=True,
                                           stderr=subprocess.DEVNULL).strip()
        return revision if re.fullmatch("[0-9a-f]{40}", revision) else ""
    except (OSError, subprocess.CalledProcessError):
        return ""


def installation(create, clinic=False):
    state = ROOT / "build" / "v1" / ("practice" if clinic else "personal")
    config = state / "install.json"
    prefix = "healthctl-practice-" if clinic else "healthctl-synthetic-"
    state.mkdir(mode=0o700, exist_ok=True, parents=True)
    if state.is_symlink() or state.stat().st_mode & 0o077:
        raise SystemExit("Use a private, non-linked installation directory under build/v1.")
    if create and not config.exists():
        if config.is_symlink() or any(state.iterdir()):
            raise SystemExit("Installation files already exist. Recover the original private install.json before starting.")
        with os.fdopen(os.open(config, os.O_CREAT | os.O_EXCL | os.O_WRONLY, 0o600), "w") as out:
            json.dump(dict(project=prefix + secrets.token_hex(8),
                           key=base64.b64encode(secrets.token_bytes(32)).decode(),
                           password=secrets.token_urlsafe(32)), out)
    if not config.is_file() or config.is_symlink() or config.stat().st_mode & 0o077:
        raise SystemExit("Start with up. Protect install.json with mode 0600.")
    settings = json.loads(config.read_text())
    if not re.fullmatch(prefix + "[0-9a-f]{16}", settings["project"]):
        raise SystemExit("Unexpected project name.")
    env = {k: os.environ[k] for k in ("PATH", "HOME", "DOCKER_HOST", "DOCKER_CONTEXT",
                                      "TMPDIR", "DOCKER_CONFIG") if k in os.environ}
    env.update(CLINICAL_PORT="19743" if clinic else "19742", CLINICAL_DATA_KEY=settings["key"],
               POSTGRES_PASSWORD=settings["password"], CLINICAL_DISPLAY_NAME="Fictional practice" if clinic else "Synthetic lab")
    return ["docker", "compose", "--env-file", os.devnull, "-p", settings["project"],
            "-f", "compose.yaml", "-f", "compose.practice.yaml" if clinic else "compose.synthetic.yaml"], env


def start_lab(base, env, private):
    """Reopen the selected lab in place. Only build for a clean installation."""
    import fcntl

    state = private / ".upgrade" / "last.json"
    installed = private / ".started"
    upgrade.protect(state)
    with open(state.parent / "lock", "ab") as lock:
        try:
            fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
        except BlockingIOError:
            raise upgrade.Failed("Maintenance is active. Wait for it to finish, then retry.") from None
        if state.is_symlink() or state.exists():
            if state.is_symlink() or not state.is_file() or state.stat().st_mode & 0o077:
                raise upgrade.Failed("Check the private maintenance record before starting.")
            record = json.loads(state.read_text())
            if not isinstance(record, dict) or record.get("phase") not in ("upgraded", "restored"):
                raise upgrade.Failed("Maintenance did not finish. Check the upgrade record and backup before starting.")

        def query(command):
            return subprocess.run(command, cwd=ROOT, env=env, text=True, check=True,
                                  stdout=subprocess.PIPE).stdout.strip().splitlines()

        # 'start' cannot recreate services, apply new software or pull an image.
        services = sorted(query([*base, "ps", "--all", "--services", "app", "db"]))
        if services == ["app", "db"]:
            command = ["start", "--wait", "db", "app"]
        else:
            project = base[base.index("-p") + 1]
            if (services or installed.exists() or installed.is_symlink() or state.exists() or
                    (private / "snapshots").exists() or
                    query(["docker", "volume", "ls", "-q", "--filter", "label=com.docker.compose.project=" + project])):
                raise upgrade.Failed("Missing or duplicated lab services. Keep the volumes and keys. Check status and recover the original installation.")
            env["HEALTHCTL_SYNTHETIC_REVISION"] = source_revision()
            command = ["up", "--build", "-d", "--wait", "app"]
        subprocess.run([*base, *command], cwd=ROOT, env=env, check=True)
        if not installed.exists():
            with installed.open("x") as marker:
                marker.write("Started the fictional lab. Preserve this directory.\n")


def main():
    actions = {"up": None,
               "stop": ["stop", "app", "db"], "status": ["ps"],
               "selection": ["exec", "-T", "db", "psql", "-U", "clinicalhistory", "-d", "clinicalhistory", "-Atc",
                             "SELECT provider->>'kind',provider->>'model',provider->>'structured' FROM owners WHERE id=1"]}
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("action", choices=[*actions, "benchmark", "upgrade", "rollback"])
    parser.add_argument("--archive-image", default=upgrade.ARCHIVER, help="Local hospital-backup helper for upgrades")
    parser.add_argument("--included-requests", type=int)
    parser.add_argument("--model")
    parser.add_argument("--clinic", action="store_true", help="Separate fictional practice on 19743. Model routing blocked.")
    focus=parser.add_mutually_exclusive_group()
    focus.add_argument("--case")
    focus.add_argument("--pairs")
    parser.add_argument("--repeat", type=int, default=1)
    args = parser.parse_args()
    action = args.action
    if args.clinic and action not in ("up", "stop", "status", "upgrade", "rollback"):
        parser.error("The fictional practice cannot use the personal benchmark or account.")
    base, env = installation(action == "up", args.clinic)
    if action in ("upgrade", "benchmark"):
        env["HEALTHCTL_SYNTHETIC_REVISION"] = source_revision()
    if action in ("up", "upgrade", "rollback"):
        private = ROOT / "build" / "v1" / ("practice" if args.clinic else "personal")
        try:
            if action == "up":
                start_lab(base, env, private)
                print("Fictional practice only · http://127.0.0.1:19743/" if args.clinic else
                      "Synthetic personal test installation only · http://127.0.0.1:19742/")
                return
            upgrade.operate(base, env, private / ".upgrade" / "last.json",
                            base[base.index("-p") + 1] + "-app", private / "snapshots",
                            action == "rollback", archiver=args.archive_image, workers=("app",))
        except upgrade.Failed as exc:
            raise SystemExit(str(exc)) from None
        except subprocess.CalledProcessError:
            raise SystemExit("Docker could not start the lab. Check Docker, the lab status, ports and storage. Preserve the private files.") from None
        except (OSError, ValueError, KeyError):
            raise SystemExit("Check local maintenance files and storage. Keep this lab isolated.") from None
        return
    if action == "benchmark":
        if not args.included_requests or args.included_requests < 1 or not 1 <= args.repeat <= 10:
            parser.error("set a positive included request limit and 1–10 repetitions")
        if not args.model:
            parser.error("pin the approved model slug with --model")
        env["HEALTHCTL_APPROVED_MODEL"] = args.model
        cmd = ["-release", "-plan-attempts", str(args.included_requests), "-repeat", str(args.repeat)]
        if args.pairs:
            cmd.extend(["-pairs", args.pairs])
        if args.case:
            cmd.extend(["-case", args.case])
        subprocess.run([*base, "build", "benchmark"], cwd=ROOT, env=env, check=True)
        output = STATE / ("comparison-" + secrets.token_hex(6) + ".json")
        with os.fdopen(os.open(output, os.O_CREAT | os.O_EXCL | os.O_WRONLY, 0o600), "wb") as out:
            result = subprocess.run([*base, "run", "--rm", "--no-deps", "-T", "benchmark", *cmd],
                                    cwd=ROOT, env=env, stdout=out)
        if output.stat().st_size:
            print("Synthetic results", output)
        raise SystemExit(result.returncode)
    subprocess.run([*base, *actions[action]], cwd=ROOT, env=env, check=True)


if __name__ == "__main__":
    main()
