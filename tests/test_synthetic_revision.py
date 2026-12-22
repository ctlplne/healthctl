"""Build attribution never reads the user's installation or runs a model."""
import subprocess
from unittest import TestCase, mock

from scripts.synthetic import source_revision


class SyntheticRevision(TestCase):
    @mock.patch("scripts.synthetic.subprocess.check_output")
    def test_clean_tree(self, git):
        git.side_effect = [b"", "ab" * 20 + "\n"]
        self.assertEqual(source_revision(), "ab" * 20)

    @mock.patch("scripts.synthetic.subprocess.check_output")
    def test_unknown_revision(self, git):
        for values in ([b"?? cmd/other/main.go"], [b" M Dockerfile"], [b"", "trial"],
                       [FileNotFoundError()], [subprocess.CalledProcessError(1, "git")]):
            git.side_effect = values
            self.assertEqual(source_revision(), "")
