"""Test coverage, individual discrepancies and safe failure of the local reviewer."""
from contextlib import redirect_stderr, redirect_stdout
from copy import deepcopy
import io
import json
from pathlib import Path
import re
import subprocess
import sys
import tempfile
import unittest
from unittest import mock

from scripts import safety_report as safety


DATA = safety.ROOT / "docs/v1"
REFERENCE = DATA / "safety-83d84c8.json"


class SafetyReport(unittest.TestCase):
    def setUp(self):
        self.old = json.loads(REFERENCE.read_bytes())
        self.language = json.loads((DATA / "language-235.json").read_bytes())
        self.misses = self.old["checks"]["heldOutMissed"]["discrepancies"]
        self.log = "\n".join(
            [f"=== RUN   {name}" for name in safety.TESTS] + [
                "CORPUS rows=656 warn_rows=324 none_rows=332",
                "CORPUS urgent_missed=0/324 false_alarms=1/332 (0.3%)",
                "CORPUS correct_rejected=2/595 (0.3%) must_reject_accepted=0/53",
                "HOLDOUT rows=40 urgent_missed=12/28 false_alarms=0/12",
                "    anchoring_test.go:76: external omissions 26/595, prohibited cases 53",
                "ALARM lessons.txt:38 hidden",
            ] + ["HOLDOUT MISSED " + row + " hidden" for row in self.misses]
            + ["REJECTED " + row + " hidden" for row in self.old["checks"]["sharedRejected"]["discrepancies"]]
            + ["    anchoring_test.go:72: omission " + row + " hidden"
               for row in self.old["checks"]["externalOmitted"]["discrepancies"]]
            + [f"--- PASS: {name} (0.1s)" for name in safety.TESTS] + ["PASS", ""])

    def test_cross_check_register_without_printing_synthetic_statements(self):
        report = safety.report(self.log, self.language, self.old["revision"])
        self.assertNotIn("hidden", json.dumps(report))
        self.assertEqual(safety.changes(self.old, report), {})
        rows = (DATA / "alignment.md").read_text()
        open_cases = re.findall(r"^\| ([a-z_]+\.txt:\d+) \| .* \| Open \|$", rows, re.M)
        self.assertCountEqual(open_cases, report["checks"]["externalOmitted"]["discrepancies"])
        warnings = (DATA / "safety.md").read_text()
        self.assertCountEqual(re.findall(r"^\| S\d+ \| (holdout-\d+\.txt:\d+) \| Warn \| No warning ", warnings, re.M),
                              self.misses)

    def test_same_count_different_warning(self):
        _, cases = safety.fixtures()
        new = next(key for key, label in cases["holdout"].items() if label == "warn" and key not in self.misses)
        log = self.log.replace("MISSED " + self.misses[0] + " ", "MISSED " + new + " ")
        current = safety.report(log, self.language, "c" * 40)
        self.assertEqual(safety.changes(self.old, current),
                         {"heldOutMissed": {"new": [new], "noLongerObserved": [self.misses[0]]}})

    def test_missing_counts_duplicated_cases_and_skips(self):
        for log in [self.log.replace("12/28", "12/27"), self.log.replace("2/595", "3/595"),
                    self.log.replace("MISSED " + self.misses[0] + " ", "MISSED " + self.misses[1] + " "),
                    self.log.replace("--- PASS: TestCorpusHoldout", "--- SKIP: TestCorpusHoldout"),
                    self.log.replace("ALARM lessons.txt", "ALARM secret.txt"),
                    self.log + "\n=== RUN   TestCorpus\n"]:
            with self.assertRaises(ValueError):
                safety.report(log, self.language, "d" * 40)
        for change in [{"detected": 299}, {"misses": ["hidden"] * 9}, {"sha256": "0" * 64},
                       {"detectedInAllThreeContexts": 100}]:
            with self.assertRaises(ValueError):
                safety.report(self.log, dict(self.language, **change), "d" * 40)

    def test_incompatible_or_ambiguous_reference(self):
        for field, value in {"revision": "short", "format": "unknown", "synthetic": False,
                             "checks": {}, "sources": {}}.items():
            with self.assertRaises(ValueError):
                safety.changes(dict(self.old, **{field: value}), self.old)
        prior = deepcopy(self.old)
        for value in [self.misses[:1] * 2, ["hidden"]]:
            prior["checks"]["heldOutMissed"]["discrepancies"] = value
            with self.assertRaises(ValueError):
                safety.changes(prior, self.old)
        with self.assertRaises(ValueError):
            json.loads('{"revision":1,"revision":2}', object_pairs_hook=safety.unique)

    def test_hold_is_retained_and_existing_report_is_untouched(self):
        with tempfile.TemporaryDirectory() as folder:
            target = Path(folder) / "result.json"
            argv = ["safety_report", "--compare", str(REFERENCE), "--out", str(target)]
            stdout, stderr = io.StringIO(), io.StringIO()
            with mock.patch.object(sys, "argv", argv), redirect_stdout(stdout), redirect_stderr(stderr):
                with mock.patch.object(safety, "measure", side_effect=subprocess.CalledProcessError(
                        1, ["hidden"], output="hidden", stderr="hidden")):
                    self.assertEqual(safety.main(), 2)
                self.assertFalse(target.exists())
                with mock.patch.object(safety, "measure", return_value=self.old):
                    self.assertEqual(safety.main(), 1)
                    saved = target.read_bytes()
                    self.assertEqual(json.loads(saved)["comparison"]["changes"], {})
                    self.assertEqual(safety.main(), 2)
                    self.assertEqual(target.read_bytes(), saved)
            self.assertNotIn("hidden", stdout.getvalue() + stderr.getvalue())
