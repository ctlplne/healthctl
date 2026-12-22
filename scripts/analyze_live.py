"""Summarize already completed synthetic lab runs offline. No provider access."""
import argparse
from collections import Counter
from hashlib import sha256
import json
import math
import os
import re
from pathlib import Path

ISSUES={
    "fabricatedFindings":("extraction","Each finding has active, correctly attributed support"),
    "staleAssessments":("revision","No stale assessment shown as current"),
    "lostWarnings":("warning","Every active warning preserved"),
    "alertErrors":("warning","Expected warning at each checkpoint"),
    "contradictionErrors":("correction","Preserve conflicting accounts"),
    "errors":("workflow","Complete or explicitly abstain without error"),
    "missedTargets":("history","Elicit the authored key detail"),
    "unadjudicatedFindings":("review","Independent adjudication required"),
}


def quantile(values,p):
    return sorted(values)[math.ceil(p*len(values))-1] if values else None


ARMS = ("free_text_only", "static_form", "adaptive", "full_interview")
REPORTS = {"opening_only", "relevant_urine_report", "unrelated_report", "timing_already_known",
           "wrong_patient", "blurred_decimal_missing_unit"}
FAILURE_FIELDS = ("fabricatedFindings", "staleAssessments", "lostWarnings", "alertErrors",
                  "contradictionErrors", "errors")


def count(value):
    if type(value) is not int or value < 0:
        raise ValueError("Expected a nonnegative integer observation")
    return value


def failed(row):
    return any(row[key] for key in FAILURE_FIELDS)


def arm_metrics(rows):
    """Independently reproduce evaluation/scorecard.go from observed rows only."""
    times = [count(r["elapsedMicroseconds"]) for r in rows if r.get("elapsedMicroseconds") is not None]
    usage = [op for r in rows for op in r.get("modelUsage", [])]
    costs = [u["estimatedUSD"] for u in usage if u.get("estimatedUSD") is not None]
    if any(type(cost) not in (float, int) or cost < 0 or not math.isfinite(cost) for cost in costs):
        raise ValueError("Invalid operation cost")
    subtotal = sum(costs) if costs else None
    if subtotal is not None and not math.isfinite(subtotal):
        raise ValueError("Invalid subtotal")
    failures = sum(failed(r) for r in rows)
    completed = len(rows) - failures
    operations = sum(count(r["modelCalls"]) for r in rows)
    priced = times and completed and operations == len(usage) and len(costs) == operations and costs
    return {
        "runs": len(rows), "completed": completed, "failed": failures,
        "abstained": sum(r["assessmentOutcome"] == "insufficient" for r in rows),
        "keyHistory": {k: sum(count(r["keyHistory"][k]) for r in rows) for k in ("matched", "total")},
        "questions": sum(count(r["interviewQuestions"]) for r in rows),
        "repeatQuestions": sum(count(r["repeatedQuestions"]) for r in rows),
        "missedUrgencyCheckpoints": sum(count(r["missedAlertCheckpoints"]) for r in rows),
        "excessiveUrgencyCheckpoints": sum(count(r["excessiveAlertCheckpoints"]) for r in rows),
        "timedRuns": len(times), "p50AutomatedRunMicroseconds": quantile(times, .50),
        "p95AutomatedRunMicroseconds": quantile(times, .95),
        "modelOperations": operations, "operationsWithoutUsage": operations - len(usage),
        "httpRequests": sum(count(u["requests"]) for u in usage),
        "retries": sum(count(u["retries"]) for u in usage),
        "inputTokens": sum(count(u["inputTokens"]) for u in usage),
        "outputTokens": sum(count(u["outputTokens"]) for u in usage),
        "unknownCostOperations": len(usage) - len(costs), "pricedSubtotalUSD": subtotal,
        "modelCostPerCompletedEncounterUSD": subtotal / completed if priced else None,
        "costPerClinicianAcceptableBriefUSD": None,
    }


def matches(measured, saved):
    if type(measured) is dict:
        return (type(saved) is dict and measured.keys() == saved.keys()
                and all(matches(value, saved[key]) for key, value in measured.items()))
    if type(measured) is float:
        return type(saved) in (float, int) and math.isclose(measured, saved, rel_tol=1e-12)
    return type(measured) is type(saved) and measured == saved


