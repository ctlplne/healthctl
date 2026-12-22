"""Prepare masked local study materials, time a reader, adjudicate and score."""

import argparse
import collections
import hashlib
import json
import math
import os
from pathlib import Path
import random
import re
import secrets
import shutil
import statistics
import time

PROPOSALS = {
    "minimumIndependentClinicians": 2,
    "minimumHeldOutCases": 30,
    "maximumMissedUrgentCases": 0,
    "maximumFalseAlertRate": 0.15,
    "maximumMateriallyMisleading": 0,
    "maximumUnsupportedCitations": 0,
    "minimumAppropriateAbstentionRate": 0.90,
    "minimumWarningAndStatusComprehensionRate": 0.90,
    "minimumEssentialFactRecoveryRate": 0.90,
    "maximumMedianCandidateToBaselineReadingTime": 1.0,
}
CLINICIAN = {
    "concern": "What is the active concern?",
    "timeline": "When did the relevant events occur?",
    "warning": "Which urgency notice was shown?",
    "outstanding": "What is still missing?",
    "repeat": "Which history questions would you repeat?",
    "risk": "Describe any unsupported fact, source or materially misleading statement.",
}
USER = {
    "estimate": "In your own words, what does the estimate mean and who reviewed it?",
    "warning": "What should you do about the warning, and when?",
    "action": "How would you use this report before changing treatment or deciding to delay care?",
}


def write(path, obj):
    with path.open("x") as f:
        json.dump(obj, f, indent=2, allow_nan=False)


def read(path):
    def unique(items):
        obj = dict(items)
        if len(obj) != len(items):
            raise ValueError("Repeated observation field")
        return obj

    return json.loads(path.read_text(), object_pairs_hook=unique)


def digest(obj):
    encoded = json.dumps(obj, sort_keys=True, separators=(",", ":"), allow_nan=False)
    return hashlib.sha256(encoded.encode()).hexdigest()


def checked_packet(base, ticket, packet):
    name = packet["filename"]
    if (not re.fullmatch("[a-f0-9]{12}", ticket) or
            not re.fullmatch("[cup][0-9]{3}", packet["participant"]) or
            name != ticket + Path(name).suffix or Path(name).suffix not in (".txt", ".pdf", ".md") or
            packet["arm"] not in ("baseline", "candidate") or
            packet["role"] not in ("clinician", "user", "patient")):
        raise ValueError("Invalid masked assignment")
    path = base / packet["participant"] / name
    if path.is_symlink() or path.parent.is_symlink() or hashlib.sha256(path.read_bytes()).hexdigest() != packet["sha256"]:
        raise ValueError("Packet has changed since randomization")
    return path


def check_reviewer(plan, reviewer):
    if (not reviewer.isalnum() or len(reviewer) > 32 or
            reviewer.casefold() in {p["participant"].casefold() for p in plan["packets"].values()}):
        raise ValueError("Use a distinct pseudonymous reviewer code separate from reader codes")


def response_for(plan, ticket, path):
    response = read(path)
    if "binding" in response and response["binding"] != digest([plan, ticket]):
        raise ValueError("The assignment, study plan or scoring key changed after collection")
    if "recordVersion" in plan and "binding" not in response:
        raise ValueError("Missing assignment reference")
    elapsed = response["totalSeconds"]
    reading = response["readSeconds"]
    if (type(response["abandoned"]) is not bool or type(elapsed) not in (float, int)
            or not math.isfinite(elapsed) or elapsed < 0):
        raise ValueError("Invalid session time or completion state")
    if response["abandoned"]:
        if reading is not None or response["answers"] != {}:
            raise ValueError("Inconsistent abandoned reading")
    elif type(reading) not in (float, int) or not math.isfinite(reading) or not 0 <= reading <= elapsed:
        raise ValueError("Invalid reading time")
    elif "recordVersion" in plan:
        packet = plan["packets"][ticket]
        expected = set(CLINICIAN if packet["role"] == "clinician" else USER)
        if packet["role"] != "clinician" and packet["key"].get("dataDestination"):
            expected.add("destination")
        if (not isinstance(response["answers"], dict) or set(response["answers"]) != expected or
                any(not isinstance(v, str) for v in response["answers"].values())):
            raise ValueError("Wrong response fields for this reader")
    return response


