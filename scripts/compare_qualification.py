"""Compare retained, synthetic results offline. Never load a model or enable a task."""
import argparse
from hashlib import sha256
import json
import os
from pathlib import Path
import re

if __package__:
    from .analyze_live import analyze, failed
else:
    from analyze_live import analyze, failed


SLOTS = [(variant, form) for variant in ("medgemma-2-e4b", "medgemma-2-26b-a4b")
         for form in ("native", "prompt")]
METADATA = ("platform", "runtime", "hardware", "weightRevision", "templateSHA256",
            "precision", "quantization", "contextTokens", "concurrency", "memoryMiB")
SUMMARY = ("mode", "model", "config", "policy", "versions", "returnedModels", "failures",
           "counts", "assessmentOutcomes", "citationRelations", "taskMeasurements", "arms", "checks")


def fingerprint(data):
    return sha256(data).hexdigest()


def check_build(result, snapshot, revision):
    # An opaque model name or editable top-level revision cannot establish
    # build identity. Use the app's per-call version from every reached case.
    versions = snapshot["versions"]["appVersion"]
    if len(versions) != 1 or not re.fullmatch(r"[0-9]+\.[0-9]+\.[0-9]+\+git\." + revision, versions[0]):
        raise ValueError("Missing or mixed executable versions")
    tasks = []
    for row in result["results"]:
        measured = row.get("taskMeasurements", [])
        if len(measured) != row["modelCalls"] or row["model"] != result["model"]:
            raise ValueError("Model or operation count differs")
        if measured and row.get("appVersion") != versions[0]:
            raise ValueError("Missing case build")
        tasks.extend(measured)
    meters = result.get("reportTasks", []) + result.get("reportComparison", [])
    trials = {group["repetition"] for group in meters if group.get("taskMeasurements")}
    if {row["repetition"] for row in result.get("reportComparison", []) if row["status"] == "exercised"
        and row["variant"] == "opening_only"} - trials:
        raise ValueError("Report operation evidence missing")
    for group in meters:
        tasks.extend(group.get("taskMeasurements", []))
    signatures = {(t["validator"], t["prompt"], t["task"], t["schema"]) for t in tasks
                  if not t.get("failure")}
    if not signatures or any(not all(sig) for sig in signatures):
        raise ValueError("Incomplete task versions")
    if any(t.get("requestedModel") != result["model"] for t in tasks if not t.get("failure")):
        raise ValueError("Unexpected task model")
    return sorted(signatures)


def outcomes(result):
    index = {}
    for row in result["results"]:
        key = (row["case"], row["arm"], row["repetition"])
        index[key] = dict(failed=failed(row), targets=row["keyHistory"], outcome=row["assessmentOutcome"],
                          questions=row["interviewQuestions"], repeated=row["repeatedQuestions"],
                          missedAlerts=row["missedAlertCheckpoints"], extraAlerts=row["excessiveAlertCheckpoints"],
                          omitted=len(row["missedTargets"]), review=len(row["unadjudicatedFindings"]),
                          sourceFlags=len(row["fabricatedFindings"]), elapsedUs=row.get("elapsedMicroseconds"),
                          firstQuestionUs=row.get("timeToFirstQuestionUs"))
    for row in result.get("reportComparison", []):
        key = (row["variant"], "report", row["repetition"])
        index[key] = dict(status=row["status"], failed=bool(row["failures"]),
                          shared=row["disclosedEntries"], outcome=row.get("assessmentOutcome"))
    return index


