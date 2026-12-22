import collections
import contextlib
import io
import json
import sys
from unittest.mock import patch
from pathlib import Path
import tempfile
import unittest
import interview


class InterviewTest(unittest.TestCase):
    def test_allocation_masking_and_individual_failures(self):
        with tempfile.TemporaryDirectory() as temp:
            folder = Path(temp) / "run"
            interview.prepare(folder, 8, 13, interview.PRACTICE)
            mapping = interview.get(folder / "facilitator/allocation.json")
            cells = collections.Counter(
                (r["case"], r["arm"], r["variant"]) for r in mapping.values()
            )
            self.assertEqual(len(cells), 16)
            self.assertEqual(set(cells.values()), {1})
            t = next(iter(mapping))
            interview.put(
                folder / ("grade-" + t + ".json"),
                dict(
                    usableWithoutRetake=False,
                    repeatedQuestions=1,
                    missedFacts=["timing"],
                    fabricatedFindings=["fainting"],
                    staleAssessments=["old revision"],
                    lostWarnings=["omitted warning"],
                ),
            )
            interview.put(
                folder / ("timing-" + t + ".json"), dict(seconds=12, cost=None)
            )
            report = interview.score(folder)
            self.assertEqual(len(report["cases"]), 16)
            self.assertEqual(len(report["failures"]), 3)
            self.assertIsNone(report["arms"][mapping[t]["arm"]]["costPerUsableBrief"])

    def setUp(self):
        run = tempfile.TemporaryDirectory()
        self.addCleanup(run.cleanup)
        self.folder = Path(run.name) / "comparison"
        interview.prepare(self.folder, 8, 21, interview.PRACTICE)
        self.mapping = interview.get(self.folder / "facilitator/allocation.json")
        self.arm = interview.ARMS[0]
        self.tickets = [t for t, item in self.mapping.items() if item["arm"] == self.arm]
        self.brief = Path(run.name) / "practice.txt"
        self.brief.write_text("Fictional practice handoff")

    def command(self, action, t, *args, lost=False):
        with patch.object(sys, "argv", ["interview.py", action, str(self.folder), t, *map(str, args)]), \
                patch("builtins.input", side_effect=["", "", "", "missing" if lost else "", "0", "yes"]), \
                contextlib.redirect_stdout(io.StringIO()), contextlib.redirect_stderr(io.StringIO()):
            interview.main()

    def test_abandoned_cost_and_incomplete_arms(self):
        t = self.tickets[0]
        self.command("start", t)
        self.command("abandon", t, "--cost", "2")
        with self.assertRaises(SystemExit):
            self.command("grade", t)
        report = interview.score(self.folder)
        self.assertEqual(set(report["arms"]), set(interview.ARMS))
        totals = report["arms"][self.arm]
        self.assertEqual((totals["assigned"], totals["abandoned"], totals["graded"], totals["ungraded"]), (4, 1, 0, 3))
        self.assertIsNone(totals["fractionUsable"])
        for ticket in self.tickets[1:]:
            self.command("start", ticket)
            self.command("finish", ticket, "--brief", self.brief, "--cost", "1")
            self.assertIsNone(interview.score(self.folder)["arms"][self.arm]["costPerUsableBrief"])
            self.command("grade", ticket)
        totals = interview.score(self.folder)["arms"][self.arm]
        self.assertEqual(totals["costPerUsableBrief"], 5 / 3)
        self.assertEqual(totals["completed"], 3)

    def test_lost_warning_stops_cost_result_and_changed_material_stops_scoring(self):
        for t in self.tickets:
            self.command("start", t)
            self.command("finish", t, "--brief", self.brief, "--cost", "2")
            self.command("grade", t, lost=t == self.tickets[-1])
        totals = interview.score(self.folder)["arms"][self.arm]
        self.assertEqual(totals["usableWithoutRetake"], 4)
        self.assertEqual(totals["reviewStops"], 1)
        self.assertEqual(interview.score(self.folder)["reviewState"], "stop")
        self.assertIsNone(totals["costPerUsableBrief"])
        for name, key, value in [("timing", "cost", 0), ("packet", "brief", "changed"), ("grade", "arm", "plain-chat")]:
            path = self.folder / f"{name}-{t}.json"
            original = path.read_bytes()
            path.write_text(json.dumps({**interview.get(path), key: value}))
            with self.assertRaises(ValueError):
                interview.score(self.folder)
            path.write_bytes(original)

    def test_invalid_cost_does_not_write_a_packet(self):
        t = self.tickets[0]
        self.command("start", t)
        for invalid in ("nan", "inf", "-1"):
            with self.assertRaises(SystemExit):
                self.command("finish", t, "--brief", self.brief, "--cost", invalid)
        self.assertFalse((self.folder / f"packet-{t}.json").exists())
        self.assertFalse((self.folder / f"timing-{t}.json").exists())

    def test_incomplete_block_does_not_silently_reduce_the_denominator(self):
        path = self.folder / "facilitator/allocation.json"
        del self.mapping[self.tickets[0]]
        path.write_text(json.dumps(self.mapping))
        with self.assertRaises(ValueError):
            interview.score(self.folder)

    def test_incomplete_command_retains_a_machine_readable_result(self):
        with patch.object(sys, "argv", ["interview.py", "score", str(self.folder)]), \
                contextlib.redirect_stdout(io.StringIO()) as log, self.assertRaises(SystemExit) as result:
            interview.main()
        self.assertEqual(result.exception.code, 1)
        self.assertEqual(json.loads(log.getvalue())["reviewState"], "incomplete")