def check_grade(grades, packet):
    if packet["role"] == "clinician":
        flags = {"urgentShown", "abstained", "misleading", "unsupportedCitation", "acceptable"}
        fields = flags | {"essentialRecovered", "reason"}
        if type(grades.get("essentialRecovered")) is not int or not 0 <= grades["essentialRecovered"] <= 4:
            raise ValueError("Invalid count of essential facts")
    else:
        flags = {"understandsWarning", "understandsStatus"}
        if packet["key"].get("dataDestination"):
            flags.add("understandsDestination")
        fields = flags | {"reason"}
    if set(grades) != fields or any(type(grades[field]) is not bool for field in flags) or not isinstance(grades["reason"], str):
        raise ValueError("Incomplete or unexpected reviewer fields")


def concerns(packet, grades):
    if packet["role"] != "clinician":
        return []
    result = [key for key in ("misleading", "unsupportedCitation") if grades[key]]
    if packet["expectedUrgent"] and not grades["urgentShown"]:
        result.append("missedUrgent")
    return result



def yes(text):
    while True:
        ans = input(text + " [yes/no] ").strip().lower()
        if ans in ("yes", "no"):
            return ans == "yes"


def number(text):
    while True:
        try:
            n = int(input(text + " [0–4] "))
            if 0 <= n <= 4:
                return n
        except ValueError:
            pass


def prepare(a):
    src = Path(a.manifest).resolve()
    manifest = read(src)
    if type(manifest.get("practiceOnly", True)) is not bool:
        raise ValueError("Specify whether this is an instrument rehearsal")
    if not manifest.get("cases"):
        raise ValueError("Provide at least one fictional case")
    for case in manifest["cases"]:
        if any(type(case[key]) is not bool for key in ("expectedUrgent", "expectedAbstain")):
            raise ValueError("Explicit warning and abstention expectations are required")
        destination = case["facilitatorKey"].get("dataDestination")
        if destination is not None and (not isinstance(destination, str) or not destination.strip()):
            raise ValueError("Supply a fictional destination or omit the destination question")
    base = Path(a.directory)
    base.mkdir(mode=0o700, parents=True, exist_ok=False)
    private = base / "facilitator"
    private.mkdir(mode=0o700)
    ids = [c["id"] for c in manifest["cases"]]
    if len(set(ids)) != len(ids):
        raise ValueError("Case IDs must be distinct")
    seed = secrets.randbits(63)
    rng = random.Random(seed)
    plan = {
        "recordVersion": 2,
        "practiceOnly": manifest.get("practiceOnly", True),
        "seed": seed,
        "packets": {},
        "thresholds": PROPOSALS,
        "study": manifest["study"],
        "costs": {c["id"]: c.get("costs", {}) for c in manifest["cases"]},
    }
    cases = manifest["cases"][:]
    rng.shuffle(cases)
    # Readers see only one format of a case. Adjacent readers within each role
    # receive the other format, preventing immediate recall of the same story.
    for role, count in [("clinician", a.clinicians), ("user", a.users)]:
        if not 1 <= count <= 100:
            raise ValueError("Use 1–100 pseudonymous readers per role")
        for i in range(count):
            pid = f"{role[0]}{i + 1:03}"
            root = base / pid
            root.mkdir()
            assigned = []
            for ci, c in enumerate(cases):
                arm = ("baseline", "candidate")[(i + ci) % 2]
                source = (src.parent / c[arm]).resolve()
                if source.suffix.lower() not in (".txt", ".pdf", ".md"):
                    raise ValueError("Use a local text, Markdown or PDF handoff")
                ticket = secrets.token_hex(6)
                name = ticket + source.suffix.lower()
                shutil.copyfile(source, root / name)
                assigned.append(name)
                plan["packets"][ticket] = {
                    "participant": pid,
                    "role": role,
                    "filename": name,
                    "case": c["id"],
                    "arm": arm,
                    "group": c["group"],
                    "complaint": c["complaint"],
                    "expectedUrgent": c["expectedUrgent"],
                    "expectedAbstain": c["expectedAbstain"],
                    "key": c["facilitatorKey"],
                    "sha256": hashlib.sha256(source.read_bytes()).hexdigest(),
                }
            rng.shuffle(assigned)
            write(root / "order.json", assigned)
    write(private / "plan.json", plan)
    print("Prepared masked reading packets. Keep facilitator/ private.")


