"""Build a local synthetic Linux preview from one Git revision. No model stage."""
import argparse
import hashlib
import json
from pathlib import Path
import re
import subprocess
import tempfile

ROOT = Path(__file__).resolve().parents[1]
PROFILE = "synthetic-preview"
PREFIX = "healthctl-1-qa:hospital-"
ARCHES = ("arm64", "amd64")
FILES = ("app.tar", "app.spdx.json", "LICENSE", "THIRD_PARTY_NOTICES.md", "use-notice.md")


def digest(path):
    if path.is_symlink() or not path.is_file():
        raise ValueError("Missing or linked component")
    with path.open("rb") as source:
        return hashlib.file_digest(source, "sha256").hexdigest()


def check_inventory(path):
    inventory = json.loads(path.read_bytes())
    packages = {p["name"] for p in inventory["packages"]}
    required = {"react", "github.com/jackc/pgx/v5", "github.com/crewjam/saml",
                "tesseract-ocr", "tesseract-ocr-eng", "poppler-utils", "nih-adult-reference"}
    if (inventory["spdxVersion"] != "SPDX-2.3" or required - packages or
            any("whisper" in p.lower() or p.startswith("ggml-") for p in packages)):
        raise ValueError("Unexpected preview inventory. Missing " + str(sorted(required - packages)))
    return len(packages)


def tag(revision, arch):
    if not re.fullmatch("[0-9a-f]{40}", revision) or arch not in ARCHES:
        raise ValueError("Unknown preview revision or architecture")
    return PREFIX + revision[:12] + "-" + arch


def inspect(image):
    return json.loads(subprocess.check_output(["docker", "image", "inspect", image]))[0]


def check_image(image, revision):
    if not image.startswith(PREFIX):
        raise ValueError("Expected a staged local preview image")
    record = inspect(image)
    labels = record["Config"]["Labels"] or {}
    if (record["Os"] != "linux" or image != tag(revision, record["Architecture"]) or
            labels.get("org.ctlplne.healthctl.profile") != PROFILE or
            labels.get("org.opencontainers.image.revision") != revision):
        raise ValueError("Rebuild and stage the preview for this revision")
    return record["Id"]


def verify(folder, expected):
    # The trusted hash must come from a separately protected build inventory.
    path = folder / "manifest.json"
    if folder.is_symlink() or digest(path) != expected:
        raise ValueError("Untrusted preview manifest")
    record = json.loads(path.read_bytes())
    if (record["profile"] != PROFILE or record["image"] != tag(record["revision"], record["arch"]) or
            not re.fullmatch("sha256:[0-9a-f]{64}", record["imageID"]) or
            set(record["sha256"]) != set(FILES) or
            {p.name for p in folder.iterdir()} != {*FILES, "manifest.json"} or
            record["sha256"] != {name: digest(folder / name) for name in FILES}):
        raise ValueError("Preview files or identity changed")
    if check_inventory(folder / "app.spdx.json") != record["components"]:
        raise ValueError("Inconsistent component count")
    return record


def current():
    return subprocess.check_output(["git", "rev-parse", "HEAD"], cwd=ROOT, text=True).strip()


def build(folder, arch):
    revision = current()
    image = tag(revision, arch)
    folder.mkdir(parents=True, exist_ok=False, mode=0o700)
    with tempfile.TemporaryDirectory() as tmp:
        snapshot = Path(tmp) / "source.tar"
        subprocess.run(["git", "archive", "--format=tar", "-o", snapshot, revision], cwd=ROOT, check=True)
        with snapshot.open("rb") as source:
            subprocess.run(["docker", "build", "--load", "--platform", "linux/" + arch,
                            "--target", "preview", "--build-arg", "REVISION=" + revision,
                            "-t", image, "-"], stdin=source, check=True)
        for name in FILES[2:]:
            src = "docs/" + name if name == "use-notice.md" else name
            (folder / name).write_bytes(subprocess.check_output(["git", "show", revision + ":" + src], cwd=ROOT))
    identity = check_image(image, revision)
    container = subprocess.check_output(["docker", "create", "--pull=never", "--network", "none",
                                         "--platform", "linux/" + arch, identity], text=True).strip()
    try:
        subprocess.run(["docker", "cp", container + ":/usr/share/healthctl/app.spdx.json",
                        folder / "app.spdx.json"], check=True)
    finally:
        subprocess.run(["docker", "rm", container], stdout=subprocess.DEVNULL, check=True)
    n = check_inventory(folder / "app.spdx.json")
    subprocess.run(["docker", "image", "save", "--output", folder / "app.tar", image], check=True)
    if check_image(image, revision) != identity:
        raise ValueError("Tag changed while exporting")
    record = dict(revision=revision, image=image, imageID=identity, arch=arch, profile=PROFILE,
                  components=n, sha256={name: digest(folder / name) for name in FILES})
    manifest = folder / "manifest.json"
    manifest.write_text(json.dumps(record, indent=2, sort_keys=True) + "\n")
    expected = digest(manifest)
    verify(folder, expected)
    print("Verified local archive", image, identity, n, "components", flush=True)
    print("Manifest SHA-256", expected, flush=True)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("directory", type=Path)
    mode = parser.add_mutually_exclusive_group(required=True)
    mode.add_argument("--build", choices=ARCHES)
    mode.add_argument("--verify", metavar="TRUSTED_MANIFEST_SHA256")
    parser.add_argument("--staged", action="store_true", help="Also verify the local Docker image after loading")
    args = parser.parse_args()
    if args.staged and not args.verify:
        parser.error("--staged requires --verify")
    if args.build:
        build(args.directory, args.build)
    else:
        record = verify(args.directory, args.verify)
        if args.staged and check_image(record["image"], record["revision"]) != record["imageID"]:
            raise ValueError("Loaded image differs from preview inventory")
        print("Verified", record["image"], record["revision"], record["components"], "components")


if __name__ == "__main__":
    main()
