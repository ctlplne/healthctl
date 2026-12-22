"""Exercise build output selection with synthetic tools, including retries."""
from pathlib import Path
import shutil
import subprocess
import tempfile
import unittest


class StagedMac(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory(prefix="fictional mac build ")
        self.addCleanup(tmp.cleanup)
        self.root = Path(tmp.name).resolve()
        self.scripts = self.root / "scripts"
        self.scripts.mkdir()
        self.build = self.root / "build/v1"
        (self.build / "pg-source/verified-old/runtime").mkdir(parents=True)
        (self.build / "reader/approved-old/static").mkdir(parents=True)
        self.script = self.scripts / "build-staged-mac.sh"
        shutil.copyfile(Path(__file__).resolve().parents[1] / "scripts" / self.script.name, self.script)
        self.pg = self.scripts / "build-native-postgres.sh"
        self.reader = self.scripts / "stage-mac-reader.sh"
        self.pg.write_text("""set -e
dest="$PWD/build/v1/pg-source/verified-next/runtime"
mkdir -p "$dest/bin"
touch "$dest/bin/postgres"
chmod +x "$dest/bin/postgres"
echo "Built $dest"
""")
        self.reader.write_text("""set -e
dest="$PWD/build/v1/reader/approved-next/static"
mkdir -p "$dest/lib"
touch "$dest/lib/libtesseract.a" "$dest/lib/libleptonica.a"
echo "HEALTHCTL_NATIVE_READER=$dest"
""")
        (self.scripts / "build-native-mac.sh").write_text(
            'echo "$HEALTHCTL_NATIVE_PG" > selected\necho "$HEALTHCTL_NATIVE_READER" >> selected\n')
        self.selected = self.root / "selected"

    def exercise(self):
        return subprocess.run(["bash", str(self.script)], cwd=self.root, capture_output=True).returncode

    def test_new_outputs_with_spaces(self):
        self.assertEqual(self.exercise(), 0)
        self.assertEqual(self.selected.read_text().splitlines(), [
            str(self.build / "pg-source/verified-next/runtime"),
            str(self.build / "reader/approved-next/static")])

    def test_failed_tool_after_marker(self):
        self.pg.write_text(self.pg.read_text() + "exit 4\n")
        self.assertNotEqual(self.exercise(), 0)
        self.assertFalse(self.selected.exists())

    def test_missing_reader_library(self):
        self.reader.write_text(self.reader.read_text().replace("libtesseract.a", "unbuilt"))
        self.assertNotEqual(self.exercise(), 0)
        self.assertFalse(self.selected.exists())

    def test_wrong_marker(self):
        self.reader.write_text('echo "unfinished"\n')
        self.assertNotEqual(self.exercise(), 0)
        self.assertFalse(self.selected.exists())
