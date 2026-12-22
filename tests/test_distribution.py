import json
from pathlib import Path
import tempfile
import unittest

from tests import check_distribution as checker

ROOT = Path(__file__).resolve().parents[1]
DOCS = ROOT / "docs/v1"


class DistributionTests(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.root = Path(tmp.name)
        self.receipts = [DOCS / ("recovery-" + variant + "225.json")
                         for variant in ("", "amd-", "first-", "first-amd-")]
        a, b = (checker.read(path) for path in self.receipts[:2])
        self.images = {run["imageID"]: run["preview"] for run in (a, b)}
        self.revision = a["revision"]

    def test_distinct_images_and_baselines(self):
        checker.verify_runs(self.images, self.revision, self.receipts[::-1])
        for paths in (self.receipts[1:], self.receipts[:3] + self.receipts[:1],
                      [DOCS/"recovery-230.json", *self.receipts[1:]]):
            with self.assertRaises(ValueError):
                checker.verify_runs(self.images, self.revision, paths)

    def test_repeated_or_displaced_step_and_partial_failure(self):
        path = self.root / "result.json"
        original = checker.read(self.receipts[0])
        steps = original["passed"]
        for changes in (dict(passed=steps[:-1]), dict(passed=steps[::-1]),
                        dict(passed=steps[:-1] + steps[:1]), dict(synthetic=1),
                        dict(preview="other"), dict(failed=["restore"])):
            path.write_text(json.dumps(dict(original, **changes)))
            with self.assertRaises(ValueError):
                checker.verify_runs(self.images, self.revision, [path, *self.receipts[1:]])

    def test_malformed_or_linked_data(self):
        path = self.root / "result.json"
        path.write_text('{"revision":"a","revision":"b"}')
        with self.assertRaises(ValueError):
            checker.read(path)
        linked = self.root / "other.json"
        linked.symlink_to(self.receipts[0])
        with self.assertRaises(ValueError):
            checker.read(linked)

    def test_inventory_drift(self):
        rows = checker.read(DOCS/"inventory-8c51083.json")["artifacts"]
        names = {entry["file"] for entry in rows}
        self.assertEqual(len(checker.index(rows, names)), 35)
        for row in (rows[-1], dict(rows[0], file="../other"), dict(rows[0], bytes=True),
                    dict(rows[0], sha256="changed")):
            with self.assertRaises(ValueError):
                checker.index([row, *rows[1:]], names)

    def test_wrong_revision_wrong_scope_and_extra_files(self):
        original = checker.read(DOCS/"inventory-8c51083.json")
        for override in (dict(revision="0"*40), dict(scope="approved"), dict(signature="released")):
            with self.assertRaisesRegex(ValueError, "scope or revision"):
                checker.verify_files(self.root, dict(original, **override), self.revision)
        for entry in original["artifacts"]:
            path = self.root / entry["file"]
            path.parent.mkdir(exist_ok=True, parents=True)
            path.write_bytes(b"fixture")
        with self.assertRaisesRegex(ValueError, "differs from inventory"):
            checker.verify_files(self.root, original, self.revision)
        (self.root/"components/linux-arm64/misplaced").touch()
        with self.assertRaisesRegex(ValueError, "directory contents"):
            checker.verify_files(self.root, original, self.revision)
