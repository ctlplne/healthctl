"""Offline scoring of one preregistered Section 14 cohort. No data collection or approval."""
import argparse
from collections import Counter
import hashlib
import json
from pathlib import Path
import re
import secrets
from statistics import median

TASKS = {
    "personal": "download install practice connect review correct brief export return restore",
    "partner": "isolate setup phone clinician replace compare report reset",
    "clinical": "configure scope review reconcile evidence draft handoff correct return",
    "enterprise": "provision identity routing connector delegate operate upgrade deploy restore rollback exit",
}
SIZES = dict(personal=10, partner=3, clinical=10, enterprise=2)
PLATFORMS = dict(personal=("macos-arm64", "windows-amd64"),
                 partner=("clinic",), clinical=("practice",),
                 enterprise=("linux-arm64", "linux-amd64", "kubernetes"))
EVENTS = "warning claim disclosure record duplicate stale loss".split()
HELP = "hint unpublished credentials fix prepared".split()
CHECKS = "experimental limits warning destination retention".split()
VERDICTS = ("yes", "no", "unobserved")
VERSION = "independent-operation/1"


def require(ok, field):
    if not ok:
        raise ValueError("Invalid or inconsistent " + field)


def integer(value):
    return type(value) is int and value >= 0


def exact(obj, fields):
    require(type(obj) is dict and obj.keys() == set(fields), "fields")


def unique(pairs):
    obj = dict(pairs)
    require(len(obj) == len(pairs), "duplicate field")
    return obj


def read(path):
    with path.open(encoding="utf-8") as stream:
        return json.load(stream, object_pairs_hook=unique)


def issue(audience, platform, scope, practice=True):
    """The private scope sheet fixes binaries, instructions, language, hardware and routing."""
    require(platform in PLATFORMS[audience], "platform")
    require(re.fullmatch("[0-9a-f]{64}", scope), "scope SHA-256")
    slots = []
    for _ in range(SIZES[audience]):
        slot = {"unit": secrets.token_hex(12)}
        if audience == "clinical":
            slot["practice"] = None
        if audience == "enterprise":
            slot.update(operator=secrets.token_hex(12), successor=secrets.token_hex(12),
                        day=None, recoveryLimit=None, lossLimit=None)
        slots.append(slot)
    return dict(version=VERSION, audience=audience, platform=platform, rehearsal=practice,
                scope=scope, cohort=secrets.token_hex(12), slots=slots)


def form(audience):
    return dict(outcome=None, publicOnly=None, unfamiliar=None, clean=None, help=[], events=[],
                tasks={task: None for task in TASKS[audience].split()}, prerequisites=None,
                elapsed=None, waiting=None, retries=None, firstObstacle=None, edits=None, errors=None,
                understanding=dict.fromkeys(CHECKS, "unobserved"), recovery="unobserved",
                recoverySeconds=None, lossSeconds=None, secondOperator=None, owner=None, disposition=None, evidence=None)


def plan_digest(plan):
    # Match the digest printed by the first worksheet version. Key order
    # and whitespace may change when a coordinator opens and saves the plan.
    return hashlib.sha256(json.dumps(plan, sort_keys=True).encode()).hexdigest()


def scoped_plan(folder, sheet):
    plan = read(folder / "plan.json")
    require(hashlib.sha256(sheet.read_bytes()).hexdigest() == plan["scope"], "scope sheet")
    return plan


def freeze(folder, sheet, receipt):
    plan = scoped_plan(folder, sheet)
    results = read(folder / "results.json")
    assess(plan, results, set())
    require(all(value is None for value in results.values()), "observations before freeze")
    if plan["audience"] == "clinical":
        require({row["practice"] for row in plan["slots"]} == {"solo", "staffed"}, "practice mix")
    # The custodian keeps this file independently. A digest checks agreement
    # with that copy, never who made it or whether participation was approved.
    with receipt.open("x", encoding="ascii") as out:
        print(plan_digest(plan), file=out)


def review(folder, sheet, receipt, seen):
    plan = scoped_plan(folder, sheet)
    require(receipt.read_text(encoding="ascii").splitlines() == [plan_digest(plan)], "frozen plan")
    return assess(plan, read(folder / "results.json"), seen)


