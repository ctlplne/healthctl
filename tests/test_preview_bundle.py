import json
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch

from scripts import preview_bundle as bundle


class Preview(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.root = Path(tmp.name)
        self.revision = "c" * 40
        for name in bundle.FILES:
            (self.root / name).write_text("fictional preview")
        self.names = ["react", "github.com/jackc/pgx/v5", "github.com/crewjam/saml",
                      "tesseract-ocr", "tesseract-ocr-eng", "poppler-utils", "nih-adult-reference"]
        self.inventory(self.names)
        self.image = bundle.tag(self.revision, "amd64")
        self.image_id = "sha256:" + "a" * 64
        self.manifest = self.root / "manifest.json"
        self.manifest.write_text(json.dumps(dict(
            revision=self.revision, profile=bundle.PROFILE, arch="amd64", image=self.image,
            components=len(self.names), imageID=self.image_id,
            sha256={name: bundle.digest(self.root / name) for name in bundle.FILES})))
        self.expected = bundle.digest(self.manifest)

    def inventory(self, names):
        (self.root / "app.spdx.json").write_text(json.dumps(
            dict(spdxVersion="SPDX-2.3", packages=[{"name": n} for n in names])))

    def test_verified_archive(self):
        self.assertEqual(bundle.verify(self.root, self.expected)["image"], self.image)
        with self.assertRaises(ValueError):
            bundle.verify(self.root, "0" * 64)
        (self.root / "app.tar").write_bytes(b"changed")
        with self.assertRaises(ValueError):
            bundle.verify(self.root, self.expected)

    def test_no_links_or_extra_files(self):
        (self.root / "extra").touch()
        with self.assertRaises(ValueError):
            bundle.verify(self.root, self.expected)
        (self.root / "extra").unlink()
        notice = self.root / "use-notice.md"
        notice.unlink()
        notice.symlink_to("LICENSE")
        with self.assertRaises(ValueError):
            bundle.verify(self.root, self.expected)

    def test_inventory_must_match_profile(self):
        for names in [self.names[1:], self.names + ["whisper.cpp"], self.names + ["ggml-base.en-q5_1.bin"]]:
            self.inventory(names)
            with self.assertRaises(ValueError):
                bundle.check_inventory(self.root / "app.spdx.json")

    def test_staged_image_must_match_source_and_architecture(self):
        labels = {"org.opencontainers.image.revision": self.revision,
                  "org.ctlplne.healthctl.profile": "synthetic-preview"}
        record = dict(Os="linux", Architecture="amd64", Id=self.image_id, Config=dict(Labels=labels))
        with patch.object(bundle, "inspect", return_value=record):
            self.assertEqual(bundle.check_image(self.image, self.revision), self.image_id)
            with self.assertRaises(ValueError):
                bundle.check_image(bundle.tag(self.revision, "arm64"), self.revision)
            labels["org.opencontainers.image.revision"] = "c" * 39 + "d"
            with self.assertRaises(ValueError):
                bundle.check_image(self.image, self.revision)


class DisconnectedTransfer(unittest.TestCase):
    def test_preview_delivery_selects_only_verified_components(self):
        from datetime import datetime, timezone
        from scripts.verify_update import manifest

        with tempfile.TemporaryDirectory() as folder:
            source = Path(folder)
            for name in [*bundle.FILES, "manifest.json", "leave-out"]:
                (source / name).write_text("synthetic " + name)
            stamp = datetime(2026, 12, 21, 0, 0, tzinfo=timezone.utc)
            body = manifest(source, dict(arch="arm64", revision="1" * 40), stamp)
            record = json.loads(body)
            self.assertEqual(record["validFrom"], "2026-12-20T23:55:00Z")
            self.assertEqual(record["expires"], "2026-12-21T01:00:00Z")
            self.assertEqual(record["channel"], "synthetic-drill")
            self.assertEqual(record["platform"], "linux-arm64")
            self.assertEqual({x["name"] for x in record["files"]}, {*bundle.FILES, "manifest.json"})
            for row in record["files"]:
                self.assertEqual(row["sha256"], bundle.digest(source / row["name"]))
                self.assertEqual(row["bytes"], (source / row["name"]).stat().st_size)

    def test_manifest_pin_checked_before_fixture_signing(self):
        from scripts.verify_update import prepare

        with tempfile.TemporaryDirectory() as folder:
            source = Path(folder)
            (source / "manifest.json").write_bytes(b"{}")
            with patch("scripts.verify_update.subprocess.run") as run, self.assertRaises(ValueError):
                prepare(source, "0"*64, source)
            run.assert_not_called()
            self.assertFalse((source / "delivery").exists())
