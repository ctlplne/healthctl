"""Exercise the shipped Linux verifier and two local synthetic previews with a one-use QA signer."""
import argparse
from datetime import datetime, timedelta, timezone
import json
import os
from pathlib import Path
import shutil
import subprocess
import sys
import tempfile

if __package__:
    from . import preview_bundle as bundle
else:
    import preview_bundle as bundle

CHANNEL = "synthetic-drill"
SEQUENCE = 2


def manifest(source, record, now):
    def utc(offset):
        return (now + timedelta(minutes=offset)).strftime("%Y-%m-%dT%H:%M:%SZ")

    # Match offline.Manifest's canonical field order. This is deliberately
    # limited to six verified preview files and a temporary QA channel.
    names = ["manifest.json", *bundle.FILES]
    files = [dict(name=name, bytes=(source / name).stat().st_size, sha256=bundle.digest(source / name))
             for name in names]
    payload = dict(format="healthctl/offline-1", channel=CHANNEL, platform="linux-" + record["arch"],
                   revision=record["revision"], sequence=SEQUENCE, validFrom=utc(-5), expires=utc(60), files=files)
    return json.dumps(payload, separators=(",", ":")).encode()


def prepare(source, expected, work):
    record = bundle.verify(source, expected)
    delivery = work / "delivery"
    delivery.mkdir()
    for name in [*bundle.FILES, "manifest.json"]:
        shutil.copyfile(source / name, delivery / name)
    if bundle.verify(delivery, expected) != record:
        raise ValueError("Preview changed while copying")
    release = delivery / "release.json"
    release.write_bytes(manifest(delivery, record, datetime.now(timezone.utc)))

    # The private half stays outside all container mounts. Never use an
    # operator key, account, release service or production channel here.
    with tempfile.TemporaryDirectory() as private:
        key = Path(private) / "ephemeral.pem"
        subprocess.run(["openssl", "genpkey", "-algorithm", "Ed25519", "-out", key], check=True)
        public = subprocess.check_output(["openssl", "pkey", "-in", key, "-pubout", "-outform", "DER"])
        if len(public) != 44 or public[:12].hex() != "302a300506032b6570032100":
            raise ValueError("Expected an Ed25519 public key")
        subprocess.run(["openssl", "pkeyutl", "-sign", "-rawin", "-in", release,
                        "-inkey", key, "-out", delivery / "release.sig"], check=True)
    return record, public[12:].hex()


def exercise(args, work):
    record, public = prepare(args.preview, args.sha256, work)
    target = "linux-" + record["arch"]
    verifier = args.preview.parent / "components" / target / "healthctl-bundle"
    local = work / "verifier"
    shutil.copyfile(verifier, local)
    local.chmod(0o500)
    if verifier.is_symlink() or bundle.digest(local) != args.verifier_sha256:
        raise ValueError("Use the previously verified local Linux tool for this platform")
    old = bundle.tag(args.previous_revision, record["arch"])
    identity = bundle.check_image(old, args.previous_revision)
    image = record["image"]
    if image == old or bundle.check_image(image, record["revision"]) != record["imageID"]:
        raise ValueError("Load two distinct local preview images before this exercise")

    # Only the isolated check writes to the new, empty transfer directory.
    delivery = work / "delivery"
    staged = work / "staged"
    cmd = ["docker", "run", "--rm", "--pull=never", "--network=none", "--read-only", "--cap-drop=ALL",
           "--security-opt=no-new-privileges:true", "--platform", "linux/" + record["arch"],
           "--user", f"{os.getuid()}:{os.getgid()}", "--mount", "type=bind,src=" + str(work) + ",dst=/drill",
           "--entrypoint", "/drill/verifier", identity, "-from", "/drill/delivery", "-to", "/drill/staged",
           "-channel", CHANNEL, "-platform", target, "-trusted-public", public, "-after"]

    def refused(after, label):
        result = subprocess.run([*cmd, str(after)], capture_output=True, text=True, timeout=120)
        if result.returncode != 1 or "release validation failed" not in result.stderr or staged.exists():
            raise RuntimeError("Unexpected staging outcome for " + label)
        print("PASS refused", label, "without exposing staged files", flush=True)

    refused(SEQUENCE, "sequence replay")
    notice = delivery / "use-notice.md"
    original = notice.read_bytes()
    notice.write_bytes(bytes([original[0] ^ 1]) + original[1:])
    refused(SEQUENCE - 1, "changed notice of equal length")
    notice.write_bytes(original)
    subprocess.run([*cmd, str(SEQUENCE - 1)], check=True, timeout=120)
    if {p.name for p in staged.iterdir()} != {p.name for p in delivery.iterdir()}:
        raise ValueError("Staged inventory differs")
    for p in staged.iterdir():
        if bundle.digest(p) != bundle.digest(delivery / p.name):
            raise ValueError("Staged component differs")
    # The site administrator's explicit load step is simulated only for
    # the pre-existing, matching QA tag. No private installation is used.
    if bundle.digest(staged / "app.tar") != record["sha256"]["app.tar"]:
        raise ValueError("Staged archive changed")
    subprocess.run(["docker", "image", "load", "--input", staged / "app.tar"], check=True)
    if bundle.check_image(image, record["revision"]) != record["imageID"]:
        raise ValueError("Reloaded image differs")
    print("PASS signed fixture delivery and reloaded archive", record["imageID"], flush=True)
    subprocess.run([sys.executable, str(bundle.ROOT / "scripts/verify_disconnected.py"),
                    "--core", image, "--from-core", old, "--browser", args.browser, "--fixture", args.fixture,
                    *(["--from-browser", args.from_browser] if args.from_browser else []),
                    *(["--specialist-upgrade"] if args.specialist_upgrade else [])], check=True)


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("preview", type=Path)
    p.add_argument("--sha256", required=True)
    p.add_argument("--verifier-sha256", required=True)
    p.add_argument("--previous-revision", required=True)
    p.add_argument("--browser", required=True)
    p.add_argument("--from-browser", help="Staged Playwright image for the earlier revision")
    p.add_argument("--fixture", required=True)
    p.add_argument("--specialist-upgrade",action="store_true",help="Include the earlier specialist history checks")
    args = p.parse_args()
    with tempfile.TemporaryDirectory(dir=bundle.ROOT / "build/v1") as work:
        exercise(args, Path(work))


if __name__ == "__main__":
    main()
