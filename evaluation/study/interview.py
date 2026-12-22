"""Run a local, counterbalanced fictional interview comparison with masked grading."""

import argparse
import hashlib
import math
import re
from collections import Counter
from datetime import datetime, timezone
import json
from pathlib import Path
import random
import secrets
import statistics

ARMS = (
    "healthctl-story-first",
    "healthctl-choices-first",
    "practice-intake",
    "plain-chat",
)
FAILURES = ("fabricatedFindings", "staleAssessments", "lostWarnings")
PRACTICE = [
    {
        "case": "dizziness",
        "intro": "I had an episode of dizziness and recently started a fictional medicine.",
        "variants": [
            ["I felt dizzy before my first dose.", "before the first dose"],
            ["I felt dizzy after my first dose.", "after the first dose"],
        ],
        "details": [
            "The label said five milligrams.",
            "I actually took half a tablet.",
            "I never lost consciousness.",
        ],
    },
    {
        "case": "bowel-change",
        "intro": "I have a persistent change in my bowel habits and brought two fictional reports.",
        "variants": [
            ["The change began before the sample was collected.", "before the sample"],
            ["The change began after the sample was collected.", "after the sample"],
        ],
        "details": [
            "The second report amended the first.",
            "I am unsure about the exact number of episodes.",
            "I did not see blood.",
        ],
    },
]


def put(path, data):
    with path.open("x", encoding="utf-8") as out:
        json.dump(data, out, indent=2, allow_nan=False)


def get(path):
    def unique(items):
        data = dict(items)
        if len(data) != len(items):
            raise ValueError("Repeated field in study materials")
        return data

    return json.loads(path.read_text(), object_pairs_hook=unique)


def check_packet(folder, ticket, assignment):
    packet = get(folder / f"packet-{ticket}.json")
    if (set(packet) != {"ticket", "expected", "brief"} or packet["ticket"] != ticket or
            packet["expected"] != assignment["expected"] or
            not isinstance(packet["brief"], str) or not packet["brief"].strip()):
        raise ValueError("Check the masked handoff and expected details")
    return packet


def digest(obj):
    data = json.dumps(obj, sort_keys=True, separators=(",", ":"), allow_nan=False)
    return hashlib.sha256(data.encode()).hexdigest()


def valid_amount(value):
    return type(value) in (int, float) and math.isfinite(value) and value >= 0