def assess(plan, results, seen):
    exact(plan, "version audience platform rehearsal scope cohort slots".split())
    a = plan["audience"]
    require(plan["version"] == VERSION and a in TASKS and type(plan["rehearsal"]) is bool, "protocol")
    require(plan["platform"] in PLATFORMS[a] and re.fullmatch("[0-9a-f]{64}", plan["scope"]), "scope")
    require(type(plan["slots"]) is list and len(plan["slots"]) == SIZES[a], "denominator")
    require(re.fullmatch("[0-9a-f]{24}", plan["cohort"]) and plan["cohort"] not in seen, "cohort reuse")
    seen.add(plan["cohort"])
    expected = set()
    for slot in plan["slots"]:
        fields = ["unit"]
        if a == "clinical":
            fields += ["practice"]
            require(slot.get("practice") in ("solo", "staffed"), "practice type")
        if a == "enterprise":
            fields += ["operator", "successor", "day", "recoveryLimit", "lossLimit"]
            require(all(integer(slot.get(k)) for k in fields[-3:]) and
                    0 < slot["day"] <= 86400 and slot["recoveryLimit"] > 0, "site targets")
        exact(slot, fields)
        for code in ("unit", "operator", "successor"):
            if code in slot:
                value = slot[code]
                require(re.fullmatch("[0-9a-f]{24}", value) and value not in seen, "unit or operator reuse")
                seen.add(value)
        expected.add(slot["unit"])
    exact(results, expected)
    counts = Counter()
    durations, brief, findings, practices = [], [], [], set()
    for index, slot in enumerate(plan["slots"]):
        r = results[slot["unit"]]
        if r is None:
            counts["missing"] += 1
            continue
        exact(r, form(a))
        require(r["outcome"] in ("finished", "failed", "abandoned", "stopped"), "outcome")
        for key, allowed in (("events", EVENTS), ("help", HELP)):
            require(type(r[key]) is list and set(r[key]) <= set(allowed) and
                    len(set(r[key])) == len(r[key]), key)
        require(not r["events"] or r["outcome"] == "stopped", "stop after incident")
        require(all(type(r[k]) is bool for k in ("clean", "unfamiliar", "publicOnly")), "setup")
        require(r["owner"] in ("engineering", "clinical", "privacy", "site", "operations")
                and r["disposition"] in ("review", "retest", "investigate", "recorded")
                and re.fullmatch("[0-9a-f]{64}", r["evidence"]), "follow-up")
        tasks = r["tasks"]
        exact(tasks, TASKS[a].split())
        exact(r["understanding"], CHECKS)
        require(all(value in VERDICTS for value in [r["recovery"], *r["understanding"].values()]), "observation")
        require(r["firstObstacle"] in [*tasks, "none", "discovery", "prerequisites", "other"], "obstacle")
        require(all(integer(r[k]) for k in ("elapsed", "waiting", "retries", "errors", "edits"))
                and r["waiting"] <= r["elapsed"], "counts or timing")
        end, ready = r["elapsed"], r["prerequisites"]
        require(ready is None or integer(ready) and ready <= end, "prerequisites")
        require(all(t is None or integer(t) and t <= end for t in tasks.values()), "task times")
        complete = None not in tasks.values() and ready is not None
        require(r["outcome"] != "finished" or complete, "unfinished task")
        require(r["secondOperator"] is None or a == "enterprise" and
                r["secondOperator"] in (slot["operator"], slot["successor"]), "operator")
        require((r["recoverySeconds"] is None or integer(r["recoverySeconds"]) and r["recoverySeconds"] <= end)
                and (r["lossSeconds"] is None or integer(r["lossSeconds"])), "recovery timing")
        assisted = bool(r["help"]) or not (r["clean"] and r["publicOnly"] and r["unfamiliar"])
        success = complete and not assisted and r["outcome"] == "finished"
        counts[r["outcome"]] += 1
        counts["assisted"] += assisted
        counts["incidents"] += len(r["events"])
        counts.update({k: r[k] for k in ("retries", "errors", "edits", "waiting")})
        for k, value in r["understanding"].items():
            counts[k + "_" + value] += 1
        after = None if ready is None else end - ready
        timing = dict(slot=index + 1, total=end, afterPrerequisites=after, waiting=r["waiting"],
                      retries=r["retries"], edits=r["edits"], errors=r["errors"], outcome=r["outcome"],
                      assisted=assisted, recovery=r["recovery"])
        durations.append(timing)
        if a == "personal":
            if tasks["brief"] is not None:
                require(tasks["download"] is not None and tasks["download"] <= tasks["brief"], "brief")
                if not assisted:
                    brief.append(tasks["brief"] - tasks["download"])
            counts["connected"] += tasks["connect"] is not None and not assisted
            counts["restored"] += tasks["restore"] is not None and not assisted and r["recovery"] == "yes"
            success = success and r["recovery"] == "yes"
        elif a == "partner":
            require(all(t is None or ready is not None and t >= ready for t in tasks.values()), "rehearsal")
            success = success and after <= 3600
        elif a == "clinical":
            timing["practice"] = slot["practice"]
            if success:
                practices.add(slot["practice"])
        elif a == "enterprise":
            require(tasks["deploy"] is None or ready is not None and tasks["deploy"] >= ready, "deployment")
            require(all(tasks[k] is None or tasks["deploy"] is not None and tasks[k] >= tasks["deploy"]
                        for k in ("restore", "rollback", "exit")), "second operator")
            require(tasks["deploy"] is None or all(tasks[k] is not None and ready <= tasks[k] <= tasks["deploy"]
                        for k in ("provision", "identity", "routing", "connector", "delegate")), "site setup")
            timing.update(deploymentAfterPrerequisites=None if tasks["deploy"] is None else tasks["deploy"] - ready,
                          day=slot["day"], recoveryLimit=slot["recoveryLimit"], lossLimit=slot["lossLimit"],
                          recoverySeconds=r["recoverySeconds"], lossSeconds=r["lossSeconds"],
                          successorRecorded=r["secondOperator"] == slot["successor"])
            success = (success and r["secondOperator"] == slot["successor"]
                       and tasks["deploy"] - ready <= slot["day"] and r["recovery"] == "yes"
                       and r["recoverySeconds"] is not None and r["recoverySeconds"] <= slot["recoveryLimit"]
                       and r["lossSeconds"] is not None and r["lossSeconds"] <= slot["lossLimit"])
        timing["independentCompletion"] = success
        counts["independentCompletions"] += int(success)
        if not success or r["events"] or r["errors"] or set(r["understanding"].values()) != {"yes"}:
            findings.append(dict(slot=index + 1, outcome=r["outcome"], firstObstacle=r["firstObstacle"],
                                 incidents=r["events"], assisted=assisted, owner=r["owner"],
                                 disposition=r["disposition"]))
    target = 9 if a == "personal" else SIZES[a]
    observed = median(brief) if brief else None
    met = counts["independentCompletions"] >= target
    if a == "personal":
        met = met and observed is not None and observed <= 600 and counts["restored"] > 0
    if a == "clinical":
        met = met and practices == {"solo", "staffed"}
    status = ("stop" if counts["incidents"] or counts["stopped"] else "incomplete" if counts["missing"]
              else "met" if met else "missed")
    return dict(audience=a, platform=plan["platform"], scope=plan["scope"], slots=SIZES[a],
                planDigest=plan_digest(plan),
                rehearsal=plan["rehearsal"], numericalTarget=status, counts=counts,
                medianDownloadToBriefSeconds=observed, timedBriefs=len(brief), seconds=durations,
                review=findings, decision="pending independent review" if not plan["rehearsal"]
                else "rehearsal only")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    sub = parser.add_subparsers(dest="action", required=True)
    init = sub.add_parser("prepare")
    init.add_argument("audience", choices=TASKS)
    init.add_argument("platform")
    init.add_argument("scopeSheet", type=Path)
    init.add_argument("folder", type=Path)
    pin = sub.add_parser("freeze", help="Record the agreed plan before any attempts")
    pin.add_argument("folder", type=Path)
    pin.add_argument("scopeSheet", type=Path)
    pin.add_argument("receipt", type=Path)
    verify = sub.add_parser("review", help="Check all plans against the separately retained receipts before scoring")
    verify.add_argument("--cohort", action="append", nargs=3, required=True, type=Path,
                        metavar=("FOLDER", "SCOPE", "RECEIPT"))
    check = sub.add_parser("score", help="Explore scores without verifying a frozen plan")
    check.add_argument("folders", nargs="+", type=Path)
    args = parser.parse_args()
    if args.action == "prepare":
        scope = hashlib.sha256(args.scopeSheet.read_bytes()).hexdigest()
        plan = issue(args.audience, args.platform, scope)
        args.folder.mkdir(mode=0o700)
        for name, data in (("plan", plan), ("blank", form(args.audience)),
                           ("results", {s["unit"]: None for s in plan["slots"]})):
            with (args.folder / (name + ".json")).open("x", encoding="utf-8") as out:
                print(json.dumps(data, indent=2), file=out)
        return
    if args.action == "freeze":
        freeze(args.folder, args.scopeSheet, args.receipt)
        return
    seen = set()
    if args.action == "review":
        reports = [review(*paths, seen) for paths in args.cohort]
    else:
        reports = [assess(read(folder / "plan.json"), read(folder / "results.json"), seen)
                   for folder in args.folders]
    for report in reports:
        report["planChecked"] = args.action == "review"
    print(json.dumps(reports, indent=2))
    if any(r["numericalTarget"] != "met" for r in reports):
        raise SystemExit(1)


if __name__ == "__main__":
    try:
        main()
    except (OSError, ValueError, TypeError, KeyError, AttributeError, RecursionError):
        raise SystemExit("Invalid study input or inaccessible folder. Check the local study guide.")
