import json
from pathlib import Path
import unittest

from scripts.check_docs import notice_errors


class NoticeLinks(unittest.TestCase):
    links = json.loads((Path(__file__).resolve().parents[1] / "web/notice-links.json").read_text())

    def test_offline_documents(self):
        for name in ("PRIVACY.md", "docs/use-notice.md"):
            for link in ("../LICENSE", "../PRIVACY.md", "release.md", "https://example.test/info"):
                self.assertEqual([], notice_errors(name, f"[item]({link})", self.links))
            for link in ("docs/v1/transfer.md", "http://example.test/", "//example.test/", r"/\example.test"):
                self.assertEqual([f"{name}:2: unsupported notice link {link}"],
                                 notice_errors(name, f"\n[item]({link})", self.links))
        self.assertEqual([], notice_errors("README.md", "[item](docs/v1/transfer.md)", self.links))
