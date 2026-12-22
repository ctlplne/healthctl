"""Scripted instrument exercises only. No independent participants."""
import contextlib
import io
import json
from pathlib import Path
import tempfile
from types import SimpleNamespace
import unittest
from unittest.mock import patch

import study


class HandoutTest(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        root = Path(tmp.name)
        manifest = study.read(Path(__file__).parent / "practice/case.json")
        case = manifest["cases"][0]
        case["facilitatorKey"]["dataDestination"] = "fictional local server"
        for arm in ("baseline", "candidate"):
            case[arm] = arm + ".txt"
            (root / case[arm]).write_text("Fictional handoff for a local server")
        case["costs"] = {"candidate": dict(modelUSD=1, infrastructureUSD=2, contentMaintenanceUSD=3)}
        study.write(root / "case.json", manifest)
        self.args = SimpleNamespace(manifest=root / "case.json", directory=root / "packets", clinicians=4, users=2)
        self.enterContext(contextlib.redirect_stdout(io.StringIO()))
        study.prepare(self.args)
        self.private = self.args.directory / "facilitator"
        self.plan = study.read(self.private / "plan.json")
        self.tickets = [t for t, p in self.plan["packets"].items() if p["role"] == "clinician" and p["arm"] == "candidate"]
        self.args.ticket = self.tickets[0]

    def collect(self):
        with patch("builtins.input", side_effect=[""] * 8):
            study.collect(self.args)

    def grade(self, reviewer, warning="yes"):
        self.args.reviewer = reviewer
        with patch("builtins.input", side_effect=["4", warning, "no", "no", "no", "yes", "practice"]):
            study.adjudicate(self.args)

    def report(self):
        with contextlib.redirect_stdout(io.StringIO()) as out:
            study.score(self.args)
        return json.loads(out.getvalue())

    def test_handout_checked_at_grading_and_scoring(self):
        self.collect()
        packet = self.plan["packets"][self.args.ticket]
        path = self.args.directory / packet["participant"] / packet["filename"]
        path.write_text("Changed handout")
        with self.assertRaises(ValueError):
            self.grade("a")
        with self.assertRaises(ValueError):
            self.report()

    def test_assignment_and_graded_answers_checked(self):
        self.collect()
        self.grade("a")
        plan = self.private / "plan.json"
        original = plan.read_bytes()
        self.plan["packets"][self.args.ticket]["expectedUrgent"] = False
        plan.write_text(json.dumps(self.plan))
        with self.assertRaises(ValueError):
            self.grade("b")
        with self.assertRaises(ValueError):
            self.report()
        plan.write_bytes(original)
        answers = self.private / f"response-{self.args.ticket}.json"
        changed = study.read(answers)
        changed["answers"]["concern"] = "changed"
        answers.write_text(json.dumps(changed))
        with self.assertRaises(ValueError):
            self.report()

    def test_repeated_reviewer_and_single_reported_miss(self):
        self.collect()
        self.grade("ReviewA")
        for invalid in ("reviewa", "c001", "U001"):
            with self.assertRaises(ValueError):
                self.grade(invalid)
        self.grade("ReviewB", warning="no")
        report = self.report()
        self.assertEqual(report["disagreementPackets"], 1)
        self.assertEqual(report["reviewState"], "stop")
        self.assertEqual(report["reviewAlerts"][0]["issue"], "missedUrgent")
        self.assertEqual(report["reviewAlerts"][0]["reviewer"], "ReviewB")
        self.assertEqual(report["arms"]["candidate"]["urgentDenominator"], 0)

    def test_incomplete_readings_cannot_pass_or_price_all_briefs(self):
        self.collect()
        self.grade("a")
        self.grade("b")
        report = self.report()
        self.assertEqual(report["reviewState"], "incomplete")
        self.assertEqual(report["proposedComparisons"]["missedUrgentCases"]["status"], "pending")
        self.assertEqual(report["packetCounts"], {"unanswered": 5, "agreed": 1})
        self.assertIsNone(report["arms"]["candidate"]["costs"]["costPerClinicianAcceptableBriefUSD"])
        self.args.ticket = self.tickets[1]
        self.collect()
        self.grade("a")
        self.grade("b")
        result = self.report()["arms"]["candidate"]
        self.assertEqual(result["costs"]["costPerClinicianAcceptableBriefUSD"], 6)
        self.assertEqual(result["distinctClinicianReaderCodes"], 2)

    def test_destination_question_only_when_keyed(self):
        self.args.ticket = next(t for t, p in self.plan["packets"].items() if p["role"] == "user" and p["arm"] == "candidate")
        self.collect()
        for code in ("a", "b"):
            self.args.reviewer = code
            with patch("builtins.input", side_effect=["yes", "yes", "no", "practice"]):
                study.adjudicate(self.args)
        report = self.report()
        self.assertEqual(report["arms"]["candidate"]["userDestinationDenominator"], 1)
        self.assertEqual(report["arms"]["candidate"]["userDestinationComprehension"], 0)
        self.assertIsNone(report["arms"]["baseline"]["userDestinationComprehension"])

    def test_abandoned_packet_stays_out_of_grading(self):
        with patch("builtins.input", side_effect=["", EOFError]):
            study.collect(self.args)
        with self.assertRaises(ValueError):
            self.grade("a")
        report = self.report()
        self.assertEqual(report["packetCounts"]["abandoned"], 1)
        self.assertEqual(report["unanswered"], 5)
