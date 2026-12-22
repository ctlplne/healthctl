from contextlib import contextmanager
from pathlib import Path
from subprocess import CompletedProcess
import tempfile
import unittest
from unittest.mock import patch

from scripts import synthetic


class LabStart(unittest.TestCase):
    @contextmanager
    def project(self, clinic=False, services="", volume=False):
        with tempfile.TemporaryDirectory() as tmp, patch.object(synthetic, "ROOT", Path(tmp)), \
                patch.object(synthetic, "source_revision", return_value="c"*40):
            base, _ = synthetic.installation(True, clinic)
            location = Path(tmp) / "build/v1" / ("practice" if clinic else "personal")
            changes = []

            def invoke(args, **kwargs):
                if args[:len(base)] == base:
                    cmd = args[len(base):]
                    if cmd[:3] == ["ps", "--all", "--services"]:
                        self.assertEqual(cmd[3:], ["app", "db"])
                        return CompletedProcess(args, 0, stdout=services)
                    changes.append(cmd)
                    return CompletedProcess(args, 0)
                self.assertEqual(args[:3], ["docker", "volume", "ls"])
                self.assertIn("label=com.docker.compose.project=" + base[5], args)
                return CompletedProcess(args, 0, stdout="volume\n" if volume else "")

            with patch.object(synthetic.subprocess, "run", side_effect=invoke), \
                    patch("sys.argv", ["synthetic.py", "up"] + (["--clinic"] if clinic else [])):
                yield location, changes

    def test_restart_uses_the_existing_containers(self):
        for clinic in (True, False):
            with self.project(clinic, "db\napp\n", True) as (_, changes):
                synthetic.main()
                self.assertEqual(changes, [["start", "--wait", "db", "app"]])

    def test_new_install_can_build_once(self):
        # Compose emits one newline for --services on a new project.
        with self.project(services="\n") as (_, changes):
            synthetic.main()
            self.assertEqual(changes, [["up", "--build", "-d", "--wait", "app"]])
            with self.assertRaises(SystemExit):
                synthetic.main()
            self.assertEqual(len(changes), 1)

    def test_refuse_to_replace_partial_or_detached_installation(self):
        for names, volume in [("db", True), ("app", False), ("", True), ("app\ndb\napp", True)]:
            with self.project(False, names, volume) as (_, changes):
                with self.assertRaises(SystemExit):
                    synthetic.main()
                self.assertEqual(changes, [])

    def test_interrupted_maintenance_stays_closed(self):
        for phase in ("prepared", "switching", "other"):
            with self.project(True, "app\ndb\n", True) as (location, changes):
                state = location / ".upgrade" / "last.json"
                synthetic.upgrade.protect(state)
                synthetic.upgrade.write_state(state, {"phase": phase})
                with self.assertRaises(SystemExit):
                    synthetic.main()
                self.assertEqual(changes, [])

    def test_unavailable_maintenance_lock(self):
        import fcntl
        with self.project(False, "app\ndb\n", True) as (location, changes):
            state = location / ".upgrade" / "last.json"
            synthetic.upgrade.protect(state)
            with (state.parent / "lock").open("ab") as lock:
                fcntl.flock(lock, fcntl.LOCK_EX)
                with self.assertRaises(SystemExit):
                    synthetic.main()
            self.assertEqual(changes, [])

    def test_do_not_regenerate_missing_installation_keys(self):
        with self.project(True) as (location, changes):
            (location / "install.json").rename(location / "install.saved")
            (location / "snapshots").mkdir()
            with self.assertRaises(SystemExit):
                synthetic.main()
            self.assertFalse((location / "install.json").exists())
            self.assertEqual(changes, [])
