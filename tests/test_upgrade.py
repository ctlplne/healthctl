"""scripts/upgrade.py snapshots before it changes anything and can roll back."""
import datetime
import importlib.util
import json
from pathlib import Path
import tempfile
import unittest
from types import SimpleNamespace

ROOT = Path(__file__).resolve().parents[1]
spec = importlib.util.spec_from_file_location("upgrade", ROOT / "scripts" / "upgrade.py")
upgrade = importlib.util.module_from_spec(spec)
spec.loader.exec_module(upgrade)


class Recorder:
    def __init__(self, fail_on=None):
        self.calls, self.fail_on = [], fail_on

    def __call__(self, cmd, stdin=None, stdout=None):
        joined = " ".join(cmd)
        self.calls.append(joined)
        if self.fail_on and self.fail_on in joined:
            raise upgrade.Failed(joined + " failed")
        if cmd[-1] == "check-rollback-scope":
            return SimpleNamespace(stdout=b"rollback-scope-v1-ok\n")
        if stdout is not None:
            stdout.write(b"PGDMP synthetic dump")


class UpgradeTests(unittest.TestCase):
    def setUp(self):
        self.dir = tempfile.TemporaryDirectory()
        self.folder = Path(self.dir.name)
        upgrade.STATE = self.folder / ".upgrade" / "last.json"
        self.now = datetime.datetime(2026, 11, 24, 12, 0, tzinfo=datetime.timezone.utc)

    def tearDown(self):
        self.dir.cleanup()

    def test_snapshot_comes_before_any_change(self):
        run = Recorder()
        snap = upgrade.upgrade(run, self.now, self.folder)
        dump = next(i for i, c in enumerate(run.calls) if "pg_dump" in c)
        verify = next(i for i, c in enumerate(run.calls) if "pg_restore --list" in c)
        build = next(i for i, c in enumerate(run.calls) if "compose build" in c)
        self.assertLess(dump, verify)
        self.assertLess(verify, build)
        self.assertTrue(snap.exists() and snap.name == "pre-upgrade-20261124T120000Z.dump")
        self.assertEqual(snap.stat().st_mode & 0o777, 0o600)
        state = json.loads(upgrade.STATE.read_text())
        self.assertEqual(state["image"], "clinical-history-app:previous")

    def test_a_failed_snapshot_stops_the_upgrade(self):
        run = Recorder(fail_on="pg_restore --list")
        with self.assertRaises(upgrade.Failed):
            upgrade.upgrade(run, self.now, self.folder)
        self.assertFalse(any("compose build" in c or "docker tag" in c for c in run.calls))
        self.assertFalse(upgrade.STATE.exists())

    def test_rollback_restores_data_then_the_previous_image(self):
        upgrade.upgrade(Recorder(), self.now, self.folder)
        run = Recorder()
        upgrade.rollback(run)
        order = [next(i for i, c in enumerate(run.calls) if key in c) for key in ("stop app", "dropdb", "createdb", "pg_restore -U", "docker tag clinical-history-app:previous", "up -d --no-build")]
        self.assertEqual(order, sorted(order))

    def test_failed_scope_review_blocks_previous_image_and_switch(self):
        upgrade.upgrade(Recorder(), self.now, self.folder)
        run = Recorder(fail_on="app check-rollback-scope")
        with self.assertRaisesRegex(upgrade.Failed, "specialist"):
            upgrade.rollback(run)
        self.assertIn("PGDATABASE=healthctl_stage_", run.calls[-1])
        self.assertFalse(any("app check-key" in c or "ALTER DATABASE" in c or "docker tag" in c for c in run.calls))
        self.assertEqual(json.loads(upgrade.STATE.read_text())["phase"], "upgraded")

    def test_unchecked_interrupted_switch_is_never_resumed(self):
        upgrade.upgrade(Recorder(), self.now, self.folder)
        info = json.loads(upgrade.STATE.read_text())
        info["phase"] = "switching"
        upgrade.write_state(upgrade.STATE, info)
        run = Recorder()
        with self.assertRaisesRegex(upgrade.Failed, "specialist"):
            upgrade.rollback(run)
        self.assertFalse(run.calls)

    def test_archive_protected_before_service_change(self):
        run = Recorder()
        snap = upgrade.upgrade(run, self.now, self.folder)
        self.assertEqual((upgrade.STATE.parent / "archive.key").stat().st_mode & 0o777, 0o600)
        self.assertLess(next(i for i, c in enumerate(run.calls) if "stop app" in c),
                        next(i for i, c in enumerate(run.calls) if "pg_dump" in c))
        tools = [c for c in run.calls if "healthctl-archive " in c]
        self.assertEqual(len(tools), 2)
        self.assertTrue(all("--network none" in c and "--pull never" in c and "readonly" in c for c in tools))
        self.assertNotIn((upgrade.STATE.parent / "archive.key").read_text(), " ".join(run.calls))
        snap.write_bytes(b"other")
        retry = Recorder()
        with self.assertRaises(upgrade.Failed):
            upgrade.rollback(retry)
        self.assertFalse(retry.calls)

    def test_restore_staging_failure_never_removes_original(self):
        upgrade.upgrade(Recorder(), self.now, self.folder)
        for point in ("pg_restore -U", "app check-key", "DO $$", "ALTER DATABASE clinicalhistory RENAME"):
            with self.subTest(point=point):
                run = Recorder(fail_on=point)
                with self.assertRaises(upgrade.Failed):
                    upgrade.rollback(run)
                removed = [c.split()[-1] for c in run.calls if "dropdb" in c]
                self.assertEqual(len(removed), 1)
                self.assertRegex(removed[0], "^healthctl_stage_[a-f0-9]{24}$")
                self.assertFalse(any("docker tag" in c or "up -d" in c for c in run.calls))
                self.assertIn("--single-transaction --exit-on-error", " ".join(run.calls))

    def test_wrong_cluster_or_image_refuses_before_any_write(self):
        upgrade.upgrade(Recorder(), self.now, self.folder)
        for kwargs in (dict(cluster="different"), dict(image="different-app")):
            run = Recorder()
            with self.assertRaises(upgrade.Failed):
                upgrade.rollback(run, **kwargs)
            self.assertFalse(run.calls)

    def test_no_replacement_when_archive_path_exists(self):
        snap = upgrade.upgrade(Recorder(), self.now, self.folder)
        prior = snap.read_bytes()
        state = upgrade.STATE.read_bytes()
        run = Recorder()
        with self.assertRaises(upgrade.Failed):
            upgrade.upgrade(run, self.now, self.folder)
        self.assertEqual(snap.read_bytes(), prior)
        self.assertEqual(upgrade.STATE.read_bytes(), state)
        self.assertIn("start app backup", run.calls[-1])

    def test_incomplete_upgrade_keeps_the_last_rollback_record(self):
        run = Recorder(fail_on="compose build")
        with self.assertRaises(upgrade.Failed):
            upgrade.upgrade(run, self.now, self.folder)
        prior = upgrade.STATE.read_bytes()
        with self.assertRaises(upgrade.Failed):
            upgrade.upgrade(Recorder(), self.now + datetime.timedelta(seconds=1), self.folder)
        self.assertEqual(upgrade.STATE.read_bytes(), prior)
        upgrade.rollback(Recorder())
        with self.assertRaises(upgrade.Failed):
            upgrade.rollback(Recorder())

    def test_unverified_archive_aborts_and_restarts_old_containers(self):
        for point in ("healthctl-archive open", "pg_restore --exit-on-error"):
            with self.subTest(point=point):
                run = Recorder(fail_on=point)
                with self.assertRaises(upgrade.Failed):
                    upgrade.upgrade(run, self.now, self.folder)
                self.assertFalse(any("compose build" in c or "docker tag" in c for c in run.calls))
                self.assertFalse(list(self.folder.glob("*.dump")))
                self.assertIn("start app backup", run.calls[-1])

    def test_rollback_needs_a_recorded_snapshot(self):
        with self.assertRaises(upgrade.Failed):
            upgrade.rollback(Recorder())


if __name__ == "__main__":
    unittest.main()