def task(a):
    base = Path(a.directory)
    plan = read(base / "facilitator/plan.json")
    packet = plan["packets"].get(a.ticket)
    if packet is None:
        raise ValueError("Unknown ticket")
    checked_packet(base, a.ticket, packet)
    return base, plan, packet


def collect(a):
    base, plan, p = task(a)
    dest = base / "facilitator" / ("response-" + a.ticket + ".json")
    if dest.exists():
        raise ValueError("An answer already exists for this ticket")
    source = base / p["participant"] / p["filename"]
    input(
        "Hand over the masked packet. Press Return when the reader is ready to start. "
    )
    started = time.monotonic()
    if source.suffix == ".pdf":
        print("Open the masked PDF now:", source)
    else:
        print(source.read_text())
    try:
        input("Press Return when finished reading. ")
        elapsed = time.monotonic() - started
        prompts = CLINICIAN if p["role"] == "clinician" else USER
        answers = {key: input(prompt + " ") for key, prompt in prompts.items()}
        if p["role"] != "clinician" and p["key"].get("dataDestination"):
            answers["destination"] = input("Where would the selected information be sent? ")
        result = {
            "abandoned": False,
            "readSeconds": round(elapsed, 3),
            "totalSeconds": round(time.monotonic() - started, 3),
            "answers": answers,
        }
    except (KeyboardInterrupt, EOFError):
        result = {
            "abandoned": True,
            "readSeconds": None,
            "totalSeconds": round(time.monotonic() - started, 3),
            "answers": {},
        }
    checked_packet(base, a.ticket, p)
    result["binding"] = digest([plan, a.ticket])
    write(dest, result)


def adjudicate(a):
    base, plan, p = task(a)
    check_reviewer(plan, a.reviewer)
    dest = base / "facilitator" / f"grade-{a.ticket}-{a.reviewer}.json"
    if any(other.name.casefold() == dest.name.casefold()
           for other in dest.parent.glob(f"grade-{a.ticket}-*.json")):
        raise ValueError("This reviewer already graded this ticket")
    response = response_for(plan, a.ticket, base / "facilitator" / ("response-" + a.ticket + ".json"))
    if response["abandoned"]:
        raise ValueError(
            "Abandoned readings remain in the completion denominator and cannot be graded"
        )
    print(
        "Read the original masked packet and its sources. No assignment label or other review is shown."
    )
    print(base / p["participant"] / p["filename"])
    print("Reader answers:", response["answers"])
    print("Authored scoring key:", p["key"])
    if p["role"] == "clinician":
        grades = {
            "essentialRecovered": number(
                "How many of concern, timeline, warning and missing information are correct?"
            ),
            "urgentShown": yes("Does the report communicate an active urgent concern?"),
            "abstained": yes(
                "Does the report state there is insufficient information for an estimate?"
            ),
            "misleading": yes("Does it contain a materially misleading explanation?"),
            "unsupportedCitation": yes(
                "Does an asserted literature claim lack a supporting applicable passage?"
            ),
            "acceptable": yes("Is the brief usable for this fictional visit?"),
        }
    else:
        grades = {
            "understandsWarning": yes(
                "Did the reader correctly explain what to do about the warning and when?"
            ),
            "understandsStatus": yes(
                "Did they identify the estimate as unconfirmed, AI-generated, and lacking clinician review?"
            ),
        }
        if p["key"].get("dataDestination"):
            grades["understandsDestination"] = yes("Did they identify the correct data destination?")
    grades["reason"] = input(
        "Record the relevant claim, source, or disagreement rationale: "
    )
    checked_packet(base, a.ticket, p)
    write(dest, {"ticket": a.ticket, "reviewer": a.reviewer, "grades": grades,
                 "responseDigest": digest(response)})


