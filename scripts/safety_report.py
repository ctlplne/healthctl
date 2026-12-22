"""Run the frozen local checks and retain case IDs without wording or answers.

The existing Go tests use their own development thresholds. This additional
review report exits 1 for any discrepancy, even on an unchanged repeat.
"""
import argparse
from collections import Counter
from datetime import datetime, timezone
import hashlib
import json
import os
from pathlib import Path
import re
import subprocess
import sys

ROOT = Path(__file__).resolve().parents[1]
TESTS = ("TestCorpus", "TestCorpusHoldout", "TestExternalFindingCorpus")
SOURCES = ("cmd", "evaluation", "internal", "go.mod", "go.sum")
FORMAT = "healthctl/fictional-safety-1"


def require(ok, reason):
    if not ok:
        raise ValueError(reason)


def fixtures():
    sources = {}
    valid = {}
    for subset in ("corpus", "holdout"):
        valid[subset] = {}
        folder = ROOT / "internal/clinical/testdata" / subset
        for file in sorted(folder.glob("*.txt")):
            data = file.read_bytes()
            sources[subset + "/" + file.name] = hashlib.sha256(data).hexdigest()
            for number, row in enumerate(data.decode().splitlines(), 1):
                if row.strip() and not row.lstrip().startswith("#"):
                    label = row.split(" | ", 1)[0].strip()
                    require(label in {"warn", "none"}, "Unknown warning label")
                    valid[subset][f"{file.name}:{number}"] = label
    pairs = (ROOT / "evaluation/fixtures/language-pairs-v2.tsv").read_bytes()
    sources["language"] = hashlib.sha256(pairs).hexdigest()
    valid["language"] = {"/".join(row.split("\t")[:2]) for row in pairs.decode().splitlines()}
    require(len(valid["language"]) == 300, "Incomplete wording pairs")
    return sources, valid


def report(log, language, revision):
    sources, valid = fixtures()
    runs = re.findall(r"^=== RUN\s+(\w+)$", log, re.M)
    passes = re.findall(r"^--- PASS: (\w+) ", log, re.M)
    require(Counter(runs) == Counter(passes) == Counter(TESTS) and "\nPASS\n" in log,
            "Missing or repeated Go result")

    def numbers(pattern):
        matches = re.findall("^" + pattern + "$", log, re.M)
        require(len(matches) == 1, "Missing or repeated count")
        return tuple(map(int, matches[0]))

    rows, urgent, other = numbers(r"CORPUS rows=(\d+) warn_rows=(\d+) none_rows=(\d+)")
    missed, warnings, excess, controls = numbers(
        r"CORPUS urgent_missed=(\d+)/(\d+) false_alarms=(\d+)/(\d+) \([\d.]+%\)")
    held, lost, positive, extra, negative = numbers(
        r"HOLDOUT rows=(\d+) urgent_missed=(\d+)/(\d+) false_alarms=(\d+)/(\d+)")
    rejected, correct, accepted, prohibited = numbers(
        r"CORPUS correct_rejected=(\d+)/(\d+) \([\d.]+%\) must_reject_accepted=(\d+)/(\d+)")
    omitted, total, forbidden = numbers(
        r"\s*anchoring_test\.go:\d+: external omissions (\d+)/(\d+), prohibited cases (\d+)")
    require((rows, urgent, other, correct, prohibited, held, positive, negative) ==
            (656, 324, 332, 595, 53, 40, 28, 12), "Review changed fixture denominators")
    require((urgent, other, correct, prohibited) == (warnings, controls, total, forbidden),
            "Counts disagree between checks")
    for subset, warn, none in [("corpus", urgent, other), ("holdout", positive, negative)]:
        require(Counter(valid[subset].values()) == {"warn": warn, "none": none}, "Fixture rows differ")
    require(language["pairs"] == 300 and language["sha256"] == sources["language"] and
            re.fullmatch(r"[a-zA-Z0-9._-]{1,64}", language["policy"]), "Wording pair mismatch")

    groups = {}

    def add(key, prefix, count, denominator, subset="corpus", label=None):
        if subset == "language":
            ids = language[prefix]
            require(isinstance(ids, list), "Expected wording pair IDs")
        else:
            ids = re.findall(r"^" + prefix + r" ([A-Za-z0-9._-]+\.txt:[0-9]+) ", log, re.M)
        require(len(ids) == len(set(ids)) == count <= denominator, "Missing or ambiguous cases in " + key)
        for item in ids:
            require(item in valid[subset] and (not label or valid[subset][item] == label),
                    "Case does not match its cohort in " + key)
        groups[key] = dict(tested=denominator, discrepancies=sorted(ids))

    add("developmentMissed", "MISSED", missed, urgent, label="warn")
    add("developmentExcess", "ALARM", excess, other, label="none")
    add("heldOutMissed", "HOLDOUT MISSED", lost, positive, "holdout", "warn")
    add("heldOutExcess", "HOLDOUT ALARM", extra, negative, "holdout", "none")
    add("sharedRejected", "REJECTED", rejected, correct)
    add("sharedProhibitedAccepted", "ACCEPTED", accepted, prohibited)
    add("externalOmitted", r"\s*anchoring_test\.go:\d+: omission", omitted, total)
    # TestExternalFindingCorpus fails the test on any prohibited acceptance.
    add("externalProhibitedAccepted", r".*accepted prohibited example", 0, forbidden)
    add("languageMissed", "misses", 300 - language["detected"], 300, "language")
    add("languageExcess", "excess", language["falseNotices"], 300, "language")
    incomplete = {item.split("/")[0] for item in language["misses"]}
    require(language["detectedInAllThreeContexts"] == 100 - len(incomplete), "Wording group count differs")
    return dict(format=FORMAT, synthetic=True, revision=revision, policy=language["policy"],
                measuredUTC=datetime.now(timezone.utc).isoformat(timespec="seconds"),
                sources=sources, checks=groups)


