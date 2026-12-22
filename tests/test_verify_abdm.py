import json
from pathlib import Path
from tempfile import TemporaryDirectory
import unittest

from scripts import verify_abdm as check


class ProfileTests(unittest.TestCase):
    def setUp(self):
        self.temp = TemporaryDirectory()
        self.addCleanup(self.temp.cleanup)
        self.root = Path(self.temp.name)
        for name, (profile, code) in check.CASES.items():
            bundle = {"meta": {"profile": [check.BASE + "DocumentBundle"], "versionId": "5"},
                      "entry": [{"resource": {"meta": {"profile": [check.BASE + profile]},
                                              "type": {"coding": [{"code": code}]}}}]}
            (self.root / name).write_text(json.dumps(bundle))
        self.expected = check.controls(self.root)
        self.bundle = {"resourceType": "Bundle", "type": "collection", "entry": []}
        for file, (errors, notes) in self.expected.items():
            item = {"resourceType": "OperationOutcome", "extension": [
                {"url": check.FILE, "valueString": "/input/" + file},
                {"url": check.VERSION, "valueString": "FHIR Validation tool Version 7.0.6 (fixture)"}],
                "issue": [{"severity": level, "code": code, "details": {"text": text}}
                          for level, messages in [("information", notes), ("error", errors)]
                          for code, text in messages]}
            self.bundle["entry"].append({"resource": item})

    def test_four_documents_and_independent_controls(self):
        self.assertEqual(set(check.CASES), {"abdm-sample.json", "abdm-report.json", "health-document.json", "abdm-carer.json"})
        self.assertEqual(len(self.expected), 12)
        for name, (_, code) in check.CASES.items():
            for prefix in ("", "revision-", "type-"):
                sample = json.loads((self.root / (prefix + name)).read_text())
                self.assertEqual("versionId" in sample["meta"], prefix != "revision-")
                actual = sample["entry"][0]["resource"]["type"]["coding"][0]["code"]
                self.assertEqual(actual, "0" if prefix == "type-" else code)
        self.bundle["entry"].reverse()
        check.evaluate(self.bundle, self.expected)

    def test_section_counts_are_specific_to_each_document(self):
        for file, count in (("abdm-carer.json", 4), ("abdm-sample.json", 2), ("abdm-report.json", 2),
                            ("health-document.json", 0)):
            for prefix in ("", "revision-", "type-"):
                self.assertEqual(self.expected[prefix + file][1].count(check.SECTION), count)

    def test_missing_or_duplicate_outcomes_fail(self):
        self.bundle["entry"].pop()
        with self.assertRaisesRegex(ValueError, "Missing validation"):
            check.evaluate(self.bundle, self.expected)
        self.bundle["entry"].append(self.bundle["entry"][0])
        with self.assertRaisesRegex(ValueError, "Duplicate"):
            check.evaluate(self.bundle, self.expected)

    def test_degraded_validation_and_unexpected_issues_fail(self):
        issue = self.bundle["entry"][0]["resource"]["issue"][0]
        for level in ("information", "warning", "error", "fatal"):
            issue.update(severity=level, details={"text": "Profile could not be found"})
            with self.assertRaisesRegex(ValueError, "unexpected issues"):
                check.evaluate(self.bundle, self.expected)

    def test_exit_success_without_profile_rejection_fails(self):
        self.bundle["entry"][1]["resource"]["issue"].pop()
        with self.assertRaisesRegex(ValueError, "missing.*versionId"):
            check.evaluate(self.bundle, self.expected)

    def test_unpinned_or_linked_package_rejected_before_staging(self):
        name = next(iter(check.PACKAGES))
        source = self.root / "packages"
        source.mkdir()
        (source / name).write_bytes(b"unapproved")
        with self.assertRaisesRegex(ValueError, "digest"):
            check.stage(source, self.root)
        (source / name).unlink()
        (source / name).symlink_to(self.root / "health-document.json")
        with self.assertRaisesRegex(ValueError, "unexpected"):
            check.stage(source, self.root)
        self.assertFalse((self.root / name).exists())
