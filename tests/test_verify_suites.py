"""Focused suite names must execute real Playwright selections."""
import os
from pathlib import Path
import runpy
import sys
from unittest import TestCase, mock


class BrowserSuites(TestCase):
    @mock.patch.dict(os.environ, {"HEALTHCTL_MODEL_FREE": "1", "HEALTHCTL_ORCA": ""}, clear=True)
    @mock.patch("subprocess.check_output", return_value="")
    @mock.patch("subprocess.run")
    def test_every_focused_suite_dispatches(self, execute, output):
        script = str(Path(__file__).resolve().parents[1] / "scripts/verify.py")
        self.enterContext(mock.patch.object(Path, "mkdir"))
        for name in ("exports", "resume", "reader", "connection", "limits", "handoff", "journey", "rehearsal", "privacy"):
            with self.subTest(suite=name), mock.patch.object(sys, "argv", [script, name]):
                execute.reset_mock()
                runpy.run_path(script)
                directory = Path(execute.call_args_list[0].kwargs["env"]["CLINICAL_QA_RESULTS"])
                self.assertEqual(directory.parent, Path(script).parents[1] / "build/v1/qa-results" / name)
                self.assertRegex(directory.name, r"^healthctl-test-[0-9a-f]{12}$")
                commands = [call.args[0] for call in execute.call_args_list]
                selected = [args for args in commands if "test:e2e" in args]
                self.assertEqual(len(selected), 1)
                args = selected[0]
                self.assertTrue(args[args.index("--grep") + 1])
                if name in ("resume", "exports"):
                    self.assertEqual(args[args.index("--repeat-each") + 1], "3")
                if name == "reader":
                    self.assertTrue(any("healthctl-1-qa:orca" in args for args in commands))
                    reader = next(args for args in commands if "healthctl-1-qa:orca" in args)
                    mounts = [reader[i+1] for i, flag in enumerate(reader) if flag == "--mount"]
                    self.assertEqual(mounts, [
                        f"type=bind,src={Path(script).parents[1] / 'web/e2e' / name},dst=/ui/{name},readonly"
                        for name in ("orca-session.sh", "orca-smoke.mjs", "orca-key.py")
                    ])
                    self.assertNotIn(execute.call_args_list[0].kwargs["env"]["CLINICAL_E2E_PASSWORD"], reader)
                if name == "connection":
                    self.assertIn("Throttled connection retains", args[-1])
                self.assertIn("down", commands[-1])

    def test_desktop_key_events_stay_in_the_qa_display(self):
        script = str(Path(__file__).resolve().parents[1] / "web/e2e/orca-key.py")
        environments = [
            ({"DISPLAY": ":0", "XDG_RUNTIME_DIR": "/tmp/orca-qa-runtime"}, "tab"),
            ({"DISPLAY": ":99", "XDG_RUNTIME_DIR": "/tmp/elsewhere"}, "stop"),
            ({"DISPLAY": ":99", "XDG_RUNTIME_DIR": "/tmp/orca-qa-runtime"}, "text"),
        ]
        for env, action in environments:
            with self.subTest(env=env, action=action), mock.patch.dict(os.environ, env, clear=True), \
                    mock.patch.object(sys, "argv", [script, action]), mock.patch("ctypes.CDLL") as library:
                with self.assertRaises(SystemExit):
                    runpy.run_path(script)
                library.assert_not_called()