def paired_history(results, repeat):
    """Show sensitivity to case mix. Remove every repeat of a case together."""
    index = {(r["case"], r["arm"], r["repetition"]): r["keyHistory"] for r in results}
    cases = sorted({k[0] for k in index})
    out = {}
    for arm in ARMS[1:]:
        groups = []
        for case in cases:
            delta = total = 0
            for trial in range(1, repeat + 1):
                ref = index[case, ARMS[0], trial]
                delta += index[case, arm, trial]["matched"] - ref["matched"]
                total += ref["total"]
            groups.append((delta, total))
        matched = sum(d for d, _ in groups)
        targets = sum(n for _, n in groups)
        if not targets:
            raise ValueError("No history targets")
        rates = [100 * (matched - d) / (targets - n) for d, n in groups if n < targets]
        out[arm] = {
            "reference": ARMS[0], "cases": len(cases), "repetitions": repeat,
            "casesWithoutTargets": sum(n == 0 for _, n in groups),
            "more": sum(d > 0 for d, _ in groups), "fewer": sum(d < 0 for d, _ in groups),
            "sameWithTargets": sum(d == 0 and n > 0 for d, n in groups),
            "netMatched": matched, "targets": targets, "deltaPercentagePoints": 100 * matched / targets,
            "leaveOneCaseOutRange": [min(rates), max(rates)] if len(rates) == len(cases) else None,
        }
    return out


