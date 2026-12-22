"""scripts/backup.sh keeps snapshots by age, with a minimum count, and fails loudly."""
import os
from pathlib import Path
import stat
import subprocess
import tempfile
import time
import unittest

ROOT = Path(__file__).resolve().parents[1]


class BackupScript(unittest.TestCase):
    def run_once(self, dump_ok=True):
        bin_dir = Path(self.tmp.name) / "bin"
        bin_dir.mkdir(exist_ok=True)
        tools = {
            "pg_dump": "#!/bin/sh\necho synthetic-dump\n" if dump_ok else "#!/bin/sh\nexit 1\n",
            "pg_restore": "#!/bin/sh\ncat >/dev/null 2>&1; exit 0\n",
            "psql": "#!/bin/sh\ncat >/dev/null; exit 0\n",
            "sleep": "#!/bin/sh\nexit 0\n",
        }
        for name, body in tools.items():
            p = bin_dir / name
            if name == "pg_restore" and p.exists():
                continue
            p.write_text(body)
            p.chmod(p.stat().st_mode | stat.S_IEXEC)
        env = dict(os.environ, PATH=str(bin_dir) + os.pathsep + os.environ["PATH"], BACKUP_DIR=str(self.data),
                   BACKUP_KEEP="2", BACKUP_KEEP_DAYS="7", BACKUP_INTERVAL_HOURS="24")
        return subprocess.run(["sh", str(ROOT / "scripts" / "backup.sh"), "once"], env=env, capture_output=True, text=True, timeout=60)

    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.data = Path(self.tmp.name) / "data"
        self.data.mkdir()
        now = time.time()
        for name, age_days in [("clinical-20260101T000000Z.dump", 60), ("clinical-20260201T000000Z.dump", 40),
                               ("clinical-20261120T000000Z.dump", 4), ("clinical-20261122T000000Z.dump", 2)]:
            p = self.data / name
            p.write_text("old")
            os.utime(p, (now - age_days * 86400, now - age_days * 86400))

    def tearDown(self):
        self.tmp.cleanup()

    def test_old_snapshots_go_and_recent_ones_stay(self):
        r = self.run_once()
        self.assertEqual(r.returncode, 0, r.stderr)
        names = sorted(p.name for p in self.data.glob("clinical-*.dump"))
        self.assertNotIn("clinical-20260101T000000Z.dump", names)
        self.assertNotIn("clinical-20260201T000000Z.dump", names)
        self.assertIn("clinical-20261120T000000Z.dump", names, "a recent snapshot beyond the count must stay")
        self.assertEqual(len(names), 3)

    def test_a_failure_is_loud_and_changes_nothing(self):
        before = sorted(p.name for p in self.data.glob("clinical-*.dump"))
        r = self.run_once(dump_ok=False)
        self.assertNotEqual(r.returncode, 0)
        self.assertIn("backup: FAILED", r.stderr)
        self.assertEqual(sorted(p.name for p in self.data.glob("clinical-*.dump")), before)

    def test_cannot_allocate_or_publish_never_prunes(self):
        for command in ("mktemp","ln"):
            fake=Path(self.tmp.name)/"bin"/command
            fake.parent.mkdir(exist_ok=True)
            fake.write_text("#!/bin/sh\nexit 1\n")
            fake.chmod(0o700)
            before={p.name:p.read_bytes() for p in self.data.iterdir()}
            r=self.run_once()
            self.assertNotEqual(r.returncode,0)
            self.assertIn("backup: FAILED",r.stderr)
            self.assertEqual(before,{p.name:p.read_bytes() for p in self.data.iterdir()})
            fake.unlink()

    def fake(self, name, body):
        path = Path(self.tmp.name) / "bin" / name
        path.parent.mkdir(exist_ok=True)
        path.write_text("#!/bin/sh\n" + body + "\n")
        path.chmod(0o700)

    def test_rotation_is_limited_to_regular_calendar_named_archives(self):
        aged = time.time() - 50 * 86400
        names = ["clinical-20151231T210000Z.dump", "clinical-20160229T210000Z.dump"]
        # The first slot belongs to today's new archive. Invalid or linked
        # files must not count toward the other slot.
        for f in self.data.glob("*.dump"):
            f.unlink()
        regular = ["clinical-notadateT000000Z.dump", "clinical-20190229T110000Z.dump",
                   "clinical-20000100T000000Z.dump", "clinical-20000431T120000Z.dump",
                   "clinical-20000101T245960Z.dump", "clinical-20190002T120000Z.dump",
                   "clinical-20190101T020000Z.dump.sealed"]
        for name in names + regular:
            path = self.data / name
            path.write_text("fictional")
            os.utime(path, (aged, aged))
        linked = self.data / "clinical-20191231T080000Z.dump"
        linked.symlink_to(self.data / regular[0])
        directory = self.data / "clinical-20181231T120000Z.dump"
        directory.mkdir()
        (directory / "inside").write_text("preserve")
        self.fake("date", "echo 20261231T120000Z")
        result = self.run_once()
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertTrue(linked.is_symlink())
        self.assertEqual((directory / "inside").read_text(), "preserve")
        for name in regular:
            self.assertTrue((self.data / name).is_file(), name)
        self.assertTrue((self.data / names[1]).is_file())
        self.assertFalse((self.data / names[0]).exists())

    def test_existing_directory_cannot_receive_the_link_or_trigger_pruning(self):
        self.fake("date", "echo 20261231T120000Z")
        folder = self.data / "clinical-20261231T120000Z.dump"
        folder.mkdir()
        before = sorted(self.data.rglob("*"))
        result = self.run_once()
        self.assertNotEqual(result.returncode, 0)
        self.assertIn("backup: FAILED", result.stderr)
        self.assertEqual(before, sorted(self.data.rglob("*")))

    def test_incomplete_snapshot_fails_before_rotation(self):
        # Simulate a dump whose table of contents can be read but whose
        # data stream fails. Require reading the body before publication.
        self.fake("pg_restore", 'if [ "$1" = --list ]; then exit 0; fi\ncat >/dev/null\nexit 1')
        before = sorted(self.data.iterdir())
        result = self.run_once()
        self.assertNotEqual(result.returncode, 0)
        self.assertIn("backup: FAILED", result.stderr)
        self.assertEqual(before, sorted(self.data.iterdir()))

    def test_required_key_cannot_fall_back_to_plain_archive(self):
        env=dict(os.environ, BACKUP_DIR=str(self.data), BACKUP_KEEP="2", BACKUP_INTERVAL_HOURS="24",
                 BACKUP_KEY_REQUIRED="1", BACKUP_KEY_FILE=str(self.data/"missing"))
        r=subprocess.run(["sh",str(ROOT/"scripts"/"backup.sh"),"once"],env=env,capture_output=True,text=True,timeout=10)
        self.assertEqual(r.returncode,2)
        self.assertIn("separate backup encryption key",r.stderr)

    def test_bad_settings_fail_loudly(self):
        env = dict(os.environ, BACKUP_DIR=str(self.data), BACKUP_KEEP="2", BACKUP_KEEP_DAYS="none", BACKUP_INTERVAL_HOURS="24")
        r = subprocess.run(["sh", str(ROOT / "scripts" / "backup.sh"), "once"], env=env, capture_output=True, text=True, timeout=30)
        self.assertEqual(r.returncode, 2)
        self.assertIn("backup: FAILED: BACKUP_KEEP_DAYS", r.stderr)


if __name__ == "__main__":
    unittest.main()