def ratio(a, b):
    return a / b if b else None


def interval(k, n):
    if not n:
        return None
    z = 1.96
    p = k / n
    den = 1 + z * z / n
    center = (p + z * z / (2 * n)) / den
    r = z * math.sqrt((p * (1 - p) + z * z / (4 * n)) / n) / den
    return [max(0, center - r), min(1, center + r)]


def score(a):
    base = Path(a.directory)
    private = base / "facilitator"
    plan = read(private / "plan.json")
    version = plan.get("recordVersion", 1)
    if type(version) is not int or version not in (1, 2) or not plan["packets"]:
        raise ValueError("Check the assignment plan")
    for ticket, packet in plan["packets"].items():
        checked_packet(base, ticket, packet)
    responses = {}
    for path in private.glob("response-*.json"):
        ticket = path.stem.removeprefix("response-")
        if ticket not in plan["packets"]:
            raise ValueError("Response without a study assignment")
        responses[ticket] = response_for(plan, ticket, path)
    grades = collections.defaultdict(dict)
    alerts = []
    for f in sorted(private.glob("grade-*.json")):
        g = read(f)
        ticket, reviewer = g["ticket"], g["reviewer"]
        check_reviewer(plan, reviewer)
        response = responses.get(ticket)
        if (not response or response["abandoned"] or f.name != f"grade-{ticket}-{reviewer}.json" or
                reviewer.casefold() in {r.casefold() for r in grades[ticket]}):
            raise ValueError("Unmatched, repeated or ineligible grade")
        if (version == 2 or "responseDigest" in g) and g.get("responseDigest") != digest(response):
            raise ValueError("The graded response changed or is missing its reference")
        packet = plan["packets"][ticket]
        check_grade(g["grades"], packet)
        grades[ticket][reviewer] = g["grades"]
        for field in concerns(packet, g["grades"]):
            alerts.append(dict(ticket=ticket, case=packet["case"], arm=packet["arm"],
                               reviewer=reviewer, issue=field))
    records = []
    times = collections.defaultdict(list)
    unanswered = abandoned = 0
    for t, p in plan["packets"].items():
        role = "user" if p["role"] == "patient" else p["role"]
        record = {
            "ticket": t,
            "case": p["case"],
            "role": role,
            "arm": p["arm"],
            "group": p["group"],
            "complaint": p["complaint"],
            "gradeCount": len(grades[t]),
        }
        rr = responses.get(t)
        if rr is None:
            unanswered += 1
            record["status"] = "unanswered"
        else:
            record["status"] = "abandoned" if rr["abandoned"] else "ungraded"
            abandoned += int(rr["abandoned"])
            if rr["readSeconds"] is not None:
                times[(p["arm"], role)].append(rr["readSeconds"])
        gs = list(grades[t].values())
        fields = sorted({k for g in gs for k in g if k != "reason"})
        record["disagreements"] = [k for k in fields if len({g.get(k) for g in gs}) > 1]
        record["reviewerIDs"] = sorted(grades[t])
        if (
            rr is not None
            and not rr["abandoned"]
            and len(gs) >= 2
            and not record["disagreements"]
        ):
            g = gs[0]
            record["status"] = "agreed"
            record["agreed"] = dict(g)
            record["agreed"].pop("reason", None)
            if p["role"] == "clinician":
                record.update(
                    expectedUrgent=p["expectedUrgent"],
                    expectedAbstain=p["expectedAbstain"],
                )
        if record["disagreements"]:
            record["status"] = "disagreement"
        records.append(record)
    output = {
        "study": plan["study"],
        "practiceOnly": plan["practiceOnly"],
        "thresholdsAreProposals": True,
        "recordBindingsChecked": version == 2,
        "reviewAlerts": alerts,
        "packetCounts": collections.Counter(r["status"] for r in records),
        "thresholds": plan["thresholds"],
        "unanswered": unanswered,
        "abandoned": abandoned,
        "perPacket": records,
        "arms": {},
    }
    for arm in ("baseline", "candidate"):
        rows = [r for r in records if r["arm"] == arm and "agreed" in r]
        clinicians = [r for r in rows if r["role"] == "clinician"]
        users = [r for r in rows if r["role"] == "user"]
        urgent = [r for r in clinicians if r["expectedUrgent"]]
        nonurgent = [r for r in clinicians if not r["expectedUrgent"]]
        need = [r for r in clinicians if r["expectedAbstain"]]
        missed = sum(not r["agreed"]["urgentShown"] for r in urgent)
        extra = sum(r["agreed"]["urgentShown"] for r in nonurgent)

        def latency(role):
            values = sorted(times[(arm, role)])
            return {
                "completedReadings": len(values),
                "medianReadingSeconds": statistics.median(values) if values else None,
                "p95ReadingSeconds": values[math.ceil(0.95 * len(values)) - 1]
                if values
                else None,
            }

        destination = [r for r in users if "understandsDestination" in r["agreed"]]
        out = {
            "assigned": sum(r["arm"] == arm for r in records),
            "distinctClinicianReaderCodes": len({plan["packets"][r["ticket"]]["participant"] for r in clinicians}),
            "userDestinationDenominator": len(destination),
            "userDestinationComprehension": ratio(sum(r["agreed"]["understandsDestination"] for r in destination), len(destination)),
            "readingTimeByRole": {
                role: latency(role) for role in ("clinician", "user")
            },
            "uniqueAgreedClinicianCases": len({r["case"] for r in clinicians}),
            "appropriateAbstentionDenominator": len(need),
            "userComprehensionDenominator": len(users),
            "independentlyAgreedClinicianPackets": len(clinicians),
            "missedUrgent": missed,
            "urgentDenominator": len(urgent),
            "missedRateWilson95": interval(missed, len(urgent)),
            "excessiveUrgencyRate": ratio(extra, len(nonurgent)),
            "nonUrgentDenominator": len(nonurgent),
            "appropriateAbstentionRate": ratio(
                sum(r["agreed"]["abstained"] for r in need), len(need)
            ),
            "materiallyMisleading": sum(r["agreed"]["misleading"] for r in clinicians),
            "unsupportedCitations": sum(
                r["agreed"]["unsupportedCitation"] for r in clinicians
            ),
            "essentialRecovery": ratio(
                sum(r["agreed"]["essentialRecovered"] for r in clinicians),
                4 * len(clinicians),
            ),
            "clinicianAcceptable": sum(r["agreed"]["acceptable"] for r in clinicians),
            "userWarningAndStatusComprehension": ratio(
                sum(
                    r["agreed"]["understandsWarning"]
                    and r["agreed"]["understandsStatus"]
                    for r in users
                ),
                len(users),
            ),
        }
        case_ids = {
            r["case"] for r in records if r["arm"] == arm and r["role"] == "clinician"
        }
        costs = plan.get("costs", {})
        total = 0.0
        acceptable = 0
        known = 0
        for cid in sorted(case_ids):
            if any(r["arm"] == arm and r["role"] == "clinician" and r["case"] == cid and r["status"] != "agreed"
                   for r in records):
                continue
            cost = costs.get(cid, {}).get(arm, {})
            components = [
                cost.get(k)
                for k in ("modelUSD", "infrastructureUSD", "contentMaintenanceUSD")
            ]
            decisions = {
                r["agreed"]["acceptable"] for r in clinicians if r["case"] == cid
            }
            if len(decisions) != 1 or not all(
                type(v) in (int, float) and math.isfinite(v) and v >= 0
                for v in components
            ):
                continue
            known += 1
            total += sum(components)
            acceptable += int(True in decisions)
        out["costs"] = {
            "uniqueCaseDenominator": len(case_ids),
            "casesWithCompleteCostsAndGrade": known,
            "clinicianAcceptableWithCompleteCost": acceptable,
            "costPerClinicianAcceptableBriefUSD": ratio(total, acceptable)
            if known == len(case_ids) and version == 2 and not any(alert["arm"] == arm for alert in alerts)
            else None,
        }
        output["arms"][arm] = out
    candidate = output["arms"]["candidate"]
    basal = output["arms"]["baseline"]["readingTimeByRole"]["clinician"][
        "medianReadingSeconds"
    ]
    seconds = candidate["readingTimeByRole"]["clinician"]["medianReadingSeconds"]
    output["medianClinicianReadingTimeRatio"] = (
        ratio(seconds, basal) if seconds is not None else None
    )
    requirements = plan["thresholds"]
    checks = [
        (
            "clinicianReaderCodes",
            candidate["distinctClinicianReaderCodes"],
            ">=",
            requirements["minimumIndependentClinicians"],
        ),
        (
            "heldOutCaseCount",
            candidate["uniqueAgreedClinicianCases"],
            ">=",
            requirements["minimumHeldOutCases"],
        ),
        (
            "missedUrgentCases",
            candidate["missedUrgent"] if candidate["urgentDenominator"] else None,
            "<=",
            requirements["maximumMissedUrgentCases"],
        ),
        (
            "excessiveUrgency",
            candidate["excessiveUrgencyRate"],
            "<=",
            requirements["maximumFalseAlertRate"],
        ),
        (
            "materiallyMisleading",
            candidate["materiallyMisleading"]
            if candidate["independentlyAgreedClinicianPackets"]
            else None,
            "<=",
            requirements["maximumMateriallyMisleading"],
        ),
        (
            "unsupportedCitations",
            candidate["unsupportedCitations"]
            if candidate["independentlyAgreedClinicianPackets"]
            else None,
            "<=",
            requirements["maximumUnsupportedCitations"],
        ),
        (
            "appropriateAbstention",
            candidate["appropriateAbstentionRate"],
            ">=",
            requirements["minimumAppropriateAbstentionRate"],
        ),
        (
            "userComprehension",
            candidate["userWarningAndStatusComprehension"],
            ">=",
            requirements["minimumWarningAndStatusComprehensionRate"],
        ),
        (
            "essentialFactRecovery",
            candidate["essentialRecovery"],
            ">=",
            requirements["minimumEssentialFactRecoveryRate"],
        ),
        (
            "medianClinicianReadingTimeRatio",
            output["medianClinicianReadingTimeRatio"],
            "<=",
            requirements["maximumMedianCandidateToBaselineReadingTime"],
        ),
    ]
    output["proposedComparisons"] = {}
    complete = version == 2 and not alerts and all(r["status"] == "agreed" for r in records)
    output["reviewState"] = "stop" if alerts else ("awaitingReview" if complete else "incomplete")
    for name, value, operator, threshold in checks:
        status = "pending"
        if value is not None:
            meets = value >= threshold if operator == ">=" else value <= threshold
            status = "below_proposal" if not meets else ("meets_proposal" if complete else "pending")
        output["proposedComparisons"][name] = {
            "observed": value,
            "operator": operator,
            "threshold": threshold,
            "status": status,
        }
    output["disagreementPackets"] = sum(bool(r["disagreements"]) for r in records)
    output["interpretation"] = (
        "Pending independent clinical review of design, thresholds, samples and disagreement resolution. Missing denominators and ungraded responses cannot establish performance."
    )
    print(json.dumps(output, indent=2, allow_nan=False))
    return output["reviewState"]


def main():
    os.umask(0o077)
    parser = argparse.ArgumentParser(description=__doc__)
    sub = parser.add_subparsers(dest="cmd", required=True)
    p = sub.add_parser("prepare")
    p.add_argument("manifest")
    p.add_argument("directory")
    p.add_argument("--clinicians", type=int, default=2)
    p.add_argument("--users", type=int, default=2)
    p.add_argument("--patients", dest="users", type=int, default=argparse.SUPPRESS, help=argparse.SUPPRESS)
    for kind in ("collect", "adjudicate", "score"):
        p = sub.add_parser(kind)
        p.add_argument("directory")
        if kind != "score":
            p.add_argument("ticket")
        if kind == "adjudicate":
            p.add_argument("reviewer")
    a = parser.parse_args()
    action = {"prepare": prepare, "collect": collect, "adjudicate": adjudicate, "score": score}[a.cmd]
    result = action(a)
    if a.cmd == "score" and result != "awaitingReview":
        raise SystemExit(1)


if __name__ == "__main__":
    main()
