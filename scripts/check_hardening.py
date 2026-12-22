"""Run every hardening check and print one result line per check.

Prints ALL CHECKS PASSED and exits 0 only when every check passes and
HARDENING.md has no open item outside HANDOFF. Requires Go, Node with the web
dependencies installed, Python 3 and a running Docker engine.

  HEALTHCTL_MODEL_FREE=1 python3 scripts/check_hardening.py  # development, no speech weights
  python3 scripts/check_hardening.py --quick   # skip verify.py and the evaluator image
"""
import argparse
from collections import Counter
import os
from pathlib import Path
import re
import secrets
import socket
import subprocess
import sys
import tempfile
import time

ROOT = Path(__file__).resolve().parents[1]
WEB = ROOT / "web"
PACKAGES = ["./cmd/...", "./internal/...", "./evaluation/..."]
PG_IMAGE = "postgres:16.15-alpine@sha256:721873c34ceb9f8d8fc265984940dc982404c105f19ad51be9fdc5970a6080ea"
results = []


def run(cmd, cwd=ROOT, env=None, timeout=3600):
    return subprocess.run(cmd, cwd=cwd, env=env, capture_output=True, text=True, timeout=timeout)


def tail(text, n=12):
    return "\n".join(text.strip().splitlines()[-n:])


def check(name, fn):
    start = time.time()
    try:
        ok, detail = fn()
    except Exception as exc:  # a crashed check is a failed check
        ok, detail = False, f"error: {exc}"
    elapsed = time.time() - start
    results.append((name, ok))
    first, _, rest = str(detail).partition("\n")
    print(f"[{'PASS' if ok else 'FAIL'}] {name} ({elapsed:.0f}s): {first}", flush=True)
    if rest and not ok:
        print("    " + rest.replace("\n", "\n    "), flush=True)


def go_vet():
    out = run(["go", "vet", *PACKAGES])
    return out.returncode == 0, "clean" if out.returncode == 0 else tail(out.stderr + out.stdout)


def go_build():
    # build/ holds scratch output; a go.mod there keeps stray Go files out.
    if (ROOT / "build").is_dir() and not (ROOT / "build" / "go.mod").exists():
        (ROOT / "build" / "go.mod").write_text("// Scratch output, kept out of the main module.\nmodule healthctl.local/build\n\ngo 1.26\n")
    out = run(["go", "build", "./..."])
    return out.returncode == 0, "go build ./... ok" if out.returncode == 0 else tail(out.stderr + out.stdout)


def go_test_race():
    out = run(["go", "test", "-race", "-count=1", *PACKAGES], timeout=1800)
    ok_lines = [l for l in out.stdout.splitlines() if l.startswith("ok ")]
    return out.returncode == 0, f"{len(ok_lines)} packages passed" if out.returncode == 0 else verification_detail(out.stdout, out.stderr)


def free_port():
    with socket.socket() as s:
        s.bind(("127.0.0.1", 0))
        return s.getsockname()[1]


POSTGRES_PATTERN = "Postgres|^TestObservationPhotoLifecycle$"


def postgres_detail(expected, out):
    """Match the platform's test inventory, including the photo case outside the suffix group."""
    passed = Counter(re.findall(r"^--- PASS: (Test\w+) ", out.stdout, re.M))
    skipped = re.findall(r"^--- SKIP: (\S+)", out.stdout, re.M)
    missing = expected - passed
    unexpected = passed - expected
    photos = passed["TestObservationPhotoLifecycle"]
    database = sum(n for name, n in passed.items() if "Postgres" in name)
    if out.returncode == 0 and not missing and not unexpected and database and photos == 1 and not skipped:
        return True, f"{database} PostgreSQL tests and {photos} photo lifecycle passed, 0 skipped"
    problems = []
    for label, names in [("No passing result", sorted(missing.elements())), ("Unexpected pass", sorted(unexpected.elements())),
                         ("Skipped", skipped)]:
        if names:
            problems.append(label + ": " + ", ".join(names))
    # Keep failing test names and the timeout's running test even for long stack dumps.
    lines = (out.stdout + out.stderr).splitlines()
    failing = [line for line in lines if "--- FAIL" in line or re.search(r"_test\.go:\d+:", line) or
               "panic:" in line or "DATA RACE" in line]
    if any("panic: test timed out" in line for line in lines):
        problems.append(verification_detail(out.stdout, out.stderr))
    problems.extend(failing[:40])
    return False, "\n".join(problems) or tail(out.stdout + out.stderr, 25)


