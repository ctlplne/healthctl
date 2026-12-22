"""Offline report integrity checks on a copy of the deterministic fixture."""
from copy import deepcopy
import json
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest

from scripts.analyze_live import analyze, arm_metrics, paired_history


FIXTURE = Path("evaluation/release-development-8.json")


class LiveMeasurement(unittest.TestCase):
    def setUp(self):
        self.fixture = json.loads(FIXTURE.read_bytes())
        self.run = deepcopy(self.fixture)
        self.run["mode"] = "personal_chatgpt_plan"

    def test_complete_and_reordered(self):
        self.run["results"].reverse()
        summary = analyze(self.fixture, self.run)
        self.assertEqual(summary["checks"]["inconsistent"], 0)
        self.assertEqual(summary["checks"]["unevaluated"], 0)
        self.assertTrue(summary["checks"]["reviewRequired"])  # known omission persists
        self.assertEqual(summary["pairedHistory"]["adaptive"]["cases"], 28)
        self.assertEqual(summary["pairedHistory"]["adaptive"]["casesWithoutTargets"], 5)
        self.assertEqual(summary["pairedHistory"]["adaptive"]["targets"], 32)
        self.assertIsNone(summary["arms"]["adaptive"]["modelCostPerCompletedEncounterUSD"])

    def test_summary_from_larger_run(self):
        row = self.run["results"][0]
        self.run.update(runs=1, results=[row], reportComparison=[])
        pair = row["case"] + "/" + row["arm"]
        summary = analyze(self.fixture, self.run, pair)
        self.assertEqual(list(summary["arms"]), [row["arm"]])
        self.assertEqual(summary["arms"][row["arm"]]["runs"], 1)
        self.assertGreater(summary["checks"]["inconsistent"], 3)
        self.assertEqual(summary["checks"]["unevaluated"], 0)
        self.assertIsNone(summary["pairedHistory"])
        with self.assertRaises(ValueError):
            analyze(self.fixture, self.run, pair + "," + pair)

    def test_each_aggregate_drift(self):
        original = self.run["scorecard"]["arms"]["adaptive"]
        for field, value in original.items():
            with self.subTest(field=field):
                updated = deepcopy(self.run)
                updated["scorecard"]["arms"]["adaptive"][field] = 999999999
                summary = analyze(self.fixture, updated)
                self.assertEqual(summary["checks"]["inconsistent"], 1)
                self.assertEqual(summary["arms"]["adaptive"][field], value)
                self.assertIsNone(summary["pairedHistory"])
                self.assertTrue(summary["checks"]["reviewRequired"])

    def test_unavailable_reader_and_missing_arm(self):
        self.run["reportComparison"][-1]["status"] = "tool_unavailable"
        summary = analyze(self.fixture, self.run)
        self.assertEqual(summary["checks"]["unevaluated"], 1)
        self.assertIsNone(summary["pairedHistory"])
        self.run["results"].pop()
        self.run["runs"] -= 1
        self.assertEqual(analyze(self.fixture, self.run)["checks"]["unevaluated"], 2)

    def test_bad_references_or_invalid_counts(self):
        for field, value in (("runId", "other"), ("repetition", True), ("modelCalls", -1),
                             ("elapsedMicroseconds", 0.2), ("modelUsage", [{}]*50)):
            with self.subTest(field=field), self.assertRaises(ValueError):
                updated = deepcopy(self.run)
                updated["results"][0][field] = value
                analyze(self.fixture, updated)
        for field, value in (("runId", "other"), ("status", "failed"), ("status", "unobserved")):
            with self.subTest(field=field), self.assertRaises(ValueError):
                updated = deepcopy(self.run)
                updated["reportComparison"][0][field] = value
                analyze(self.fixture, updated)
        for trials in ([1, 1], [2], [0]):
            self.run["reportTasks"] = [{"repetition":t} for t in trials]
            with self.assertRaises(ValueError):
                analyze(self.fixture, self.run)
        self.run["reportTasks"] = [{"repetition":1}]
        self.run["reportComparison"][0]["taskMeasurements"] = [{"task":"interview"}]
        with self.assertRaises(ValueError):
            analyze(self.fixture, self.run)

    def test_case_denominators_do_not_cancel(self):
        rows = [r for r in self.run["results"] if r["arm"] == "adaptive"]
        a = next(r for r in rows if r["missedTargets"])
        b = next(r for r in rows if not r["missedTargets"])
        a["keyHistory"]["total"] -= 1
        b["keyHistory"]["total"] += 1
        b["missedTargets"].append(a["missedTargets"].pop())
        summary = analyze(self.fixture, self.run)
        self.assertEqual(summary["checks"]["inconsistent"], 2)
        self.assertIsNone(summary["pairedHistory"])
        self.fixture["results"].append(self.fixture["results"][0])
        with self.assertRaises(ValueError):
            analyze(self.fixture, self.run)

    def test_case_sensitivity_keeps_repetitions_together(self):
        rows = []
        for trial in (1, 2):
            for case in ("a", "b"):
                for arm in ("free_text_only", "static_form", "adaptive", "full_interview"):
                    matched = int((arm == "adaptive") == (case == "a"))
                    rows.append(dict(case=case, arm=arm, repetition=trial,
                                     keyHistory=dict(matched=matched, total=1)))
        summary = paired_history(rows, 2)
        self.assertEqual(summary["adaptive"]["netMatched"], 0)
        self.assertEqual(summary["adaptive"]["more"], 1)
        self.assertEqual(summary["adaptive"]["fewer"], 1)
        self.assertEqual(summary["adaptive"]["targets"], 4)
        self.assertEqual(summary["adaptive"]["leaveOneCaseOutRange"], [-100, 100])
        self.assertEqual(summary["static_form"]["leaveOneCaseOutRange"], [0, 0])

    def test_partial_usage_and_zero_latency(self):
        row = dict(self.run["results"][0], timeToFirstQuestionUs=0, modelCalls=2)
        row["modelUsage"] = [dict(estimatedUSD=0.5, requests=2, retries=1, inputTokens=3, outputTokens=1)]
        metrics = arm_metrics([row])
        self.assertEqual(metrics["operationsWithoutUsage"], 1)
        self.assertEqual(metrics["pricedSubtotalUSD"], .5)
        self.assertIsNone(metrics["modelCostPerCompletedEncounterUSD"])
        row["modelUsage"].append(dict(row["modelUsage"][0], estimatedUSD=None))
        self.assertIsNone(arm_metrics([row])["modelCostPerCompletedEncounterUSD"])
        row["modelUsage"][-1]["estimatedUSD"] = .25
        metrics = arm_metrics([row])
        self.assertEqual(metrics["modelCostPerCompletedEncounterUSD"], .75)
        self.assertIsNone(metrics["costPerClinicianAcceptableBriefUSD"])
        self.run.update(runs=1, results=[row], reportComparison=[])
        self.run["scorecard"]["arms"] = {row["arm"]: metrics}
        result = analyze(self.fixture, self.run, row["case"]+"/"+row["arm"])
        self.assertEqual(result["arms"][row["arm"]]["firstQuestion"]["p50us"], 0)
        self.assertEqual(result["checks"]["inconsistent"], 0)

    def test_review_exit_preserves_private_file(self):
        with tempfile.TemporaryDirectory() as work:
            source, destination = Path(work)/"run", Path(work)/"out"
            source.write_text(json.dumps(self.run))
            cmd = [sys.executable, "scripts/analyze_live.py", FIXTURE, source, "--out", destination]
            self.assertEqual(subprocess.run(cmd, capture_output=True).returncode, 1)
            data = destination.read_bytes()
            self.assertTrue(json.loads(data)["checks"]["reviewRequired"])
            if sys.platform != "win32":
                self.assertEqual(destination.stat().st_mode & 0o077, 0)
            self.assertEqual(subprocess.run(cmd, capture_output=True).returncode, 2)
            self.assertEqual(destination.read_bytes(), data)
