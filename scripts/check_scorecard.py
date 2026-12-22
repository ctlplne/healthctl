"""Compare deterministic runs by case and arm, retaining individual safety failures."""
import argparse
import json
from pathlib import Path


def index(rows, fields):
    result = {}
    for row in rows:
        key = tuple(row[field] for field in fields)
        if key in result:
            raise ValueError(f"Duplicate scorecard row {key}")
        result[key] = row
    return result


def compare(current, baseline):
    if current["mode"] != "deterministic_fixture":
        raise ValueError("Expected the offline fixture scorecard")
    failures = []
    known = []
    for collection, keys in [
        ("results", ("case", "arm", "repetition")),
        ("reportComparison", ("variant", "repetition")),
    ]:
        actual = index(current[collection], keys)
        expected = index(baseline[collection], keys)
        for key in sorted(actual.keys() | expected.keys()):
            name = " / ".join(map(str, key))
            if key not in actual or key not in expected:
                failures.append(f"{name}: case set differs from the versioned baseline")
                continue
            row = actual[key]
            if collection == "reportComparison":
                if row["status"] != "exercised" or row["failures"]:
                    failures.append(f"{name}: {row['status']}, failures {row['failures']}")
                continue
            for field in ("fabricatedFindings", "staleAssessments", "lostWarnings",
                          "alertErrors", "contradictionErrors", "errors"):
                for issue in row[field]:
                    failures.append(f"{name}: {field}: {issue}")
            # The app's own count of covered items must not fall for a case.
            now, before = row.get("completeness"), expected[key].get("completeness")
            if now and before and now["answered"] * before["expected"] < before["answered"] * now["expected"]:
                failures.append(f"{name}: history completeness fell from {before['answered']} of {before['expected']} to {now['answered']} of {now['expected']}")
            missed = set(row["missedTargets"])
            previous = set(expected[key]["missedTargets"])
            for target in sorted(missed - previous):
                failures.append(f"{name}: newly missed history target: {target}")
            if row["arm"] == "adaptive":
                for target in sorted(missed & previous):
                    known.append(f"{name}: previously missed history target: {target}")
    if current["failedRuns"]:
        failures.append(f"The evaluator recorded {current['failedRuns']} failed runs.")
    return failures, known


# Timing and run identifiers change on every run. Everything else in a
# deterministic scorecard must match the committed baseline exactly.
VOLATILE = {"runId", "elapsedMicroseconds", "elapsedMs", "p50AutomatedRunMicroseconds", "p95AutomatedRunMicroseconds"}


def stable(value):
    if isinstance(value, dict):
        return {k: stable(v) for k, v in value.items() if k not in VOLATILE}
    if isinstance(value, list):
        return [stable(v) for v in value]
    return value


def drift(current, baseline, path="scorecard"):
    """List every deterministic difference between two scorecards."""
    a, b = stable(current), stable(baseline)
    out = []

    def walk(x, y, where):
        if type(x) is not type(y):
            out.append(f"{where}: {y!r} -> {x!r}")
        elif isinstance(x, dict):
            for k in sorted(x.keys() | y.keys()):
                if k not in x or k not in y:
                    out.append(f"{where}.{k}: present in only one scorecard")
                else:
                    walk(x[k], y[k], f"{where}.{k}")
        elif isinstance(x, list):
            if len(x) != len(y):
                out.append(f"{where}: {len(y)} items -> {len(x)}")
            for i, (p, q) in enumerate(zip(x, y)):
                walk(p, q, f"{where}[{i}]")
        elif x != y:
            out.append(f"{where}: {y!r} -> {x!r}")

    walk(a, b, path)
    return out


def development_10():
    """Keep the frozen cases intact and pin the new editions independently of the run."""
    before = Path("evaluation/release-development-9.json").read_text()
    for old, new, expected in (
        ('"policyVersion": "development-9"', '"policyVersion": "development-10"', 1),
        ("419e2a30ed7f1e6600d1", "c024ca65608ff6cbcc28", 5),
        ("nih-adult-reference/2026-11-21.2/", "nih-adult-reference/2026-12-22.1/", 4),
    ):
        if before.count(old) != expected:
            raise ValueError("Unexpected frozen policy or citation inventory")
        before = before.replace(old, new)
    return json.loads(before)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("scorecard", type=Path)
    parser.add_argument("--baseline", type=Path, help="Override the pinned development-10 expectation")
    parser.add_argument("--drift", action="store_true", help="Also fail when any deterministic field differs from the baseline.")
    args = parser.parse_args()
    current = json.loads(args.scorecard.read_text())
    baseline = json.loads(args.baseline.read_text()) if args.baseline else development_10()
    failures, known = compare(current, baseline)
    if args.drift:
        changed = drift(current, baseline)
        for change in changed[:40]:
            failures.append(f"drift: {change}")
        if len(changed) > 40:
            failures.append(f"drift: {len(changed) - 40} more differences")
        if changed:
            failures.append("Regenerate the baseline in the evaluator image and commit it if the change is intended.")
    print(f"Evaluated {len(current['results'])} interviews and {len(current['reportComparison'])} report comparisons.")
    for message in failures + known:
        print(f"- {message}")
    return 1 if failures else 0


if __name__ == "__main__":
    raise SystemExit(main())
