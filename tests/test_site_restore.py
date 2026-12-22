"""Recovery must authenticate before passing a complete dump to pg_restore."""
import os
import subprocess
import tempfile
import unittest
from unittest.mock import patch

from scripts.site_restore import restore


class SiteRestoreTests(unittest.TestCase):
    def exercise(self, *, corrupt=False, busy=False, existing=False):
        commands=[]
        dump=b"PGDMP"+b"fictional"*100000
        archive=b"test sealed copy"
        def run(cmd,**kwargs):
            result=b""
            if "ps" in cmd:
                result=b"db\napp" if busy else b"db"
            elif "psql" in cmd:
                result=b"f" if existing else b"t"
            elif "backup" in cmd:
                self.assertEqual(os.read(kwargs["stdin"].fileno(),len(archive)),archive)
                os.write(kwargs["stdout"].fileno(),dump)
                if corrupt:
                    raise subprocess.CalledProcessError(1,cmd)
                commands.append("authenticated")
            elif "pg_restore" in cmd:
                self.assertEqual(commands,["authenticated"])
                self.assertIn("--single-transaction",cmd)
                self.assertEqual(os.read(kwargs["stdin"].fileno(),len(dump)),dump)
                commands.append("restored")
            elif "prepare-restore" in cmd:
                commands.append("marked")
            else:
                self.fail(cmd)
            return subprocess.CompletedProcess(cmd,0,result,b"")
        with tempfile.TemporaryFile(buffering=0) as file, patch("scripts.site_restore.subprocess.run",side_effect=run):
            file.write(archive)
            file.seek(0)
            if corrupt or busy or existing:
                with self.assertRaises(subprocess.CalledProcessError if corrupt else ValueError):
                    restore({},"healthctl-demo-recovery",file)
                self.assertEqual(commands,[])
            else:
                restore({},"healthctl-demo-recovery",file)
                self.assertEqual(commands,["authenticated","restored","marked"])

    def test_descriptor_at_first_byte(self):
        self.exercise()

    def test_reject_bad_archive_even_if_its_prefix_is_a_dump(self):
        self.exercise(corrupt=True)

    def test_refuse_in_place_restore(self):
        self.exercise(busy=True)
        self.exercise(existing=True)
        with self.assertRaises(ValueError):
            restore({},"healthctl-demo",None)