def postgres_tests():
    selection = ["./internal/...", "./cmd/..."]
    listing = run(["go", "test", "-race", "-count=1", "-list", POSTGRES_PATTERN, *selection])
    expected = Counter(re.findall(r"^Test\w+$", listing.stdout, re.M))
    if listing.returncode or expected["TestObservationPhotoLifecycle"] != 1 or not any("Postgres" in name for name in expected):
        return False, "Cannot determine PostgreSQL test coverage. " + tail(listing.stdout + listing.stderr)
    password = secrets.token_hex(16)
    port = free_port()
    name = "healthctl-check-pg-" + secrets.token_hex(4)
    started = run(["docker", "run", "-d", "--rm", "--name", name, "-e", "POSTGRES_DB=clinicalhistory", "-e", "POSTGRES_USER=clinicalhistory",
                   "-e", "POSTGRES_PASSWORD=" + password, "-p", f"127.0.0.1:{port}:5432", PG_IMAGE], timeout=600)
    if started.returncode != 0:
        return False, "could not start PostgreSQL: " + tail(started.stderr)
    try:
        for _ in range(60):
            if run(["docker", "exec", name, "pg_isready", "-h", "127.0.0.1", "-U", "clinicalhistory", "-d", "clinicalhistory"]).returncode == 0:
                break
            time.sleep(1)
        else:
            return False, "PostgreSQL never accepted connections on the serving listener."
        dsn = f"postgres://clinicalhistory:{password}@127.0.0.1:{port}/clinicalhistory?sslmode=disable"
        env = dict(os.environ, CLINICAL_TEST_POSTGRES="1", CLINICAL_TEST_DSN=dsn, PGHOST="127.0.0.1", PGPORT=str(port),
                   PGUSER="clinicalhistory", PGPASSWORD=password, PGDATABASE="clinicalhistory", PGSSLMODE="disable")
        # The encrypted multi-role PostgreSQL suite can exceed Go's default
        # ten-minute package timeout. Retain the outer 30-minute deadline.
        out = run(["go", "test", "-race", "-count=1", "-timeout=29m", "-v", "-run", POSTGRES_PATTERN, *selection], env=env, timeout=1800)
        return postgres_detail(expected, out)
    finally:
        run(["docker", "rm", "-f", name])


def web_checks():
    if not (WEB / "node_modules").is_dir():
        install = run(["npm", "ci", "--no-fund", "--no-audit"], cwd=WEB, timeout=1200)
        if install.returncode != 0:
            return False, "npm ci failed: " + tail(install.stderr)
    # The browser specs are outside the UI's tsconfig. Collect them before
    # the expensive Docker pass to catch parse errors and missing projects.
    listing = run(["npm", "run", "test:e2e", "--", "--list"], cwd=WEB, env={
        **os.environ, "CLINICAL_E2E_URL": "http://127.0.0.1:18437",
        "CLINICAL_E2E_PASSWORD": secrets.token_urlsafe(24),
    })
    count = re.search(r"Total: (\d+) tests? in ", listing.stdout)
    if (listing.returncode != 0 or not count or int(count.group(1)) == 0 or
            any(project not in listing.stdout for project in ("[mobile]", "[desktop]"))):
        return False, "Playwright collection: " + tail(listing.stdout + listing.stderr, 25)
    tsc = run(["npx", "tsc", "--noEmit", "-p", "."], cwd=WEB)
    if tsc.returncode != 0:
        return False, "tsc: " + tail(tsc.stdout + tsc.stderr)
    with tempfile.TemporaryDirectory() as out_dir:
        build = run(["npx", "vite", "build", "--outDir", out_dir, "--emptyOutDir"], cwd=WEB)
    if build.returncode != 0:
        return False, "vite build: " + tail(build.stdout + build.stderr)
    lint = run(["npm", "run", "lint", "--silent"], cwd=WEB)
    if lint.returncode != 0:
        return False, "web lint: " + tail(lint.stdout + lint.stderr)
    tests = run(["npm", "test", "--silent"], cwd=WEB)
    if tests.returncode != 0:
        return False, "web unit tests: " + tail(tests.stdout + tests.stderr)
    summary = re.search(r"Tests\s+(\d+) passed", tests.stdout)
    return True, f"tsc clean, vite build ok, {summary.group(1) if summary else 'all'} web unit tests passed, {count.group(1)} browser tests collected"


