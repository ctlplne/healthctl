from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch

from scripts import synthetic


class Installations(unittest.TestCase):
    def test_separate_practice_and_personal_installations(self):
        with tempfile.TemporaryDirectory() as tmp, patch.object(synthetic, "ROOT", Path(tmp)), patch.dict(
                "os.environ", {"OPENAI_API_KEY": "fictional", "CLINICAL_PORT": "1", "COMPOSE_FILE": "unrelated"}):
            personal, first = synthetic.installation(True)
            practice, second = synthetic.installation(True, True)
            self.assertNotEqual(personal[5], practice[5])
            self.assertEqual(practice[-1], "compose.practice.yaml")
            self.assertEqual(personal[-1], "compose.synthetic.yaml")
            self.assertNotEqual(first["CLINICAL_DATA_KEY"], second["CLINICAL_DATA_KEY"])
            self.assertNotEqual(first["POSTGRES_PASSWORD"], second["POSTGRES_PASSWORD"])
            self.assertEqual((first["CLINICAL_PORT"], second["CLINICAL_PORT"]), ("19742", "19743"))
            self.assertFalse({"OPENAI_API_KEY", "COMPOSE_FILE"} & (first.keys() | second.keys()))
            self.assertEqual((practice, second), synthetic.installation(False, True))
            path = Path(tmp) / "build/v1"
            (path / "practice/install.json").write_bytes((path / "personal/install.json").read_bytes())
            with self.assertRaises(SystemExit):
                synthetic.installation(False, True)

    def test_maintenance_uses_only_the_selected_lab(self):
        with tempfile.TemporaryDirectory() as tmp, patch.object(synthetic, "ROOT", Path(tmp)), patch.object(
                synthetic.upgrade, "operate") as operate, patch.object(synthetic, "source_revision", return_value="1"*40):
            for clinic in (True, False):
                base, _ = synthetic.installation(True, clinic)
                for action in ("upgrade", "rollback"):
                    with patch("sys.argv", ["synthetic.py", action] + (["--clinic"] if clinic else [])):
                        synthetic.main()
                    args, kwargs = operate.call_args
                    self.assertEqual(args[0], base)
                    self.assertEqual(args[3], base[5]+"-app")
                    self.assertEqual(args[2].parent.parent, args[4].parent)
                    self.assertEqual(args[4].parent.name, "practice" if clinic else "personal")
                    self.assertEqual(args[5], action == "rollback")
                    self.assertEqual(kwargs["workers"], ("app",))
                    self.assertEqual("HEALTHCTL_SYNTHETIC_REVISION" in args[1], action == "upgrade")
