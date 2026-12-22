import copy
import json
import sys
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(ROOT / "scripts"))
from check_scorecard import compare


class ScorecardGate(unittest.TestCase):
    def test_warning_delivery_expectations_keep_all_prior_cases(self):
        frozen = json.loads((ROOT / "evaluation/release-development-8.json").read_text())
        versioned = json.loads((ROOT / "evaluation/release-development-9.json").read_text())
        self.assertEqual(frozen["scorecard"]["policyVersion"], "development-8")
        frozen["scorecard"]["policyVersion"] = "development-9"
        self.assertEqual(versioned, frozen)

    def test_regressions_cannot_cancel_across_cases(self):
        baseline = json.loads((ROOT / "evaluation/release-fixture-results.json").read_text())
        current = copy.deepcopy(baseline)
        rows = [r for r in current["results"] if r["arm"] == "adaptive"]
        previously_missed = next(row for row in rows if row["missedTargets"])
        previously_missed["missedTargets"] = []
        new_miss = next(row for row in rows if row["case"] != previously_missed["case"])
        new_miss["missedTargets"] = ["a previously captured fact"]
        for field in ("fabricatedFindings", "staleAssessments", "lostWarnings"):
            new_miss[field].append("synthetic regression")
        removed = current["reportComparison"].pop()
        failures, _ = compare(current, baseline)
        for reason in ("fabricatedFindings", "staleAssessments", "lostWarnings", "newly missed"):
            self.assertTrue(any(reason in msg and new_miss["case"] in msg for msg in failures))
        self.assertTrue(any(removed["variant"] in msg for msg in failures))



class CompletenessRegression(unittest.TestCase):
    """A case that covers fewer of the app's expected items fails the check."""

    def test_a_fall_in_completeness_is_a_failure(self):
        baseline = json.loads((ROOT / "evaluation/release-fixture-results.json").read_text())
        row = next(r for r in baseline["results"] if r["arm"] == "adaptive")
        row["completeness"] = {"expected": 20, "answered": 10, "declined": 2, "notAsked": 8}
        same = copy.deepcopy(baseline)
        failures, _ = compare(same, baseline)
        self.assertFalse([f for f in failures if "completeness" in f])
        worse = copy.deepcopy(baseline)
        next(r for r in worse["results"] if r["arm"] == "adaptive")["completeness"] = {"expected": 20, "answered": 9, "declined": 2, "notAsked": 9}
        failures, _ = compare(worse, baseline)
        self.assertTrue(any("history completeness fell from 10 of 20 to 9 of 20" in f for f in failures), failures)
        # A longer checklist with the same share covered is not a fall.
        longer = copy.deepcopy(baseline)
        next(r for r in longer["results"] if r["arm"] == "adaptive")["completeness"] = {"expected": 40, "answered": 20, "declined": 4, "notAsked": 16}
        failures, _ = compare(longer, baseline)
        self.assertFalse([f for f in failures if "completeness" in f])
