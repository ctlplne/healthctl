"""Exercise archive selection and running-image checks without Docker."""
import contextlib
import io
import json
import os
from pathlib import Path
import runpy
import sys
from unittest import TestCase, mock

from scripts import preview_bundle as bundle

SCRIPT = str(Path(__file__).resolve().parents[1] / "scripts/verify.py")
REVISION = "f" * 40
IMAGE = bundle.tag(REVISION, "arm64")
IDENTITY = "sha256:" + "a" * 64
OPTIONS = ["--preview", "example", "--manifest-sha256", "b" * 64]


class PreviewBrowser(TestCase):
    def setUp(self):
        self.env = self.enterContext(mock.patch.dict(os.environ, {"HEALTHCTL_MODEL_FREE": "1"}, clear=True))
        self.enterContext(mock.patch.dict(sys.modules, {"preview_bundle": bundle}))
        self.enterContext(mock.patch.object(Path, "mkdir"))
        self.enterContext(contextlib.redirect_stdout(io.StringIO()))
        self.enterContext(contextlib.redirect_stderr(io.StringIO()))
        self.verify = self.enterContext(mock.patch.object(bundle, "verify", return_value={
            "revision": REVISION, "image": IMAGE, "imageID": IDENTITY}))
        self.stage = self.enterContext(mock.patch.object(bundle, "check_image", return_value=IDENTITY))
        self.enterContext(mock.patch.object(bundle, "current", return_value=REVISION))
        self.config = {"image": IMAGE, "pull_policy": "never"}
        self.running = ["c" * 64, "c" * 64]
        self.ids = [IDENTITY, IDENTITY]
        self.execute = self.enterContext(mock.patch("subprocess.run"))
        self.enterContext(mock.patch("subprocess.check_output", side_effect=self.output))

    def output(self, cmd, **kwargs):
        if "config" in cmd:
            return json.dumps({"services": {"app": self.config}})
        if "inspect" in cmd:
            return self.ids.pop(0)
        if cmd[:2] == ["docker", "ps"]:
            return ""
        if cmd[-3:] == ["ps", "-q", "app"]:
            return self.running.pop(0)
        self.fail("Unexpected command")

    def launch(self, suite="sources", flags=OPTIONS):
        with mock.patch.object(sys, "argv", [SCRIPT, suite, *flags]):
            runpy.run_path(SCRIPT)

    def test_archive_selection_is_explicit(self):
        for suite, flags in [("all", OPTIONS), ("backend", OPTIONS), ("browser", OPTIONS[:2]),
                             ("browser", OPTIONS[2:]), ("sources", OPTIONS[:-1] + ["bad"])]:
            with self.subTest(suite=suite, flags=flags), self.assertRaises(SystemExit):
                self.launch(suite, flags)
        self.env["HEALTHCTL_MODEL_FREE"] = "0"
        with self.assertRaises(SystemExit):
            self.launch()
        self.verify.assert_not_called()
        self.execute.assert_not_called()

    def test_archive_and_staged_image_must_agree(self):
        self.stage.return_value = "sha256:" + "d" * 64
        with self.assertRaisesRegex(RuntimeError, "staged image"):
            self.launch()
        self.execute.assert_not_called()

    def test_compose_must_not_replace_preview(self):
        for change in [{"build": {}}, {"pull_policy": "missing"}, {"image": "different"}]:
            with self.subTest(change=change), mock.patch.dict(self.config, change), self.assertRaisesRegex(
                    RuntimeError, "build and pull disabled"):
                self.launch()
        self.execute.assert_not_called()

    def test_same_container_required_before_and_after(self):
        for phase in (0, 1):
            for cid in ("", "a" * 64 + "\n" + "b" * 64, "c" * 64):
                self.running = ["c" * 64] * 2
                self.running[phase] = cid
                self.ids = [IDENTITY] * 2
                self.ids[phase] = "sha256:" + "9" * 64
                self.execute.reset_mock()
                with self.subTest(phase=phase, cid=cid), self.assertRaisesRegex(
                        RuntimeError, "one running preview|Running preview differs"):
                    self.launch()
                commands = [item.args[0] for item in self.execute.call_args_list]
                self.assertIn("down", commands[-1])
                self.assertEqual(sum("test:e2e" in cmd for cmd in commands), phase)
        self.running = ["c" * 64, "e" * 64]
        self.ids = [IDENTITY, IDENTITY]
        with self.assertRaisesRegex(RuntimeError, "replaced"):
            self.launch()

    def test_exercises_staged_product_with_normal_tests(self):
        self.launch()
        self.verify.assert_called_once_with(Path("example"), "b" * 64)
        self.stage.assert_called_once_with(IMAGE, REVISION)
        self.assertFalse(self.ids or self.running)
        commands = [item.args[0] for item in self.execute.call_args_list]
        for cmd in commands:
            self.assertIn("compose.verify-preview.yaml", cmd)
            self.assertNotIn("--build", cmd)
        start, = [cmd for cmd in commands if "up" in cmd]
        self.assertIn("--no-build", start)
        self.assertEqual(start[start.index("--pull") + 1], "never")
        selected, = [cmd for cmd in commands if "test:e2e" in cmd]
        self.assertIn("Fictional clinic on a throttled phone", selected[-1])
        self.assertIn("down", commands[-1])
        env = self.execute.call_args_list[0].kwargs["env"]
        self.assertEqual(env["CLINICAL_QA_IMAGE"], IMAGE)
        self.assertIn("qa-results/sources/healthctl-test-", env["CLINICAL_QA_RESULTS"])