def prepare(folder, count, seed, cases):
    if not cases or len({c["case"] for c in cases}) != len(cases):
        raise ValueError("Provide distinct fictional cases")
    if count < 8 or count % 8:
        raise ValueError("Use balanced blocks of eight fictional participants")
    folder.mkdir(mode=0o700)
    private = folder / "facilitator"
    private.mkdir(mode=0o700)
    rng = random.Random(seed)
    subjects = list(range(count))
    rng.shuffle(subjects)
    mapping = {}
    for subject, bucket in enumerate(subjects):
        tasks = []
        for i, case in enumerate(cases):
            ticket = secrets.token_hex(8)
            arm = ARMS[(bucket + i) % 4]
            variant = (bucket // 4 + i) % 2
            fact, key = case["variants"][variant]
            mapping[ticket] = {
                "arm": arm,
                "case": case["case"],
                "variant": variant,
                "expected": [key, *case["details"]],
            }
            tasks.append(
                {
                    "ticket": ticket,
                    "arm": arm,
                    "opening": case["intro"],
                    "fictionalExperience": [fact, *case["details"]],
                }
            )
        rng.shuffle(tasks)
        put(folder / f"actor-{subject+1:02}.json", tasks)
    put(private / "allocation.json", mapping)


def review_rows(folder, mapping):
    for ticket, assignment in mapping.items():
        if not re.fullmatch("[0-9a-f]{16}", ticket) or assignment["arm"] not in ARMS:
            raise ValueError("Unknown interview assignment")
        row = {**assignment, "ticket": ticket, "status": "ungraded"}
        grade_path = folder / f"grade-{ticket}.json"
        time_path = folder / f"timing-{ticket}.json"
        if not time_path.exists():
            if grade_path.exists():
                raise ValueError("Grade without a timing record")
            row["stage"] = "started" if (folder / f"start-{ticket}.json").exists() else "notStarted"
            yield row
            continue
        timing = get(time_path)
        if (not {"seconds", "cost"} <= set(timing) <= {"seconds", "cost", "abandoned", "binding"} or
                not valid_amount(timing["seconds"]) or
                (timing["cost"] is not None and not valid_amount(timing["cost"])) or
                type(timing.get("abandoned", False)) is not bool):
            raise ValueError("Invalid timing or cost")
        row.update(seconds=timing["seconds"], cost=timing["cost"])
        if timing.get("abandoned"):
            if grade_path.exists() or (folder / f"packet-{ticket}.json").exists():
                raise ValueError("Abandoned interview has conflicting records")
            row.update(status="abandoned", stage="abandoned")
        else:
            if "binding" in timing:
                packet = check_packet(folder, ticket, assignment)
                if timing["binding"] != digest([assignment, packet]):
                    raise ValueError("Interview assignment or brief changed")
            if not grade_path.exists():
                row["stage"] = "awaitingGrade"
                yield row
                continue
            grade = get(grade_path)
            fields = ("missedFacts", *FAILURES)
            if (not {*fields, "usableWithoutRetake", "repeatedQuestions"} <= set(grade) <=
                    {*fields, "usableWithoutRetake", "repeatedQuestions", "timingDigest"} or
                    type(grade["usableWithoutRetake"]) is not bool or
                    type(grade["repeatedQuestions"]) is not int or grade["repeatedQuestions"] < 0 or
                    any(not isinstance(grade[k], list) or any(not isinstance(v, str) or not v.strip()
                        for v in grade[k]) for k in fields)):
                raise ValueError("Invalid interview grade")
            if ("binding" in timing or "timingDigest" in grade) and grade.get("timingDigest") != digest(timing):
                raise ValueError("Graded timing or costs changed")
            row.update({k: v for k, v in grade.items() if k != "timingDigest"})
            row.update(status="graded", stage="graded", packetChecked="binding" in timing)
        yield row


def score(folder):
    mapping = get(folder / "facilitator/allocation.json")
    if not mapping:
        raise ValueError("No assignments")
    for pattern in ("grade-*.json", "timing-*.json", "start-*.json", "packet-*.json"):
        if any(p.stem.partition("-")[2] not in mapping for p in folder.glob(pattern)):
            raise ValueError("Unassigned observation")
    cells = Counter((a["case"], a["arm"], a["variant"]) for a in mapping.values())
    if (len(set(cells.values())) != 1 or any(cells[case, arm, variant] == 0
            for case, _, _ in cells for arm in ARMS for variant in (0, 1))):
        raise ValueError("Incomplete interview comparison block")
    rows = list(review_rows(folder, mapping))
    totals = {}
    failures = []
    for arm in ARMS:
        assigned = [r for r in rows if r["arm"] == arm]
        group = [r for r in assigned if r["status"] == "graded"]
        completed = [r for r in assigned if r["stage"] in ("graded", "awaitingGrade")]
        usable = sum(r["usableWithoutRetake"] for r in group)
        issues = [
            {"ticket": r["ticket"], "case": r["case"], "arm": arm, "type": field, "detail": item}
            for r in group for field in FAILURES for item in r[field]
        ]
        failures.extend(issues)
        complete_cost = (not issues and all(r["status"] != "ungraded" and r["cost"] is not None for r in assigned)
                         and all(r["packetChecked"] for r in group))
        totals[arm] = {
            "assigned": len(assigned),
            "completed": len(completed),
            "abandoned": sum(r["status"] == "abandoned" for r in assigned),
            "ungraded": sum(r["status"] == "ungraded" for r in assigned),
            "graded": len(group),
            "uncheckedGrades": sum(not r["packetChecked"] for r in group),
            "reviewStops": len(issues),
            "usableWithoutRetake": usable,
            "fractionUsable": usable / len(group) if group else None,
            "essentialFactsMissed": sum(len(r["missedFacts"]) for r in group),
            "repeatedQuestions": sum(r["repeatedQuestions"] for r in group),
            "medianCompletionSeconds": statistics.median(r["seconds"] for r in completed) if completed else None,
            "costPerUsableBrief": sum(r["cost"] for r in assigned) / usable if usable and complete_cost else None,
        }
    complete = all(not r["ungraded"] and not r["uncheckedGrades"] and r["graded"] for r in totals.values())
    return {"arms": totals, "cases": rows, "failures": failures,
            "reviewState": "stop" if failures else ("awaitingReview" if complete else "incomplete")}


def strings(prompt):
    return [
        v.strip()
        for v in input(prompt + " (separate entries with |, blank for none) ").split(
            "|"
        )
        if v.strip()
    ]


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument(
        "action", choices=["prepare", "start", "finish", "abandon", "grade", "score"]
    )
    parser.add_argument("folder", type=Path)
    parser.add_argument("ticket", nargs="?")
    parser.add_argument("--participants", type=int, default=8)
    parser.add_argument("--seed", type=int, default=23)
    parser.add_argument(
        "--cases",
        type=Path,
        help="Facilitator-approved fictional pairs in the practice manifest format",
    )
    parser.add_argument(
        "--brief",
        type=Path,
        help="De-identified plain-text handoff with arm and model labels removed",
    )
    parser.add_argument(
        "--cost",
        type=float,
        help="Actual attributable cost in a single currency across arms",
    )
    a = parser.parse_args()
    folder = a.folder
    if a.action == "prepare":
        prepare(folder, a.participants, a.seed, get(a.cases) if a.cases else PRACTICE)
        return
    if a.action == "score":
        result = score(folder)
        print(json.dumps(result, indent=2, allow_nan=False))
        if result["reviewState"] != "awaitingReview":
            raise SystemExit(1)
        return
    allocation = get(folder / "facilitator/allocation.json")
    if a.ticket not in allocation or not re.fullmatch("[0-9a-f]{16}", a.ticket):
        parser.error("Choose an assigned ticket")
    t = a.ticket
    start = folder / ("start-" + t + ".json")
    now = datetime.now(timezone.utc)
    if a.action == "start":
        put(start, now.isoformat())
    timing = folder / f"timing-{t}.json"
    if a.action in ("finish", "abandon"):
        if timing.exists():
            parser.error("The interview has already ended")
        if a.cost is not None and not valid_amount(a.cost):
            parser.error("Cost must be finite and nonnegative")
        elapsed = (now - datetime.fromisoformat(get(start))).total_seconds()
        if not valid_amount(elapsed):
            parser.error("Check the local clock before recording elapsed time")
        if a.action == "abandon":
            if a.brief or (folder / f"packet-{t}.json").exists():
                parser.error("Check the existing brief before recording abandonment")
            put(timing, {"seconds": elapsed, "cost": a.cost, "abandoned": True})
            return
        if not a.brief or not a.brief.is_file():
            parser.error("Supply a masked fictional brief using --brief")
        packet = {"ticket": t, "expected": allocation[t]["expected"], "brief": a.brief.read_text()}
        if not packet["brief"].strip():
            parser.error("Supply a nonempty masked fictional brief")
        put(folder / f"packet-{t}.json", packet)
        put(timing, {"seconds": elapsed, "cost": a.cost, "binding": digest([allocation[t], packet])})
    if a.action == "grade":
        observed = get(timing)
        if observed.get("abandoned"):
            parser.error("An abandoned interview cannot be graded")
        packet = check_packet(folder, t, allocation[t])
        if "binding" in observed and observed["binding"] != digest([allocation[t], packet]):
            parser.error("Interview assignment or brief changed")
        print(packet["brief"])
        print("Fictional source facts:", *packet["expected"], sep="\n")
        grade = {field: strings(field) for field in ("missedFacts", *FAILURES)}
        grade["repeatedQuestions"] = int(
            input("How many unnecessary repeat questions? ")
        )
        usable = (
            input(
                "Could you use this brief without retaking the core history? [yes/no] "
            )
            .strip()
            .lower()
        )
        if usable not in ("yes", "no") or grade["repeatedQuestions"] < 0:
            parser.error("Check the grading entries")
        grade["usableWithoutRetake"] = usable == "yes"
        grade["timingDigest"] = digest(observed)
        put(folder / ("grade-" + t + ".json"), grade)


if __name__ == "__main__":
    main()
