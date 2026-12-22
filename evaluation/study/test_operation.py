import json
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest

import operation


def rehearsal(audience):
    plan = operation.issue(audience, operation.PLATFORMS[audience][0], "a"*64)
    records = {}
    for i, slot in enumerate(plan["slots"]):
        item = operation.form(audience)
        if audience == "clinical":
            slot.update(practice="solo" if i else "staffed")
        if audience == "enterprise":
            slot.update(day=600, recoveryLimit=60, lossLimit=10)
            item.update(secondOperator=slot["successor"], recoverySeconds=60, lossSeconds=10)
        item.update(outcome="finished", unfamiliar=True, publicOnly=True, clean=True,
                    prerequisites=100, elapsed=1000, waiting=200, retries=1, firstObstacle="none",
                    recovery="yes", edits=1, errors=0, owner="operations", disposition="recorded",
                    evidence="c"*64, understanding=dict.fromkeys(operation.CHECKS, "yes"))
        item["tasks"] = dict.fromkeys(item["tasks"], 700)
        if audience == "personal":
            item["tasks"]["download"] = 100
        records[slot["unit"]] = item
    return plan, records, next(iter(records.values()))


def score(p, r):
    return operation.assess(p, r, set())


class Acceptance(unittest.TestCase):
    def test_complete_can_only_compute_target(self):
        for audience in operation.TASKS:
            p, r, _ = rehearsal(audience)
            got = score(p, r)
            self.assertEqual(got["numericalTarget"], "met")
            self.assertEqual(got["decision"], "rehearsal only")
            p["rehearsal"] = False
            self.assertEqual(score(p, r)["decision"], "pending independent review")

    def test_all_personal_starts_preserved(self):
        p, r, first = rehearsal("personal")
        first.update(outcome="abandoned")
        first["tasks"]["connect"] = None
        got = score(p, r)
        self.assertEqual(got["numericalTarget"], "met")
        self.assertEqual(got["counts"]["connected"], 9)
        self.assertEqual(got["counts"]["abandoned"], 1)
        self.assertEqual(got["medianDownloadToBriefSeconds"], 600)
        list(r.values())[1]["help"] = ["credentials"]
        self.assertEqual(score(p, r)["numericalTarget"], "missed")
        r[p["slots"][0]["unit"]] = None
        self.assertEqual(score(p, r)["numericalTarget"], "incomplete")
        r.pop(p["slots"][0]["unit"])
        with self.assertRaises(ValueError):
            score(p, r)

    def test_median_and_recovery_are_distinct(self):
        p, r, _ = rehearsal("personal")
        for row in list(r.values())[:5]:
            row["tasks"]["brief"] = 701
        self.assertEqual(score(p, r)["medianDownloadToBriefSeconds"], 600.5)
        self.assertEqual(score(p, r)["numericalTarget"], "missed")
        for row in r.values():
            row["tasks"]["brief"] = 600
            row["recovery"] = "unobserved"
        self.assertEqual(score(p, r)["numericalTarget"], "missed")

    def test_one_hour_after_prerequisites_includes_wait(self):
        p, r, first = rehearsal("partner")
        first.update(elapsed=3700, waiting=1100)
        self.assertEqual(score(p, r)["numericalTarget"], "met")
        first.update(elapsed=3701)
        self.assertEqual(score(p, r)["numericalTarget"], "missed")
        first.update(elapsed=3700, clean=False)
        self.assertEqual(score(p, r)["counts"]["assisted"], 1)
        self.assertEqual(score(p, r)["numericalTarget"], "missed")

    def test_both_practices_and_no_repeated_unit(self):
        p, r, _ = rehearsal("clinical")
        p["slots"][0]["practice"] = "solo"
        self.assertEqual(score(p, r)["numericalTarget"], "missed")
        seen = set()
        operation.assess(p, r, seen)
        p["cohort"] = "a"*24
        with self.assertRaises(ValueError):
            operation.assess(p, r, seen)

    def test_operator_and_targets(self):
        p, r, first = rehearsal("enterprise")
        for field, value in [("secondOperator", p["slots"][0]["operator"]), ("lossSeconds", 11),
                             ("recoverySeconds", 61), ("recovery", "no")]:
            self.assertEqual(score(p, {**r, p["slots"][0]["unit"]: {**first, field: value}})
                             ["numericalTarget"], "missed")
        p["slots"][0]["day"] = 599
        self.assertEqual(score(p, r)["numericalTarget"], "missed")
        p["slots"][0]["successor"] = p["slots"][0]["operator"]
        with self.assertRaises(ValueError):
            score(p, r)

    def test_stop_even_if_nine_finish(self):
        p, r, first = rehearsal("personal")
        first.update(events=["loss", "warning"])
        with self.assertRaises(ValueError):
            score(p, r)
        first.update(outcome="stopped")
        self.assertEqual(score(p, r)["numericalTarget"], "stop")

    def test_refuse_free_text_or_inconsistent_timing(self):
        for key, val in [("notes", "private"), ("firstObstacle", "other details"), ("waiting", 1010),
                         ("elapsed", True), ("edits", -1), ("help", ["unknown"]), ("owner", "person")]:
            p, r, row = rehearsal("partner")
            row[key] = val
            with self.assertRaises(ValueError):
                score(p, r)
        with self.assertRaises(ValueError):
            json.loads('{"unit":1,"unit":2}', object_pairs_hook=operation.unique)

    def test_generate_missing_packets_for_both_desktops(self):
        app = [sys.executable, operation.__file__]
        with tempfile.TemporaryDirectory() as folder:
            areas = []
            for platform in ("windows-amd64", "macos-arm64"):
                area = Path(folder) / platform
                subprocess.run([*app, "prepare", "personal", platform, __file__, area], check=True)
                areas.append(area)
            result = subprocess.run([*app, "score", *areas], capture_output=True, text=True)
            self.assertEqual(result.returncode, 1)
            self.assertEqual([v["counts"]["missing"] for v in json.loads(result.stdout)], [10, 10])

    def test_stopped_observation_cannot_be_outvoted_by_nine_successes(self):
        plan, results, row = rehearsal("personal")
        row.update(outcome="stopped", disposition="investigate")
        report = score(plan, results)
        self.assertEqual(report["counts"]["independentCompletions"], 9)
        self.assertEqual(report["numericalTarget"], "stop")
        self.assertFalse(report["seconds"][0]["independentCompletion"])

    def test_evidence_for_each_site_keeps_the_original_limits_and_distinct_clocks(self):
        plan, results, row = rehearsal("enterprise")
        row.update(lossSeconds=11)
        report = score(plan, results)
        first, second = report["seconds"]
        self.assertEqual((first["total"], first["afterPrerequisites"], first["deploymentAfterPrerequisites"]),
                         (1000, 900, 600))
        self.assertEqual((first["lossSeconds"], first["lossLimit"], first["day"]), (11, 10, 600))
        self.assertFalse(first["independentCompletion"])
        self.assertTrue(second["independentCompletion"])
        self.assertTrue(first["successorRecorded"])
        for key in ("operator", "successor", "unit"):
            self.assertNotIn(plan["slots"][0][key], json.dumps(report))

    def test_frozen_plan_detects_later_target_or_scope_changes(self):
        import hashlib
        with tempfile.TemporaryDirectory() as root:
            folder = Path(root)
            sheet = folder / "scope"
            sheet.write_text("Example site")
            receipt = folder / "reference"
            plan, results, _ = rehearsal("enterprise")
            plan["scope"] = hashlib.sha256(sheet.read_bytes()).hexdigest()
            current = folder / "plan.json"
            current.write_text(json.dumps(plan))
            observations = folder / "results.json"
            observations.write_text(json.dumps(dict.fromkeys(results)))
            operation.freeze(folder, sheet, receipt)
            with self.assertRaises(FileExistsError):
                operation.freeze(folder, sheet, receipt)
            observations.write_text(json.dumps(results))
            with self.assertRaises(ValueError):
                operation.freeze(folder, sheet, folder / "late")
            self.assertFalse((folder / "late").exists())
            current.write_text(json.dumps(plan, sort_keys=True, indent=2))
            self.assertEqual(operation.review(folder, sheet, receipt, set())["numericalTarget"], "met")
            for field in ("day", "lossLimit", "recoveryLimit"):
                slot = plan["slots"][0]
                slot[field] += 1
                current.write_text(json.dumps(plan))
                with self.assertRaises(ValueError):
                    operation.review(folder, sheet, receipt, set())
                slot[field] -= 1
            plan["rehearsal"] = False
            current.write_text(json.dumps(plan))
            with self.assertRaises(ValueError):
                operation.review(folder, sheet, receipt, set())
            plan["rehearsal"] = True
            current.write_text(json.dumps(plan))
            sheet.write_text("different instructions")
            with self.assertRaises(ValueError):
                operation.review(folder, sheet, receipt, set())

    def test_verified_groups_return_no_partial_report_after_late_mismatch(self):
        app = [sys.executable, operation.__file__]
        with tempfile.TemporaryDirectory() as root:
            args = []
            for audience, platform in (("personal", "macos-arm64"), ("partner", "clinic")):
                area = Path(root) / platform
                receipt = Path(root) / (platform + ".digest")
                subprocess.run([*app, "prepare", audience, platform, __file__, area], check=True)
                subprocess.run([*app, "freeze", area, __file__, receipt], check=True)
                args += ["--cohort", area, __file__, receipt]
            checked = subprocess.run([*app, "review", *args], capture_output=True, text=True)
            self.assertEqual(checked.returncode, 1)
            reports = json.loads(checked.stdout)
            self.assertEqual([r["slots"] for r in reports], [10, 3])
            self.assertTrue(all(r["planChecked"] and r["numericalTarget"] == "incomplete" for r in reports))
            receipt.write_text("sensitive placeholder")
            rejected = subprocess.run([*app, "review", *args], capture_output=True, text=True)
            self.assertNotEqual(rejected.returncode, 0)
            self.assertEqual(rejected.stdout, "")
            self.assertNotIn("sensitive placeholder", rejected.stderr)