def go_run_test(pattern, package="./internal/clinical"):
    return run(["go", "test", "-count=1", "-v", "-run", pattern, package], timeout=900)


def completed_test(log, name):
    """A zero Go exit code also occurs for skipped or unmatched tests."""
    name = re.escape(name)
    return (len(re.findall(rf"^=== RUN\s+{name}$", log, re.M)) == 1 and
            len(re.findall(rf"^--- PASS: {name} ", log, re.M)) == 1 and
            not re.search(rf"^\s*--- (SKIP|FAIL): {name}[/ ]", log, re.M) and
            "\nPASS\n" in log)


def corpus_metrics():
    out = go_run_test("^TestCorpus$")
    missed = re.search(r"urgent_missed=(\d+)/(\d+)", out.stdout)
    rejected = re.search(r"correct_rejected=(\d+)/(\d+) \(([\d.]+)%\)", out.stdout)
    accepted = re.search(r"must_reject_accepted=(\d+)/(\d+)", out.stdout)
    alarms = re.search(r"false_alarms=(\d+)/(\d+)", out.stdout)
    if not (completed_test(out.stdout, "TestCorpus") and missed and rejected and accepted and alarms):
        return False, tail(out.stdout + out.stderr)
    ok = out.returncode == 0 and missed.group(1) == "0" and float(rejected.group(3)) <= 5 and accepted.group(1) == "0"
    return ok, (f"{missed.group(1)} of {missed.group(2)} urgent sentences missed, {rejected.group(1)} of {rejected.group(2)} correct extractions rejected "
                f"({rejected.group(3)}%), {accepted.group(1)} of {accepted.group(2)} must-reject accepted, {alarms.group(1)} of {alarms.group(2)} false alarms")


# New paths are welcome. Removing one requires explicit review even if the count is unchanged.
WARNING_PATHS = frozenset("""
    intake_concern intake_background intake_agenda interview_answer corrected_answer
    corrected_finding witness_account visual_note episode_log diary_entry_in_a_visit
    visit_outcome report_passage report_review_note return-visit_clarification reconciliation_note
""".split())


def every_input_path():
    out = go_run_test("^TestEveryInputPathScreens$")
    draft = go_run_test("^TestDraftResponseScreens$", "./internal/server")
    paths = re.findall(r"^    --- PASS: TestEveryInputPathScreens/(\S+)", out.stdout, re.M)
    attempted = re.findall(r"^=== RUN\s+TestEveryInputPathScreens/(\S+)$", out.stdout, re.M)
    missing = WARNING_PATHS.difference(paths)
    if not (out.returncode == draft.returncode == 0 and
            completed_test(out.stdout, "TestEveryInputPathScreens") and
            completed_test(draft.stdout, "TestDraftResponseScreens") and
            not missing and len(paths) == len(set(paths)) and Counter(attempted) == Counter(paths)):
        return False, ("Incomplete or failed warning paths or dictation. Missing paths: " +
                       ", ".join(sorted(missing)) + "\n" +
                       verification_detail(out.stdout + draft.stdout, out.stderr + draft.stderr))
    return True, (f"{len(paths)} encounter input paths warned ({', '.join(p.replace('_', ' ') for p in sorted(paths))}); "
                  "dictation drafts screened; diary saves covered by TestDiarySaveScreensPostgres")


def property_test():
    out = go_run_test("^TestRandomActionInvariants$")
    counts = re.findall(r"^PROPERTY sequences=(\d+) checked_steps=(\d+)$", out.stdout, re.M)
    if out.returncode or not completed_test(out.stdout, "TestRandomActionInvariants") or len(counts) != 1:
        return False, "Missing or failed invariant check\n" + verification_detail(out.stdout, out.stderr)
    sequences, steps = map(int, counts[0])
    ok = sequences >= 1500 and steps >= 25 * sequences
    return ok, f"{sequences} random sequences, {steps} steps, " + ("every invariant held" if ok else "coverage incomplete")


