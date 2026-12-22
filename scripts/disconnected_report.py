"""Reconcile three local, model-free process observations. Never export raw logs.

Only for complete verify_disconnected runs with the current instrumentation.
An observation failure stays a failure, even when every UI exercise passed.
"""
import argparse
import hashlib
import json
from pathlib import Path
import re
import sys


ENGINES = ("chromium", "webkit", "firefox")
STEPS = ("source/source", "source/restart", "restore/restore", "restore/restart", "printed/printed")
FIELDS = "sockets application unix kernel connected otherPeer batch unknown"
ISOLATION = "PASS lo only active, no IPv4/IPv6 route, no non-loopback packets"
PRINTED = "Printed panels · 30 unique · 30 exact text, values, units and regions · zero auto-accepted · zero model calls"
FINISH = "PASS two isolated installations, restart and recovered fictional diary · external networking absent. Model qualification pending."
STOP = "RuntimeError: Unexpected or unclassified browser connection attempts in "


def require(condition):
    if not condition:
        raise ValueError("Incomplete or inconsistent observations")


def numbers(names, text):
    fields = names.split()
    values = text.split()
    require(values[::2] == fields and len(values) == len(fields) * 2)
    require(all(re.fullmatch(r"[0-9]{1,12}", value) for value in values[1::2]))
    return dict(zip(fields, map(int, values[1::2]), strict=True))


def read_run(engine, data):
    require(engine in ENGINES)
    lines = data.decode("utf-8").splitlines()
    images = []
    for prefix, count in (("Observed browser image ", 1), ("Staged image IDs ", 3)):
        matches = [line.removeprefix(prefix).split() for line in lines if line.startswith(prefix)]
        require(len(matches) == 1 and len(matches[0]) == count)
        images.extend(matches[0])
    require(len(set(images)) == 4 and all(re.fullmatch(r"sha256:[a-f0-9]{64}", id_) for id_ in images))
    versions = [line.split() for line in lines if line.startswith("Record browser ")]
    require(len(versions) == 5 and len(versions[0]) == 4 and versions[0][2] == engine)
    require(all(item == versions[0] for item in versions) and re.fullmatch(r"[0-9]+(?:\.[0-9]+){1,4}", versions[0][3]))
    require(lines.count(ISOLATION) == 6 and lines.count(PRINTED) == 1 and lines.count("Portable snapshot completed") == 1)
    require(sum(bool(re.fullmatch(r"\s*22 passed \([^)]+\)", line)) for line in lines) == 1)
    for mode, count in (("source", 1), ("restore", 1), ("restart", 2)):
        require(lines.count(f"PASS {mode} 360px scripted history, correction retained, original topics outdated, v2 download and origins") == count)
        require(lines.count(f"PASS independent question, citation and abstention without visit details {mode}") == count)
        require(lines.count(f"PASS {mode} diary, model-free state, local assets, no external page requests, empty Cache Storage") == count)

    # Only the regular Chromium run also samples the 22 Playwright journeys.
    steps = (("source/journeys",) if engine == "chromium" else ()) + STEPS
    observed = [line.partition(" OBSERVED browser ") for line in lines if " OBSERVED browser " in line]
    require(tuple(key for key, _, _ in observed) == steps)
    browsers = {key: numbers(FIELDS, text) for key, _, text in observed}
    failed = []
    for key, row in browsers.items():
        require(row["application"] and row["sockets"])
        if row["otherPeer"] or row["unknown"] or row["batch"]:
            failed.append(key)
        targets = [line.split(" TARGETS ")[1] for line in lines if line.startswith(key + " TARGETS ")]
        require(len(targets) == int(row["otherPeer"] > 0))
        if targets:
            counts = numbers("resolverMatches probeMatches loopbackVfour loopbackVsix anyVfour anyVsix database localDns unreachable", targets[0])
            require(max(counts.values()) <= row["otherPeer"])
            row["targets"] = counts
    app = [re.fullmatch(r"(source|restore|printed) calls · loopback database=([0-9]+) Unix=([0-9]+) connected writes=([0-9]+) unexplained=0", line)
           for line in lines if " calls · " in line]
    db = [numbers(FIELDS, line.removeprefix("OBSERVED database ")) for line in lines if line.startswith("OBSERVED database ")]
    require(len(app) == len(db) == len(STEPS))
    samples = {}
    for key, match, row in zip(STEPS, app, db, strict=True):
        require(match and key.startswith(match[1] + "/") and int(match[2]) > 0)
        require(row["sockets"] and not (row["otherPeer"] or row["batch"] or row["unknown"]))
        samples[key] = {"appLoopbackDatabase": int(match[2]), "databaseSockets": row["sockets"]}
    # The driver's final line identifies exactly which counters stopped it.
    require(lines[-1] == (STOP + ", ".join(failed) if failed else FINISH))
    require(lines.count(FINISH) == int(not failed) and sum(s.startswith(STOP) for s in lines) == int(bool(failed)))
    return dict(images=images, version=versions[0][3], logSHA256=hashlib.sha256(data).hexdigest(),
                browser=browsers, localSamples=samples, failed=failed,
                totals={field: sum(row[field] for row in browsers.values()) for field in ("otherPeer", "unknown", "batch")})


def reconcile(logs):
    require(set(logs) == set(ENGINES))
    results = {engine: read_run(engine, logs[engine]) for engine in ENGINES}
    images = results["chromium"]["images"]
    for run in results.values():
        require(run.pop("images") == images)
    return dict(format="healthctl/disconnected-samples-1", synthetic=True, modelTrials=0,
                imageIDs=dict(zip(("observedBrowser", "observedDatabase", "observedApp", "browserBase"), images)),
                samples=results, failed=any(run["failed"] for run in results.values()))


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    for engine in ENGINES:
        parser.add_argument("--" + engine, required=True, type=Path)
    parser.add_argument("--out", required=True, type=Path)
    args = parser.parse_args()
    try:
        result = reconcile({name: getattr(args, name).read_bytes() for name in ENGINES})
        with args.out.open("x", encoding="utf-8") as target:
            json.dump(result, target, indent=2)
            target.write("\n")
    except (OSError, ValueError):
        print("Check the three complete local logs, image versions and unused output path.", file=sys.stderr)
        return 2
    for name, run in result["samples"].items():
        print(name, run["version"], run["totals"], "failed", ", ".join(run["failed"]) or "none")
    return int(result["failed"])


if __name__ == "__main__":
    sys.exit(main())