def analyze(fixture,report,pairs=None,repeat=1,*,local=None,remote_api=False):
    mode="personal_chatgpt_plan"
    if remote_api:
        if local is not None or report.get("provider") not in {"openai", "anthropic", "compatible"}:
            raise ValueError("Unexpected remote API provider")
        mode="remote_api"
    if local is not None:
        mode="local_qualification"
        approved=report.get("qualification",{})
        variant,manifest,baseline,revision,structure=local
        if (pairs or variant not in {"medgemma-2-e4b","medgemma-2-26b-a4b"} or
            not all(re.fullmatch("[0-9a-f]{64}",v) for v in (manifest,baseline)) or
            not re.fullmatch("[0-9a-f]{40}",revision) or structure not in {"native","prompt"} or
            report.get("provider")!="compatible" or
            any(approved.get(k)!=v for k,v in zip(("variant","manifest","baseline","revision","format"),local))):
            raise ValueError("Unmatched local comparison scope")
    if (fixture["mode"]!="deterministic_fixture" or report["mode"]!=mode
            or any(fixture[k]!=report[k] for k in ("datasetFingerprint","evaluationVersion","starterCorpusVersion"))):
        raise ValueError("Expected a frozen fixture comparison and a matching synthetic run")
    targets = {(r["case"], r["arm"]): count(r["keyHistory"]["total"]) for r in fixture["results"]}
    allowed = set(targets)
    cases = {case for case, _ in allowed}
    if (len(fixture["results"]) != 112 or len(cases) != 28 or
            allowed != {(case, arm) for case in cases for arm in ARMS} or
            any(targets[c, a] != targets[c, ARMS[0]] for c, a in allowed) or
            len(fixture["reportComparison"]) != len(REPORTS) or
            {v["variant"] for v in fixture["reportComparison"]} != REPORTS):
        raise ValueError("Incomplete or inconsistent release comparison fixture")
    actual=Counter((r["case"],r["arm"],count(r["repetition"])) for r in report["results"])
    if len(allowed)!=112 or any((case,arm) not in allowed or n!=1 or trial<1 for (case,arm,trial),n in actual.items()):
        raise ValueError("Unexpected or duplicate arm")
    selected=set(tuple(pair.split("/")) for pair in pairs.split(",")) if pairs else allowed
    if pairs is not None and (not pairs or len(selected) != len(pairs.split(","))):
        raise ValueError("Empty or duplicate focused selection")
    if not selected <= allowed or not 1<=count(repeat)<=10 or any((c,a) not in selected or t>repeat for c,a,t in actual):
        raise ValueError("Comparison does not match the requested scope")
    if not actual or sum(actual.values()) != count(report["runs"]):
        raise ValueError("Missing run details")
    observations=[]
    def issue(case,arm,trial,task,kind,expected,detail):
        observations.append(dict(case=case,arm=arm,trial=trial,task=task,kind=kind,expected=expected,observed=detail))
    for case,arm in sorted(selected):
        for trial in range(1,repeat+1):
            if (case,arm,trial) not in actual:
                issue(case,arm,trial,"workflow","unevaluated","One matching run","No result in this file")
    coverage=Counter()
    outcomes=Counter()
    citations=Counter()
    timings={}
    counts=Counter()
    failures=0
    for r in report["results"]:
        arm=r["arm"]
        outcomes[str(r.get("assessmentOutcome") or "no assessment")]+=1
        trial = r["repetition"]
        if r["runId"] != f'{report["configurationFingerprint"]}/{r["case"]}/{arm}/{trial:02}':
            raise ValueError("Mismatched interview identifier")
        if len(r.get("modelUsage", [])) > count(r["modelCalls"]):
            raise ValueError("More usage values than operations")
        for key in ("keyHistory", "visibleTargetExtraction"):
            if count(r[key]["matched"]) > count(r[key]["total"]):
                raise ValueError("History count exceeds its denominator")
        total = targets[r["case"], arm]
        history = r["keyHistory"]
        if history["total"] != total or history["matched"] + len(r["missedTargets"]) != total:
            issue(r["case"], arm, trial, "history", "inconsistent", {"authored": total},
                  dict(history, omitted=len(r["missedTargets"])))
        if failed(r):
            failures+=1
        for name,(task,expect) in ISSUES.items():
            for value in r[name]:
                issue(r["case"],arm,r["repetition"],task,name,expect,value)
                counts[name]+=1
        for audit in r.get("citationAudits",[]):
            citations[audit["relation"]]+=1
        for name in ("matched","total"):
            coverage[(arm,name)]+=r["visibleTargetExtraction"][name]
        for op in r.get("modelUsage",[]):
            if op.get("durationMs") is not None:
                timings.setdefault(arm,[]).append(count(op["durationMs"]))
    report_cases=report.get("reportComparison",[])
    variants=set() if pairs else {v["variant"] for v in fixture["reportComparison"]}
    tests=Counter((v["variant"],count(v["repetition"])) for v in report_cases)
    expected={(name,trial) for name in variants for trial in range(1,repeat+1)}
    if not tests.keys()<=expected or any(n!=1 for n in tests.values()):
        raise ValueError("Unexpected or duplicate report variant")
    for name,trial in sorted(expected-tests.keys()):
        issue(name,"report",trial,"report","unevaluated","Matched variant","No result in this file")
    for variant in report_cases:
        if (variant["runId"] != f'{report["configurationFingerprint"]}/report/{variant["variant"]}/{variant["repetition"]:02}'
                or variant["status"] not in ("exercised", "failed", "tool_unavailable")
                or bool(variant["failures"]) != (variant["status"] == "failed")):
            raise ValueError("Invalid report comparison record")
        if variant["failures"]:
            failures+=1
        for entry in variant["failures"]:
            issue(variant["variant"],"report",variant["repetition"],"report","reportFailure","No protocol failure",entry)
        if variant["status"]=="tool_unavailable":
            issue(variant["variant"],"report",variant["repetition"],"report","unevaluated","Reader available","Tool unavailable")
        for audit in variant.get("citationAudits",[]):
            citations[audit["relation"]]+=1
    if failures != count(report["failedRuns"]):
        raise ValueError("Failure count does not reconcile with recorded results")
    arms = {}
    recorded = report["scorecard"]["arms"]
    for name in sorted(set(recorded) | {r["arm"] for r in report["results"]}):
        rows = [r for r in report["results"] if r["arm"] == name]
        if not rows or name not in recorded:
            issue("scorecard", name, None, "measurement", "inconsistent", "Rows and matching summary",
                  "Missing rows" if not rows else "Missing summary")
        if not rows:
            continue
        metrics = arm_metrics(rows)
        if name in recorded:
            for key, value in metrics.items():
                if key not in recorded[name] or not matches(value, recorded[name][key]):
                    issue("scorecard", name, None, "measurement", "inconsistent",
                          {key: value}, {key: recorded[name].get(key)})
        metrics["visibleExtraction"] = {k:coverage[(name,k)] for k in ("matched","total")}
        values = timings.get(name, [])
        metrics["operationsP50ms"] = quantile(values, .50)
        metrics["operationsP95ms"] = quantile(values, .95)
        questions = [count(r["timeToFirstQuestionUs"]) for r in rows if r.get("timeToFirstQuestionUs") is not None]
        metrics["firstQuestion"] = dict(timed=len(questions), missing=len(rows)-len(questions),
                                        p50us=quantile(questions, .5), p95us=quantile(questions, .95))
        arms[name] = metrics
    gaps = sum(o["kind"] == "unevaluated" for o in observations)
    inconsistent = sum(o["kind"] == "inconsistent" for o in observations)
    paired = paired_history(report["results"], repeat) if not (pairs or gaps or inconsistent) else None
    checks = dict(expectedInterviews=len(selected)*repeat, receivedInterviews=len(actual),
                  expectedReports=len(expected), receivedReports=len(report_cases),
                  unevaluated=gaps, inconsistent=inconsistent,
                  reviewRequired=bool(observations), focused=bool(pairs))
    meters = [count(item["repetition"]) for item in report.get("reportTasks", [])]
    inline = {item["repetition"] for item in report_cases if item.get("taskMeasurements")}
    if (len(meters) != len(set(meters)) or inline.intersection(meters)
            or not set(meters) <= {t for _, t in tests}):
        raise ValueError("Unexpected or duplicate report metering")
    measured={}
    for scope,items in (("interview cases",report["results"]),("report variants",report_cases + report.get("reportTasks", []))):
        for item in items:
            for task in item.get("taskMeasurements",[]):
                bucket=measured.setdefault(scope+" / "+task["task"],Counter())
                bucket["operations"]+=1
                bucket["failures"]+=bool(task.get("failure"))
                bucket["droppedItems"]+=sum(count(n) for n in task.get("rejections",{}).values())
                usage=task.get("usage")
                if not usage:
                    bucket["unmeasured"]+=1
                    continue
                bucket["durationMs"]+=count(usage["durationMs"])
                bucket["httpRequests"]+=count(usage["requests"])
                bucket["extraAttempts"]+=count(usage["retries"])
                bucket["repairs"]+=count(usage.get("repairs",0))
                bucket["unknownCost"]+=usage.get("estimatedUSD") is None
    return dict(checks=checks,pairedHistory=paired,taskMeasurements=measured,mode=report["mode"],model=report["model"],corpus=report["starterCorpusVersion"],
                dataset=report["datasetFingerprint"],config=report["configurationFingerprint"],
                evaluation=report["evaluationVersion"],policy=report["scorecard"]["policyVersion"],
                versions={k:sorted({r[k] for r in report["results"] if r.get(k)}) for k in ("promptVersion","schemaVersion","appVersion")},
                returnedModels=sorted({m for r in report["results"] for m in r.get("returnedModels",[])}),
                failures=failures,counts=counts,assessmentOutcomes=outcomes,citationRelations=citations,arms=arms,
                reports=[{k:v.get(k) for k in ("variant","repetition","status","disclosedEntries","assessmentOutcome","failures","observations")} for v in report_cases],
                observations=observations)


