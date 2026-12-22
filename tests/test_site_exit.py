"""Single-host retirement exports must be quiescent, sealed and non-destructive."""
import hashlib
import os
from pathlib import Path
import subprocess
import tempfile
import unittest
from unittest.mock import patch

from scripts.site_exit import HEADER, export_final
from scripts.site_tools import initialize


class SiteExitTests(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        root = Path(tmp.name)
        self.site = root / "site"
        initialize(self.site)
        self.env = {"HEALTHCTL_SITE_DIR": str(self.site)}
        self.out = root / "archive.sealed"
        self.db = "a"*64
        self.archive = HEADER + b"fictional"
        self.checks = [b"25|" + b"b"*64]*2
        self.services = b"db"
        self.error = None
        self.calls = []

    def call(self, cmd, **options):
        self.calls.append(cmd)
        self.assertTrue(options["check"])
        self.assertEqual(options["stderr"],subprocess.PIPE)
        self.assertNotIn("down",cmd)
        self.assertNotIn("stop",cmd)
        self.assertNotIn("up",cmd)
        result=b""
        if "--services" in cmd:
            result=self.services
        elif "-q" in cmd:
            result=self.db.encode()
        elif "psql" in cmd:
            self.assertIn("pg_stat_activity",cmd[-1])
            self.assertIn("model_jobs",cmd[-1])
            self.assertIn("installation_access",cmd[-1])
            result=self.checks.pop(0)
        else:
            self.assertIn("--no-deps",cmd)
            self.assertEqual(cmd[cmd.index("--pull")+1],"never")
            if "sealed-export" in cmd:
                for table in ("sessions","installation_access","org_login_attempts","brief_access","consultation_briefs","visit_answer_checks","chatgpt_vault"):
                    self.assertIn(b"--exclude-table-data=public."+table.encode(),options["input"])
                options["stdout"].write(self.archive)
                if self.error=="dump":
                    raise subprocess.CalledProcessError(1,cmd)
            else:
                self.assertIn("healthctl-archive open",cmd[-1])
                self.assertIn("pg_restore --exit-on-error",cmd[-1])
                self.assertIn("pipefail",cmd[-1])
                if self.error=="partial":
                    options["stdin"].read(5)
                else:
                    self.assertEqual(options["stdin"].read(), self.archive)
                if self.error=="verify":
                    raise subprocess.CalledProcessError(1,cmd)
                if self.error=="collision":
                    self.out.write_bytes(b"another handoff")
        return subprocess.CompletedProcess(cmd,0,result)

    def export(self, project="healthctl-fictional", db=None):
        with patch("scripts.site_exit.subprocess.run",side_effect=self.call):
            return export_final(self.env,project,db or self.db,self.out)

    def test_private_complete_file_and_receipt(self):
        receipt=self.export()
        self.assertEqual(self.out.read_bytes(),self.archive)
        self.assertEqual(self.out.stat().st_mode & 0o777,0o600)
        self.assertEqual(receipt["sha256"],hashlib.sha256(self.archive).hexdigest())
        self.assertEqual(receipt["isolatedRestore"],"pending")
        self.assertEqual(receipt["sourceDisposition"],"retained")
        self.assertFalse(self.checks)
        with self.assertRaises(ValueError):
            self.export()

    def test_reject_running_services_wrong_source_and_active_jobs(self):
        with self.assertRaises(ValueError):
            self.export(project="unrelated")
        with self.assertRaises(ValueError):
            self.export(db="d"*64)
        self.services=b"app\ndb"
        with self.assertRaises(ValueError):
            self.export()
        self.services=b"db"
        self.checks=[b""]
        with self.assertRaises(ValueError):
            self.export()
        self.assertFalse(self.out.exists())
        self.assertFalse(any("run" in cmd for cmd in self.calls))

    def test_outdated_snapshot_is_never_published(self):
        self.checks[1]=b"26|"+b"c"*64
        with self.assertRaisesRegex(ValueError,"source changed"):
            self.export()
        self.assertFalse(self.out.exists())

    def test_no_partial_or_unverified_output(self):
        for fault in ("dump","verify","partial","plain"):
            with self.subTest(fault=fault):
                self.checks=[b"25|"+b"a"*64]
                self.error=fault
                if fault=="plain":
                    self.archive=b"PGDMP"
                with self.assertRaises((ValueError,subprocess.CalledProcessError)):
                    self.export()
                self.assertFalse(self.out.exists())
                self.assertEqual(list(self.out.parent.glob(".exit-*")),[])

    def test_no_overwrite_after_verification(self):
        self.error="collision"
        with self.assertRaises(FileExistsError):
            self.export()
        self.assertEqual(self.out.read_bytes(),b"another handoff")

    def test_keys_links_and_destination_permissions(self):
        self.out.symlink_to(self.site/"untouched")
        with self.assertRaises(ValueError):
            self.export()
        self.out.unlink()
        self.out.parent.chmod(0o755)
        with self.assertRaises(ValueError):
            self.export()
        self.out.parent.chmod(0o700)
        key=self.site/"backup_key"
        key.chmod(0o600)
        key.write_bytes((self.site/"database_password").read_bytes())
        with self.assertRaises(ValueError):
            self.export()
        self.assertFalse(self.calls)

    def test_export_never_runs_scheduler_or_plaintext_fallback(self):
        env=dict(PATH=os.environ["PATH"], BACKUP_DIR=str(self.out.parent), BACKUP_KEEP="2",
                 BACKUP_INTERVAL_HOURS="24")
        script=Path(__file__).resolve().parents[1]/"scripts"/"backup.sh"
        result=subprocess.run(["sh","-s","sealed-export"],input=script.read_bytes(),env=env,capture_output=True,timeout=5)
        self.assertEqual(result.returncode,2)
        self.assertIn(b"final export requires",result.stderr)
        self.assertEqual(result.stdout,b"")