def holdout_detail(log):
    # Use the same frozen cohort and discrepancy rule as scripts/safety_report.py.
    # This is an engineering stop. Independent clinical thresholds are still pending.
    counts = re.findall(r"^HOLDOUT rows=(\d+) urgent_missed=(\d+)/(\d+) false_alarms=(\d+)/(\d+)$", log, re.M)
    if not completed_test(log, "TestCorpusHoldout") or len(counts) != 1:
        return False, "Missing, skipped, failed or repeated held-out measurement"
    rows, missed, urgent, alarms, other = map(int, counts[0])
    if (rows, urgent, other) != (40, 28, 12) or missed > urgent or alarms > other:
        return False, "Held-out counts do not match the frozen cohort. Review the fixtures."
    return missed == alarms == 0, (f"{missed} of {urgent} held-out warnings missed, {alarms} of {other} false alarms. "
                                   "See docs/v1/safety.md. Independent clinical review pending.")


def holdout():
    out = go_run_test("^TestCorpusHoldout$")
    if out.returncode:
        return False, "Held-out test failed to complete. Check the Go test locally."
    return holdout_detail(out.stdout)


def scorecard():
    image = "healthctl-check-evaluator"
    build = run(["docker", "build", "-q", "--target", "evaluator", "-t", image, "."], timeout=1800)
    if build.returncode != 0:
        return False, "evaluator image: " + tail(build.stderr)
    with tempfile.NamedTemporaryFile("w+", suffix=".json", delete=False) as fresh:
        path = fresh.name
    try:
        with open(path, "w") as out:
            evaluate = subprocess.run(["docker", "run", "--rm", "--network", "none", "--read-only", "--tmpfs", "/tmp", image, "-release"], stdout=out, stderr=subprocess.PIPE, text=True, timeout=900)
        if evaluate.returncode != 0:
            return False, "evaluator: " + tail(evaluate.stderr)
        compare = run([sys.executable, "scripts/check_scorecard.py", "--drift", path])
        first = compare.stdout.strip().splitlines()[0] if compare.stdout.strip() else ""
        return compare.returncode == 0, ("no drift from the committed scorecard; " + first) if compare.returncode == 0 else tail(compare.stdout, 30)
    finally:
        os.unlink(path)


def mutation():
    out = run([sys.executable, "scripts/mutation_check.py"], timeout=3600)
    m = re.search(r"MUTATION mutants=(\d+) killed=(\d+) survived=(\d+) errors=(\d+)", out.stdout)
    ok = out.returncode == 0 and bool(m)
    return ok, f"{m.group(2)} of {m.group(1)} mutants killed" if ok else tail(out.stdout + out.stderr, 20)


def docs():
    out = run([sys.executable, "scripts/check_docs.py"])
    return out.returncode == 0, tail(out.stdout, 3)


def python_tests():
    out = run([sys.executable, "-m", "unittest", "discover", "-s", "tests", "-p", "test_*.py"])
    study = run([sys.executable, "-m", "unittest", "discover", "-s", "evaluation/study"])
    count = re.search(r"Ran (\d+) tests", out.stderr)
    ok = out.returncode == 0 and study.returncode == 0
    return ok, f"{count.group(1) if count else '?'} script tests and the study tests passed" if ok else tail(out.stderr + study.stderr)


def verify():
    out = run([sys.executable, "scripts/verify.py"], timeout=5400)
    if out.returncode == 0:
        return True, tail(out.stdout + out.stderr, 4)
    return False, verification_detail(out.stdout, out.stderr)