def compare(fixture, api, expected, revision, repeat, trials):
    if fingerprint(api) != expected or not re.fullmatch("[0-9a-f]{40}", revision):
        raise ValueError("Check frozen baseline and revision")
    reference = json.loads(api)
    mode = reference["mode"]
    if mode == "personal_chatgpt_plan" and reference.get("provider") != "chatgpt":
        raise ValueError("Unexpected personal provider")
    cases = json.loads(fixture)
    base = analyze(cases, reference, repeat=repeat, remote_api=mode == "remote_api")
    if base["checks"]["unevaluated"] or base["checks"]["inconsistent"]:
        raise ValueError("Incomplete remote baseline")
    signatures = check_build(reference, base, revision)
    left = outcomes(reference)
    columns = {v + "/" + f: {"state": "unmeasured"} for v, f in SLOTS}
    manifests = {}
    cases_by_slot = {}
    for variant, form, manifest, data in trials:
        key = variant + "/" + form
        if (variant, form) not in SLOTS or key in cases_by_slot:
            raise ValueError("Unexpected or duplicate comparison")
        plan_owner = manifests.setdefault(manifest, variant)
        if plan_owner != variant:
            raise ValueError("A signed manifest can identify only one variant")
        result = json.loads(data)
        pins = (variant, manifest, expected, revision, form)
        observed = analyze(cases, result, repeat=repeat, local=pins)
        plan = result["qualification"]
        if (observed["policy"] != base["policy"] or observed["versions"]["appVersion"] != base["versions"]["appVersion"]
                or check_build(result, observed, revision) != signatures):
            raise ValueError("Comparison prompt, build, schema, validator or policy changed")
        if (any(not plan.get(k) for k in METADATA) or not re.fullmatch("[0-9a-f]{64}", plan["templateSHA256"])
                or any(type(plan[k]) is not int or plan[k] < 1 for k in ("contextTokens", "concurrency", "memoryMiB"))):
            raise ValueError("Missing plan details")
        cases_by_slot[key] = outcomes(result)
        checks = observed["checks"]
        state = "incomplete" if checks["unevaluated"] or checks["inconsistent"] else "recorded"
        columns[key] = dict(state=state, sourceSHA256=fingerprint(data), manifest=manifest,
                            plan={k: plan[k] for k in METADATA}, **{k:observed[k] for k in SUMMARY})
    rows = []
    for key, outcome in sorted(left.items()):
        rows.append(dict(case=key[0], arm=key[1], trial=key[2], remote=outcome,
                         comparisons={slot: cases_by_slot.get(slot, {}).get(key) for slot in columns}))
    review = base["checks"]["reviewRequired"] or any(
        column["state"] != "recorded" or column["checks"]["reviewRequired"] for column in columns.values())
    return dict(format="healthctl/paired-results-1", revision=revision, fixtureSHA256=fingerprint(fixture),
                baselineSHA256=expected, repetitions=repeat, evaluation=base["evaluation"], corpus=base["corpus"],
                dataset=base["dataset"], taskVersions=signatures, reviewRequired=review,
                remote={k:base[k] for k in SUMMARY}, comparisons=columns, results=rows)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("fixture", type=Path)
    parser.add_argument("remote", type=Path)
    parser.add_argument("--baseline-sha256", required=True)
    parser.add_argument("--revision", required=True)
    parser.add_argument("--repeat", type=int, required=True)
    parser.add_argument("--trial", nargs=4, action="append", default=[],
                        metavar=("VARIANT", "FORMAT", "MANIFEST_SHA256", "FILE"))
    parser.add_argument("--out", type=Path, required=True)
    args = parser.parse_args()
    try:
        trials = [(v, f, m, Path(file).read_bytes()) for v, f, m, file in args.trial]
        result = compare(args.fixture.read_bytes(), args.remote.read_bytes(), args.baseline_sha256,
                         args.revision, args.repeat, trials)
        data = json.dumps(result, allow_nan=False, indent=2) + "\n"
        with os.fdopen(os.open(args.out, os.O_CREAT | os.O_EXCL | os.O_WRONLY, 0o600), "w") as out:
            out.write(data)
    except (OSError, ValueError, TypeError, KeyError, AttributeError, OverflowError):
        parser.error("Check frozen files, digests, revisions, scopes, measurements and fresh private output path.")
    for slot, column in result["comparisons"].items():
        print(slot, column["state"])
    print(len(result["results"]), "reference rows. Review all incidents separately. No task approval.")
    return int(result["reviewRequired"])


if __name__ == "__main__":
    raise SystemExit(main())
