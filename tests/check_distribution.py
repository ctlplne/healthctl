"""Reconcile an experimental local build with four recovery receipts. No network or execution."""
import argparse
import hashlib
import json
from pathlib import Path
import re
import sys

from scripts import preview_bundle as preview

BASELINES = ("healthctl-v1-beta7:core", "healthctl-1-qa:baseline-32b5104")
TARGETS = ("linux-arm64", "linux-amd64", "darwin-arm64", "windows-amd64")
TOOLS = ("healthctl", "healthctl-archive", "healthctl-bundle", "healthctl-fetch", "healthctl-local")
DISKS = {"healthctl-arm64-model-free.dmg", "healthctl-arm64-native-preview.dmg"}
# Frozen ordered test names from the first migration 040 rehearsal. Review
# changes to this contract alongside verify_release.py, independently of run IDs.
CHECKS = "3f5873e67c047682a853f359a7999c3799d8c52701e52a7ba4445d31386c77ff"


def read(path):
    if path.is_symlink() or not path.is_file() or path.stat().st_size > 1 << 20:
        raise ValueError("Expected a small regular JSON file")

    def unique(pairs):
        result = dict(pairs)
        if len(result) != len(pairs):
            raise ValueError("Repeated metadata field")
        return result

    return json.loads(path.read_bytes(), object_pairs_hook=unique)


def index(rows, names):
    if not isinstance(rows, list) or len(rows) != len(names):
        raise ValueError("Incomplete file inventory")
    indexed = {}
    for item in rows:
        if (set(item) != {"file", "bytes", "sha256"} or item["file"] not in names or
                item["file"] in indexed or type(item["bytes"]) is not int or item["bytes"] <= 0 or
                not re.fullmatch("[0-9a-f]{64}", item["sha256"])):
            raise ValueError("Invalid file identity, size or digest")
        indexed[item["file"]] = item
    return indexed


def verify_files(root, inventory, revision):
    if (not re.fullmatch("[0-9a-f]{40}", revision) or inventory["revision"] != revision or
            inventory["scope"] != "synthetic engineering only" or inventory["signature"] != "ad hoc Mac only"):
        raise ValueError("Unexpected build scope or revision")
    tools = {target + "/" + tool + (".exe" if target.startswith("windows-") else "")
             for target in TARGETS for tool in TOOLS}
    names = DISKS | {"components/components.json"} | {"components/" + name for name in tools}
    names |= {arch + "/" + name for arch in preview.ARCHES for name in (*preview.FILES, "manifest.json")}
    entries = index(inventory["artifacts"], names)
    # Traverse only the fixed hierarchy. Never use a filename from a receipt
    # or an inventory as a path without checking the complete expected set.
    directories = {Path(name).parent for name in names}
    for folder in sorted(directories, key=lambda p: len(p.parts)):
        path = root / folder
        expected = {Path(name).name for name in names if Path(name).parent == folder}
        expected |= {p.name for p in directories if p != folder and p.parent == folder}
        if path.is_symlink() or not path.is_dir() or {p.name for p in path.iterdir()} != expected:
            raise ValueError("Unexpected directory contents at " + str(folder))
    for name in sorted(names):
        path = root / name
        if preview.digest(path) != entries[name]["sha256"] or path.stat().st_size != entries[name]["bytes"]:
            raise ValueError("File differs from inventory at " + name)
    built = read(root / "components/components.json")
    if built["revision"] != revision:
        raise ValueError("Component revision differs")
    for name, row in index(built["files"], tools).items():
        relative = "components/" + name
        if dict(row, file=relative) != entries[relative]:
            raise ValueError("Inconsistent component inventory at " + relative)
    images = {}
    for arch in preview.ARCHES:
        # Reuse the original SPDX, archive and image checks.
        manifest = read(root / arch / "manifest.json")
        checked = preview.verify(root / arch, entries[arch + "/manifest.json"]["sha256"])
        if (manifest != checked or manifest["revision"] != revision or manifest["arch"] != arch
                or manifest["imageID"] in images):
            raise ValueError("Inconsistent Linux target " + arch)
        images[manifest["imageID"]] = manifest["image"]
    return images


def verify_runs(images, revision, receipts):
    missing = {(image, baseline) for image in images for baseline in BASELINES}
    for path in receipts:
        run = read(path)
        key = (run["imageID"], run["baselineImage"])
        if (key not in missing or run["synthetic"] is not True or run["revision"] != revision or
                images[key[0]] != run["preview"] or
                set(run) != {"synthetic", "revision", "baselineImage", "preview", "imageID", "passed"}):
            raise ValueError("Unexpected or repeated recovery result")
        steps = run["passed"]
        fingerprint = hashlib.sha256(json.dumps(steps, separators=(",", ":")).encode()).hexdigest()
        if fingerprint != CHECKS or len(steps) != 41:
            raise ValueError("The 41 recovery checkpoints do not match the reviewed procedure")
        missing.remove(key)
    if missing:
        raise ValueError("Missing recovery result")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("revision", help="Full tested Git revision")
    parser.add_argument("folder", type=Path)
    parser.add_argument("inventory", type=Path)
    parser.add_argument("receipts", type=Path, nargs=4)
    args = parser.parse_args()
    try:
        images = verify_files(args.folder, read(args.inventory), args.revision)
        verify_runs(images, args.revision, args.receipts)
    except (OSError, KeyError, ValueError, TypeError, RecursionError) as exc:
        print("Distribution check failed.", str(exc) if type(exc) is ValueError else "Unreadable or invalid metadata.", file=sys.stderr)
        return 1
    print("Consistent", args.revision, "35 files and 41 checks on each of four recovery paths.")
    print("Local consistency only. No signature, independent installation or clinical verification.")
    return 0


if __name__ == "__main__":
    sys.exit(main())
