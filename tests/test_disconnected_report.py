import json
import unittest

from scripts.disconnected_report import FINISH, PRINTED, ISOLATION, STEPS, STOP, ENGINES, reconcile


def sample(engine, failure=False):
    ids = ["sha256:" + c * 64 for c in "abcd"]
    lines = ["Observed browser image " + ids[0], "Staged image IDs " + " ".join(ids[1:]),
             ISOLATION, "  22 passed (2m)", "Sensitive test output must stay private"]
    fields = "sockets 4 application 3 unix 0 kernel 0 connected 7 otherPeer 0 batch 0 unknown 0"
    if engine == "chromium":
        lines.append("source/journeys OBSERVED browser " + fields)
    for step in STEPS:
        stage, mode = step.split("/")
        if failure and step == "restore/restart":
            lines.append(step + " TARGETS resolverMatches 2 probeMatches 0 loopbackVfour 0 loopbackVsix 0 anyVfour 0 anyVsix 0 database 0 localDns 0 unreachable 2")
            lines.append(step + " OBSERVED browser " + fields.replace("otherPeer 0", "otherPeer 2"))
        else:
            lines.append(step + " OBSERVED browser " + fields)
        lines.append("Record browser " + engine + " 12.3")
        if mode == "printed":
            lines.append(PRINTED)
        else:
            lines.extend([f"PASS {mode} 360px scripted history, correction retained, original topics outdated, v2 download and origins",
                          f"PASS independent question, citation and abstention without visit details {mode}",
                          f"PASS {mode} diary, model-free state, local assets, no external page requests, empty Cache Storage"])
        lines.extend([ISOLATION, f"{stage} calls · loopback database=8 Unix=0 connected writes=0 unexplained=0",
                      "OBSERVED database " + fields.replace("application 3", "application 0")])
        if step == "source/restart":
            lines.append("Portable snapshot completed")
    lines.append(STOP + "restore/restart" if failure else FINISH)
    return ("\n".join(lines) + "\n").encode("utf-8")


class DisconnectedReport(unittest.TestCase):
    def setUp(self):
        self.logs = {engine: sample(engine) for engine in ENGINES}

    def test_records_only_counters_and_preserves_failure(self):
        self.assertFalse(reconcile(self.logs)["failed"])
        self.logs["firefox"] = sample("firefox", True)
        report = reconcile(self.logs)
        self.assertTrue(report["failed"])
        self.assertEqual(report["modelTrials"], 0)
        self.assertNotIn("Sensitive", json.dumps(report))
        run = report["samples"]["firefox"]
        self.assertEqual(run["failed"], ["restore/restart"])
        self.assertEqual(run["totals"]["otherPeer"], 2)
        self.assertEqual(run["browser"]["restore/restart"]["targets"]["unreachable"], 2)

    def test_wrong_engine_or_images_and_incomplete_output_rejected(self):
        original = self.logs["webkit"]
        for before, after in [(b"webkit", b"chromium"), (b"a" * 64, b"0" * 64),
                              (b"source/restart", b"source/source"), (b"22 passed", b"21 passed"),
                              (ISOLATION.encode(), b""), (PRINTED.encode(), b""), (FINISH.encode(), b""),
                              (b"unexplained=0", b"unexplained=1"), (b"unknown 0", b"unknown 1"),
                              (b"unknown 0", b"unknown 0 unknown 0"), (b"batch 0", b"batch -1"),
                              (b"OBSERVED database", b"skipped"), (b"correct", b"missing")]:
            with self.subTest(before=before), self.assertRaises(ValueError):
                reconcile({**self.logs, "webkit": original.replace(before, after, 1)})

    def test_unmatched_failure_or_wrong_checkpoint_rejected(self):
        failed = sample("firefox", True)
        for damaged in (failed.replace(b"unreachable 2", b"unreachable 3"),
                        failed.replace(b"TARGETS ", b"IGNORED "),
                        failed.replace((STOP + "restore/restart").encode(), FINISH.encode()),
                        failed.replace((STOP + "restore/restart").encode(), (STOP + "source/restart").encode())):
            with self.assertRaises(ValueError):
                reconcile({**self.logs, "firefox": damaged})
        del self.logs["firefox"]
        with self.assertRaises(ValueError):
            reconcile(self.logs)
