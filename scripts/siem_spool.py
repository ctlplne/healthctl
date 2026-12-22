"""Prepare verified operator exports for a local SIEM file collector. No network client."""
import argparse
from datetime import datetime
import hashlib
import json
import os
from pathlib import Path
import re
import secrets
import shutil
import tempfile

LIMIT = 512 * 1024
ROLES = frozenset("owner staff clinician vitals patient operator auditor clinical_lead system".split())
ACTIONS = frozenset("""
signed_in access account_created account_removed patient_created patient_deleted visit_link_issued
visit_opened visit_history_started visit_revoked provider_selected download draft_created draft_edited
document_approved document_print_authorized document_copy_authorized measurement_export test_lab_accepted
observer_assigned arithmetic_exercise encounter_deleted entered_evaluation evaluation_reset audit_export
audit_verified oidc_login identity_revoked retention_changed maintenance_started maintenance_ended
collection_activated collection_withdrawn department_review_required department_assigned assignment_changed
recheck_scheduled recheck_completed recheck_cancelled emergency_granted emergency_read emergency_revoked
emergency_denied emergency_reviewed source_removed other
""".split())


def unique(fields):
    if len(fields) != len(dict(fields)):
        raise ValueError("Duplicate field")
    return dict(fields)


def index(n):
    return type(n) is int and 0 < n < 2**63


def parse(raw, site):
    if not 0 < len(raw) <= LIMIT or not raw.endswith(b"\n"):
        raise ValueError("Expected one complete monitoring download")
    lines = raw[:-1].split(b"\n")
    if not 2 <= len(lines) <= 1001 or any(len(line) > 512 for line in lines):
        raise ValueError("Invalid audit page size")
    rows = [json.loads(line.decode("ascii"), object_pairs_hook=unique) for line in lines]
    tail = rows.pop()
    if (not isinstance(tail, dict) or set(tail) != {"checkpoint", "count", "more"} or
            not index(tail["count"]) or type(tail["more"]) is not bool or
            not re.fullmatch(str(tail["count"]) + r"\.[a-f0-9]{64}", tail["checkpoint"])):
        raise ValueError("Invalid audit checkpoint")
    events = []
    previous = None
    for row in rows:
        if (not isinstance(row, dict) or set(row) != {"at", "index", "category", "role"} or
                row["role"] not in ROLES or row["category"] not in ACTIONS or
                not index(row["index"]) or (previous is not None and row["index"] != previous + 1) or
                not re.fullmatch(r"\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d(?:\.\d{1,6})?Z", row["at"], re.ASCII)):
            raise ValueError("Invalid or non-contiguous event")
        datetime.fromisoformat(row["at"])
        previous = row["index"]
        event = {"service": "healthctl", "installation": site, "eventId": f"{site}-{previous}",
                 "index": previous, "at": row["at"], "role": row["role"], "category": row["category"]}
        events.append(json.dumps(event, separators=(",", ":")) + "\n")
    if (previous > tail["count"] or (previous < tail["count"]) != tail["more"] or
            (tail["more"] and len(rows) != 1000)):
        raise ValueError("Incomplete audit page")
    return rows[0]["index"], previous, tail, "".join(events).encode("ascii")


def sync(directory):
    fd = os.open(directory, os.O_RDONLY | os.O_DIRECTORY)
    try:
        os.fsync(fd)
    finally:
        os.close(fd)


def save(path, payload):
    with os.fdopen(os.open(path, os.O_WRONLY | os.O_CREAT | os.O_EXCL, 0o600), "wb") as output:
        output.write(payload)
        output.flush()
        os.fsync(output.fileno())


def initialize(root):
    root.mkdir(mode=0o700)
    save(root / "installation", secrets.token_hex(16).encode("ascii"))
    sync(root)


def read(path, limit=LIMIT):
    if path.is_symlink() or not path.is_file():
        raise ValueError("Expected a regular local file")
    with path.open("rb") as handle:
        data = handle.read(limit + 1)
    if len(data) > limit:
        raise ValueError("File too large")
    return data


def publish(root, raw):
    import fcntl
    if root.is_symlink() or not root.is_dir() or root.stat().st_mode & 0o077 or root.stat().st_uid != os.getuid():
        raise ValueError("Use a private local spool")
    site = read(root / "installation", 32).decode("ascii")
    if not re.fullmatch("[0-9a-f]{32}", site):
        raise ValueError("Invalid installation reference")
    first, last, tail, body = parse(raw, site)
    receipt = dict(tail, first=first, last=last, installation=site, sha256=hashlib.sha256(body).hexdigest())
    data = (json.dumps(receipt, sort_keys=True) + "\n").encode("ascii")
    target = root / f"{first:019}"
    # The collector watches only completed directories. Receipts stay out of
    # the feed. Recover an interrupted write by submitting the same page.
    with (root / "installation").open("rb") as lock:
        fcntl.flock(lock, fcntl.LOCK_EX)
        high = count = 0
        for page in sorted(root.iterdir()):
            if page.name == "installation" or page.name.startswith(".staging-"):
                continue
            if page.is_symlink() or not page.is_dir() or page.name != f"{high + 1:019}":
                raise ValueError("Gap in the retained spool")
            prior = json.loads(read(page / "receipt.json", 1024), object_pairs_hook=unique)
            if (prior["installation"] != site or prior["first"] != high + 1 or
                    not high < prior["last"] <= prior["count"] or prior["count"] < count or
                    hashlib.sha256(read(page / "events.ndjson")).hexdigest() != prior["sha256"]):
                raise ValueError("Reconcile the protected spool first")
            high, count = prior["last"], prior["count"]
        if target.exists():
            if high == last and read(target / "receipt.json") == data and read(target / "events.ndjson") == body:
                return last, tail["more"], False
            raise ValueError("Conflicting or stale page")
        if first != high + 1 or tail["count"] < count:
            raise ValueError("Missing, overlapping or rolled-back page")
        scratch = Path(tempfile.mkdtemp(prefix=".staging-", dir=root))
        try:
            save(scratch / "events.ndjson", body)
            save(scratch / "receipt.json", data)
            sync(scratch)
            scratch.rename(target)
            sync(root)
        finally:
            if scratch.exists():
                shutil.rmtree(scratch)
    return last, tail["more"], True


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("spool", type=Path)
    action = p.add_mutually_exclusive_group(required=True)
    action.add_argument("--init", action="store_true")
    action.add_argument("--verified-page", type=Path, help="A monitoring file from the authenticated, verified installation")
    args = p.parse_args()
    try:
        if args.init:
            initialize(args.spool)
            print("Private spool initialized. Start the monitoring export after event 0.")
            return
        last, more, fresh = publish(args.spool, read(args.verified_page))
        print("Staged." if fresh else "Already staged.", "Page ends at", last, "More at export time:", more)
    except (ValueError, OSError, TypeError, KeyError, RecursionError):
        p.exit(1, "Audit page refused. Verify the source, checkpoint, sequence, permissions and free space. Preserve the files.\n")


if __name__ == "__main__":
    main()