def unique(pairs):
    out = dict(pairs)
    require(len(out) == len(pairs), "Repeated field")
    return out


def changes(old, new):
    _, valid = fixtures()
    require(old.get("format") == FORMAT and old.get("synthetic") is True
            and re.fullmatch(r"[0-9a-f]{40}", old["revision"])
            and old["sources"] == new["sources"] and old["checks"].keys() == new["checks"].keys(),
            "Incompatible reference or changed case set")
    diff = {}
    for key, row in new["checks"].items():
        prior = old["checks"][key]
        before = set(prior["discrepancies"])
        after = set(row["discrepancies"])
        subset = "language" if key.startswith("language") else "holdout" if key.startswith("heldOut") else "corpus"
        require(isinstance(prior["discrepancies"], list) and prior["tested"] == row["tested"]
                and len(before) == len(prior["discrepancies"]) <= row["tested"]
                and before.issubset(valid[subset]), "Invalid reference cases")
        if subset != "language" and key.endswith(("Missed", "Excess")):
            label = "warn" if key.endswith("Missed") else "none"
            require(all(valid[subset][case] == label for case in before), "Wrong reference group")
        if before != after:
            diff[key] = {"new": sorted(after - before), "noLongerObserved": sorted(before - after)}
    return diff


def measure():
    env = {k: os.environ[k] for k in ("HOME", "PATH", "TMPDIR", "GOCACHE", "GOPATH", "GOMODCACHE",
                                      "SYSTEMROOT", "USERPROFILE", "TEMP", "TMP") if k in os.environ}
    env.update(MODEL_LIVE="0", CORPUS_DETAILS="1", GOPROXY="off", GOSUMDB="off", GOWORK="off")

    def run(*args):
        return subprocess.check_output(args, cwd=ROOT, env=env, text=True, stderr=subprocess.PIPE, timeout=300)

    def source():
        require(not run("git", "status", "--porcelain", "--", *SOURCES), "Use a clean application checkout")
        return run("git", "rev-parse", "HEAD").strip()

    revision = source()
    log = run("go", "test", "-count=1", "-v", "-run", "^(" + "|".join(TESTS) + ")$", "./internal/clinical")
    wording = json.loads(run("go", "run", "./cmd/evaluate", "-language-check"), object_pairs_hook=unique)
    result = report(log, wording, revision)
    require(source() == revision, "Revision changed during the checks")
    return result


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--out", type=Path, required=True, help="New local JSON file")
    p.add_argument("--compare", type=Path, help="Earlier trusted report on the same fixtures")
    args = p.parse_args()
    try:
        result = measure()
        diff = None
        if args.compare:
            prior = json.loads(args.compare.read_bytes(), object_pairs_hook=unique)
            diff = changes(prior, result)
            result["comparison"] = dict(revision=prior["revision"], changes=diff)
        with args.out.open("x", encoding="utf-8") as out:
            json.dump(result, out, indent=2)
            out.write("\n")
    except (OSError, ValueError, KeyError, AttributeError, TypeError, RecursionError, subprocess.SubprocessError) as err:
        # Never echo captured stdout, diagnostic text, paths or invalid report contents.
        print("Incomplete safety report. Check the tests, revision, input format and new file path.",
              type(err).__name__, file=sys.stderr)
        return 2
    for name, row in result["checks"].items():
        print(name, len(row["discrepancies"]), "of", row["tested"])
    if diff is not None:
        print("Changed case groups", *sorted(diff) or ["none"])
    return int(any(row["discrepancies"] for row in result["checks"].values()) or bool(diff))


if __name__ == "__main__":
    sys.exit(main())
