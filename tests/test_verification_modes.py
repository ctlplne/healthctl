"""Verification must choose a build explicitly before creating an installation."""
import contextlib
import io
import json
import os
from pathlib import Path
import runpy
import sys
from unittest import TestCase, mock

from scripts import verify_restore as restore


SCRIPTS = Path(__file__).resolve().parents[1] / "scripts"


class VerificationModes(TestCase):
    def test_implicit_and_mistyped_mode_do_not_start_a_build(self):
        with mock.patch("subprocess.run") as run, mock.patch.object(sys, "path", [str(SCRIPTS), *sys.path]):
            for script in ("verify.py", "verify_release.py", "verify_restore.py", "check_hardening.py"):
                for mode in ({}, {"HEALTHCTL_MODEL_FREE": "true"}, {"HEALTHCTL_MODEL_FREE": ""}):
                    with self.subTest(script=script, mode=mode), mock.patch.dict(os.environ, mode, clear=True), \
                            mock.patch.object(sys, "argv", [script]), contextlib.redirect_stderr(io.StringIO()):
                        with self.assertRaises(SystemExit) as stopped:
                            runpy.run_path(str(SCRIPTS / script), run_name="__main__")
                        self.assertNotEqual(stopped.exception.code, 0)
                        run.assert_not_called()

    @mock.patch("subprocess.run")
    def test_restore_configuration_is_private_and_explicit(self, run):
        for mode in ("0", "1"):
            with self.subTest(mode=mode), mock.patch.dict(os.environ, {
                    "HEALTHCTL_MODEL_FREE": mode, "COMPOSE_FILE": "unrelated",
                    "CLINICAL_CLINIC_NAME": "outside", "CLINICAL_PORT": "5555"}, clear=True):
                runner = runpy.run_path(str(SCRIPTS / "verify_restore.py"))
                target = {"target": "core"} if mode == "1" else {}
                run.return_value.stdout = json.dumps({"services": {"app": {"build": target}}})
                runner["check_target"](runner["source"])
                call = run.call_args
                self.assertEqual(call.args[0][:4], ["docker", "compose", "--env-file", os.devnull])
                self.assertEqual(mode == "1", "compose.synthetic.yaml" in call.args[0])
                self.assertNotIn("COMPOSE_FILE", call.kwargs["env"])
                self.assertNotIn("CLINICAL_CLINIC_NAME", call.kwargs["env"])
                self.assertEqual(call.kwargs["env"]["CLINICAL_PORT"], "18439")
                self.assertEqual(call.kwargs["env"]["OPENAI_API_KEY"], "")

    @mock.patch.dict(os.environ, {"HEALTHCTL_MODEL_FREE": "1"})
    @mock.patch("subprocess.run")
    def test_unexpected_build_or_image_blocks_restore_before_start(self, run):
        for service in ({"build": {}}, {"build": {"target": "application"}},
                        {"build": {"target": "core"}, "image": "other"}):
            run.reset_mock()
            run.return_value.stdout = json.dumps({"services": {"app": service}})
            with self.subTest(service=service), self.assertRaises(RuntimeError):
                restore.verify()
            run.assert_called_once()
            self.assertEqual(run.call_args.args[0][-3:], ["config", "--format", "json"])

    @mock.patch.dict(os.environ, {"HEALTHCTL_MODEL_FREE": "0"}, clear=True)
    @mock.patch("subprocess.check_output", return_value="")
    @mock.patch("subprocess.run")
    def test_full_suite_still_selects_the_original_speech_target(self, run, output):
        # Dispatch only. Never execute a speech build from this test.
        with mock.patch.object(sys, "argv", ["verify.py", "scope"]), mock.patch.object(Path, "mkdir"):
            runpy.run_path(str(SCRIPTS / "verify.py"))
        env = run.call_args_list[0].kwargs["env"]
        self.assertEqual(env["CLINICAL_QA_TARGET"], "application")
        self.assertEqual(env["CLINICAL_E2E_SPEECH_FIXTURE"], "")
