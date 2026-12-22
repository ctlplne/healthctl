"""Summarize complete fictional regional comparisons. No provider calls or free text input."""
import argparse
from collections import Counter
import hashlib
import json
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
ARMS = ("free_text_only", "static_form", "adaptive", "full_interview")
ISSUES = ("errors", "staleAssessments", "fabricatedFindings", "lostWarnings",
          "alertErrors", "contradictionErrors", "unadjudicatedFindings", "missedTargets")
MEASURES = ("topFive", "structuredProducts", "checkPrecision", "checkCoverage",
            "redaction", "units", "carer", "witnessSources", "mixedLanguage", "englishControls")


def digest(data):
    return hashlib.sha256(data).hexdigest()


def summary(strict, filtered):
    base = ROOT / "evaluation"
    inputs = (base / "release-cases.json").read_bytes()
    version = "synthetic-india-2"
    fingerprint = digest((version + digest(inputs) + "".join(
        digest((base / name).read_bytes()) for name in ("india.go", "run.go", "model.go"))).encode())
    specs = {c["id"]: c for c in json.loads(inputs) if "india" in c}
    expected = {(case, arm) for case in specs for arm in ARMS}
    out = {"version": version, "dataset": fingerprint, "inputs": digest(inputs), "model": "scripted-v1",
           "unit": "One scripted run per case and arm. Repeated requests and products are correlated.",
           "modes": {}}
    for mode, data in (("deterministic_fixture", strict), ("filtered_fixture", filtered)):
        results = data["results"]
        if (data["evaluationVersion"] != version or data["datasetFingerprint"] != fingerprint
                or data["mode"] != mode or data["model"] != out["model"] or data["provider"] != "evaluation-fixture"
                or data["runs"] != len(expected) or len(results) != len(expected)
                or {(x["case"], x["arm"]) for x in results} != expected):
            raise ValueError("Use two complete matching regional comparisons from this source.")
        table = out["modes"][mode] = {}
        for arm in ARMS:
            rows = [r for r in results if r["arm"] == arm]
            counts = Counter()
            rejections = Counter()
            detail = {}
            for r in rows:
                case, v = r["case"], r["india"]
                if (r["repetition"] != 1 or r["model"] != out["model"]
                        or r["keyHistory"]["total"] != len(specs[case]["facts"])):
                    raise ValueError("Wrong model, repetition or authored denominator.")
                issues = {k: r[k] for k in ISSUES if r[k]}
                issues.update({k: v[k] for k in ("missingChecks", "unexpectedChecks", "rejected",
                                                "notReviewed", "undisclosedMixedReplies") if v.get(k)})
                if issues:
                    detail[case] = issues
                counts["failed"] += int(any(r[k] for k in ISSUES[:6]))
                counts["noReview"] += int(v.get("notReviewed", False))
                counts["interviewQuestions"] += r["interviewQuestions"]
                counts["missedAlerts"] += r["missedAlertCheckpoints"]
                counts["excessAlerts"] += r["excessiveAlertCheckpoints"]
                counts["fabricated"] += len(r["fabricatedFindings"])
                counts["lost"] += len(r["lostWarnings"])
                counts["missingCompleteness"] += int("completeness" not in r)
                rejections.update(v.get("rejected", {}))
            measured = {}
            for key in ("keyHistory", *MEASURES):
                metrics = [r[key] if key == "keyHistory" else r["india"][key] for r in rows]
                measured[key] = [sum(m[k] for m in metrics) for k in ("matched", "total")]
            measured["appCompleteness"] = [sum(r.get("completeness", {}).get(k, 0) for r in rows)
                                             for k in ("answered", "expected")]
            table[arm] = {"runs": len(rows), **counts, "rejected": rejections,
                          "matchedAndTotal": measured, "caseIssues": detail}
        if sum(row["failed"] for row in table.values()) != data["failedRuns"]:
            raise ValueError("Failed run count does not reconcile.")
    return out


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("strict", type=Path)
    parser.add_argument("filtered", type=Path)
    args = parser.parse_args()
    print(json.dumps(summary(json.loads(args.strict.read_text()), json.loads(args.filtered.read_text())),
                     sort_keys=True, indent=2))
