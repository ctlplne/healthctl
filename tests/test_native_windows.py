from pathlib import Path
import tempfile
import unittest

from scripts.build_native_windows import REQUIRED, runtime_inventory, stage_runtime


class NativeStaging(unittest.TestCase):
    def setUp(self):
        folder = tempfile.TemporaryDirectory()
        self.addCleanup(folder.cleanup)
        self.runtime = Path(folder.name) / "runtime"
        self.dest = Path(folder.name) / "dest"
        for entry in REQUIRED:
            target = self.runtime / entry
            target.parent.mkdir(parents=True, exist_ok=True)
            target.write_bytes(b"fictional runtime fixture")
        self.approved = runtime_inventory(self.runtime)

    def test_exact_tree(self):
        stage_runtime(self.runtime, self.dest, self.approved)
        self.assertEqual(self.approved, runtime_inventory(self.dest))

    def test_missing_notice(self):
        (self.runtime / "notices/PostgreSQL.txt").unlink()
        with self.assertRaises(ValueError):
            runtime_inventory(self.runtime)

    def test_unexpected_entry(self):
        (self.runtime / "extra").write_bytes(b"extra")
        with self.assertRaises(ValueError):
            stage_runtime(self.runtime, self.dest, self.approved)
        self.assertFalse(self.dest.exists())

    def test_modified_file(self):
        (self.runtime / "bin/libpq.dll").write_bytes(b"different")
        with self.assertRaises(ValueError):
            stage_runtime(self.runtime, self.dest, self.approved)
        self.assertFalse(self.dest.exists())

    def test_link(self):
        (self.runtime / "alias").symlink_to(self.runtime / "bin/libpq.dll")
        with self.assertRaises(ValueError):
            runtime_inventory(self.runtime)


class ReaderStaging(unittest.TestCase):
    def setUp(self):
        from scripts.build_native_windows import reader_inventory, READER_FILES
        folder = tempfile.TemporaryDirectory()
        self.addCleanup(folder.cleanup)
        self.reader = Path(folder.name) / "Portable reader"
        self.dest = Path(folder.name) / "packaged"
        for name in READER_FILES:
            target = self.reader / name
            target.parent.mkdir(parents=True, exist_ok=True)
            target.write_bytes(b"sample")
        (self.reader / "versions.json").write_bytes(
            b'{"Poppler":"1.0","Tesseract":"2.0","Leptonica":"3.0"}')
        self.digest = reader_inventory(self.reader)

    def test_inventory_agrees_with_controller(self):
        from scripts.build_native_windows import reader_inventory, stage_reader
        stage_reader(self.reader, self.dest, self.digest)
        self.assertEqual(reader_inventory(self.dest), self.digest)
        self.assertEqual(self.digest, "2ad142366563ee68d3dbb6a0356645b651770572ac00526692f90f4fb03f8798")

    def test_changed_and_missing(self):
        from scripts.build_native_windows import reader_inventory, stage_reader
        (self.reader/"bin/ocr.dll").write_bytes(b"new")
        with self.assertRaises(ValueError):
            stage_reader(self.reader, self.dest, self.digest)
        self.assertFalse(self.dest.exists())
        (self.reader/"notices/English.txt").unlink()
        with self.assertRaises(ValueError):
            reader_inventory(self.reader)

    def test_unapproved_data_and_links(self):
        from scripts.build_native_windows import reader_inventory
        data = self.reader / "tessdata/new.traineddata"
        data.write_bytes(b"not included")
        with self.assertRaises(ValueError):
            reader_inventory(self.reader)
        data.unlink()
        (self.reader/"bin/alias").symlink_to(self.reader/"bin/pdfinfo.exe")
        with self.assertRaises(ValueError):
            reader_inventory(self.reader)

    def test_versions_declared_before_running_tools(self):
        from scripts.build_native_windows import reader_inventory
        (self.reader/"versions.json").write_bytes(b'{"Poppler":"1.0"}')
        with self.assertRaises(ValueError):
            reader_inventory(self.reader)