def verification_detail(stdout, stderr):
    # BuildKit and nested test failures can appear after hundreds of passing
    # Go log messages. Keep those messages secondary and identify the stage.
    causes, logs, counts = [], [], []
    lines = (stdout + "\n" + stderr).splitlines()
    for i, line in enumerate(lines):
        if "panic: test timed out" in line:
            causes.append(line)
            for active in lines[i+1:i+11]:
                if not active.strip():
                    break
                causes.append(active)
        elif re.search(r"--- FAIL:|^FAIL\s|panic:|DATA RACE|✘|^\s*\d+ failed\b|failed to solve:|"
                     r"\bERROR:|Unsupported notice link:|error during build:|^AssertionError|"
                     r"^RuntimeError:|^subprocess\.CalledProcessError:|^SyntaxError:|^Error: No tests found|^\s*TimeoutError:|Error Context:.*error-context\.md", line):
            causes.append(line)
        elif line in ("Reader keyboard desktop", "Reader keyboard browser"):
            counts.append(line)
        elif re.fullmatch(r"Expected control offset -?[0-9]+", line):
            counts.append(line)
        elif re.fullmatch(r'Reader counters \{"button":[0-9]+,"named":[0-9]+,"keyboard":[0-9]+,'
                          r'"changed":[0-9]+,"queued":[0-9]+,"ignored":[0-9]+,"suppressed":[0-9]+,'
                          r'"focusMode":[0-9]+,"browseMode":[0-9]+,"inactive":[0-9]+,'
                          r'"loading":[0-9]+,"exception":[0-9]+\}', line):
            counts.append(line)
        elif re.fullmatch(r"Focused (?:Skip to content|Setup and troubleshooting|Username|Password|Sign in) log lines [0-9]+ "
                          r"focus events [0-9]+ speech events [0-9]+", line):
            # Keep the original focused-control counts ahead of incidental
            # Go output. Do not include raw screen reader debug events.
            counts.append(line)
        elif re.search(r"\.go:\d+:", line):
            logs.append(line)
    if not causes:
        # Preserve the actual tool exit even if the only parsed lines were
        # benign log messages from passing tests.
        causes.append(tail(stdout, 12) + "\n" + tail(stderr, 15))
    detail = list(dict.fromkeys([*counts, *causes]))
    if len(detail) > 70:
        detail = detail[:35] + ["... additional failure output omitted ..."] + detail[-35:]
    return "\n".join(detail + logs[:80-len(detail)])


def hardening_summary():
    text = (ROOT / "HARDENING.md").read_text()
    items = re.findall(r"^- \[([ xh])\] \*\*([A-Z]+\d+)\*\*", text, re.M)
    done = [i for s, i in items if s == "x"]
    handoff = [i for s, i in items if s == "h"]
    open_items = [i for s, i in items if s == " "]
    print(f"HARDENING.md summary: {len(done)} done, {len(handoff)} handoff, {len(open_items)} open outside HANDOFF"
          + (f": {', '.join(open_items)}" if open_items else ""), flush=True)
    return not open_items, f"{len(done)} done, {len(handoff)} handoff ({', '.join(handoff)}), {len(open_items)} open"


def main():
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("--quick", action="store_true", help="Skip scripts/verify.py and the evaluator image.")
    args = parser.parse_args()
    if not args.quick and os.environ.get("HEALTHCTL_MODEL_FREE") not in ("0", "1"):
        parser.error("Set HEALTHCTL_MODEL_FREE=1 for development. The full speech build requires separate approval.")
    os.chdir(ROOT)
    check("go vet ./cmd/... ./internal/... ./evaluation/...", go_vet)
    check("go build ./...", go_build)
    check("go test -race ./cmd/... ./internal/... ./evaluation/...", go_test_race)
    check("PostgreSQL integration tests", postgres_tests)
    check("web tsc, vite build and unit tests", web_checks)
    check("corpus metrics", corpus_metrics)
    check("one urgent sentence through every input path", every_input_path)
    check("random-action property test", property_test)
    check("held-out set", holdout)
    if not args.quick:
        check("fresh release scorecard without drift", scorecard)
        check("mutation check for internal/clinical", mutation)
    check("scripts/check_docs.py", docs)
    check("Python script and study tests", python_tests)
    if not args.quick:
        check("python3 scripts/verify.py", verify)
    check("HARDENING.md has no open items outside HANDOFF", hardening_summary)
    failed = [name for name, ok in results if not ok]
    if failed:
        print("CHECKS FAILED: " + "; ".join(failed))
        return 1
    if args.quick:
        print("QUICK CHECKS PASSED (scripts/verify.py and the scorecard were skipped)")
        return 0
    print("ALL CHECKS PASSED")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
