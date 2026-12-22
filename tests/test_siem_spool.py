import json
import os
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch

from scripts import siem_spool as spool


def page(start=1, size=3, count=None):
    rows = [dict(index=i, category="audit_export", role="auditor", at="2026-12-21T12:10:01.12345Z")
            for i in range(start, start + size)]
    last = rows[-1]["index"]
    count = count or last
    rows.append(dict(count=count, checkpoint=str(count) + "." + "a" * 64, more=last < count))
    return b"".join(json.dumps(row).encode("ascii") + b"\n" for row in rows)


@unittest.skipUnless(os.name == "posix", "POSIX file collector")
class Collector(unittest.TestCase):
    def setUp(self):
        folder = tempfile.TemporaryDirectory()
        self.addCleanup(folder.cleanup)
        self.root = Path(folder.name) / "private"
        spool.initialize(self.root)

    def test_pages_resume_without_raw_checkpoints_or_duplicates(self):
        first = page(size=1000, count=1003)
        self.assertEqual(spool.publish(self.root, first), (1000, True, True))
        self.assertEqual(spool.publish(self.root, first), (1000, True, False))
        self.assertEqual(spool.publish(self.root, page(1001)), (1003, False, True))
        rows = [json.loads(line) for p in self.root.glob("[0-9]*/events.ndjson") for line in p.read_bytes().splitlines()]
        self.assertEqual(len(rows), 1003)
        self.assertEqual(len({r["eventId"] for r in rows}), 1003)
        self.assertTrue(all("checkpoint" not in r for r in rows))
        with self.assertRaises(ValueError):
            spool.publish(self.root, first)

    def test_reject_unsafe_or_incomplete_files_before_publishing(self):
        data = page()
        for raw in [data[:-1], page(start=2), page(count=9), data.replace(b"auditor", b"fictional name"),
                    data.replace(b"audit_export", b"private"), data.replace(b'"index": 2', b'"index": 1'),
                    data.replace(b'"index": 1', b'"index": true'), data.replace(b'"index": 1', b'"index": 1, "index": 1'),
                    data.replace(b'"role"', b'"freeText":"private","role"'), data.replace(b"2026-12", b"2026-19")]:
            with self.assertRaises(ValueError):
                spool.publish(self.root, raw)
        self.assertEqual(list(self.root.iterdir()), [self.root / "installation"])

    def test_interruption_then_duplicate_conflict_and_roll_back(self):
        with patch.object(spool, "save", side_effect=OSError("no space")):
            with self.assertRaises(OSError):
                spool.publish(self.root, page())
        self.assertEqual(spool.publish(self.root, page()), (3, False, True))
        for raw in [page().replace(b"auditor", b"staff"), page(3), page(5)]:
            with self.assertRaises(ValueError):
                spool.publish(self.root, raw)
        (next(self.root.glob("[0-9]*/events.ndjson"))).write_bytes(b"changed")
        with self.assertRaises(ValueError):
            spool.publish(self.root, page(4))

    def test_no_public_spool(self):
        self.root.chmod(0o755)
        with self.assertRaises(ValueError):
            spool.publish(self.root, page())