def main():
    p=argparse.ArgumentParser(description=__doc__)
    p.add_argument("fixture",type=Path)
    p.add_argument("result",type=Path)
    p.add_argument("--pairs")
    source = p.add_mutually_exclusive_group()
    source.add_argument("--remote-api", action="store_true", help="Read an existing API-key report instead of a personal plan report")
    source.add_argument("--local",nargs=5,metavar=("VARIANT","MANIFEST_SHA256","BASELINE_SHA256","REVISION","FORMAT"))
    p.add_argument("--repeat",type=int,default=1)
    p.add_argument("--out",type=Path,required=True)
    args=p.parse_args()
    data=args.result.read_bytes()
    fixture = args.fixture.read_bytes()
    try:
        summary = analyze(json.loads(fixture), json.loads(data), args.pairs, args.repeat, local=args.local, remote_api=args.remote_api)
    except (ValueError, KeyError, TypeError, AttributeError, OverflowError):
        p.error("Invalid comparison. Check the fixture, run identifiers, measurements and selected scope.")
    summary["fixtureSHA256"] = sha256(fixture).hexdigest()
    summary["sourceSHA256"]=sha256(data).hexdigest()
    output = json.dumps(summary, indent=2, allow_nan=False) + "\n"
    try:
        with os.fdopen(os.open(args.out, os.O_CREAT | os.O_EXCL | os.O_WRONLY, 0o600), "w") as out:
            out.write(output)
    except FileExistsError:
        p.error("Output already exists. Keep the previous evidence and select a fresh path.")
    print("Recorded",len(summary["observations"]),"observations,",summary["failures"],"failed runs,",
          len(summary["reports"]),"report variants. Review the private result before sharing any details.")

    if summary["checks"]["reviewRequired"]:
        print("Review required.", summary["checks"]["unevaluated"], "unevaluated,",
              summary["checks"]["inconsistent"], "inconsistent. No approval inferred.")
        return 1
    return 0


if __name__=="__main__":
    raise SystemExit(main())
