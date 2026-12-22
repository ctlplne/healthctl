"""Check the 1.0 release record for omissions and contradictory decisions.

These are consistency checks. They do not confer approval on an installation.
"""
from pathlib import Path
import re
import unittest


DOCS = Path(__file__).resolve().parents[1] / "docs/v1"
STATES = {"pending", "implemented", "verified", "failed", "blocked", "outside approved scope"}
GATES = {f"D{i}" for i in range(1, 9)}


def cells(line):
    # Regexes in test commands use Markdown's escaped pipe.
    return [cell.strip() for cell in re.split(r"(?<!\\)\|", line.strip()[1:-1])]


class Requirements(unittest.TestCase):
    def setUp(self):
        source = (DOCS / "matrix.md").read_text()
        self.assertRegex(source, r"^# 1\.0 requirements and results · revision [1-9][0-9]*\n")
        self.states = {}
        for number, line in enumerate(source.splitlines(), 1):
            if not line.startswith("| ") or line.startswith("| ID |"):
                continue
            with self.subTest(line=number):
                self.assertTrue(line.endswith("|"))
                fields = cells(line)
                self.assertEqual(len(fields), 10)
                self.assertTrue(all(fields), "An evidence field is blank")
                key, state = fields[0], fields[5]
                self.assertNotIn(key, self.states)
                self.assertIn(state, STATES)
                self.states[key] = state

    def test_specification_and_legacy_coverage(self):
        required = set("§2 §3 API E4B 26B AIR IMG UP UE UC UO".split()) | GATES
        for family, count in {
            "ARCH": 5, "HIS": 4, "SAFE": 3, "REC": 5, "EVD": 4, "CLN": 3, "MED": 2,
            "DOC": 1, "GOV": 4, "INT": 1, "OPS": 6, "MOD": 4,
        }.items():
            required.update(f"{family}-{i:02d}" for i in range(1, count + 1))
        for family, count in {"J": 8, "W": 15, "A": 6, "QA": 6, "R": 4}.items():
            required.update(f"{family}{i}" for i in range(1, count + 1))
        required.update(f"M{i}" for i in range(10))
        self.assertEqual(required - self.states.keys(), set())

    def test_decisions_match_current_matrix(self):
        # Historical tables deliberately retain earlier decisions.
        section = (DOCS / "decision.md").read_text().split(
            "## Decisions against the definition of done\n", 1
        )[1].split("<details>", 1)[0]
        current = {}
        for line in section.splitlines():
            if line.startswith("| D"):
                name, state, evidence = cells(line)
                key = name.split()[0]
                self.assertNotIn(key, current)
                self.assertTrue(evidence)
                current[key] = state.lower()
        self.assertEqual(current, {key: self.states[key] for key in GATES})

    def test_scoped_results_cannot_approve_the_whole_gate(self):
        for decision, prerequisites in {
            "D5": ["API"],
            "D6": ["E4B", "26B", "AIR", "IMG"],
            "D7": ["UP", "UE", "UC", "UO"],
            "D8": ["R1", "R2", "R3", "R4"],
        }.items():
            if any(self.states[key] in ("failed", "blocked", "pending") for key in prerequisites):
                self.assertNotEqual(self.states[decision], "verified", decision)
