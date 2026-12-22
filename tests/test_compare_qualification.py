"""Invented JSON only. No model, runtime, package installation or network."""
from copy import deepcopy
import json
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest

from scripts.analyze_live import analyze
from scripts.compare_qualification import compare, fingerprint, SLOTS


REV = "1" * 40
PIN = "2" * 64


def raw(value):
    return json.dumps(value).encode()


class Comparison(unittest.TestCase):
    def setUp(self):
        self.fixture = Path("evaluation/release-development-8.json").read_bytes()
        self.reference = json.loads(self.fixture)
        self.reference.update(mode="personal_chatgpt_plan", provider="chatgpt")
        task = dict(validator="fixture", prompt="fixture", task="interview",
                    requestedModel=self.reference["model"], schema="fixture")
        for row in self.reference["results"]:
            if row["modelCalls"]:
                row.update(appVersion="0.2.0+git."+REV, taskMeasurements=[task]*row["modelCalls"])
        self.reference["reportTasks"] = [dict(repetition=1, taskMeasurements=[task])]
        self.pin = fingerprint(raw(self.reference))

    def candidate(self, slot=0):
        variant, form = SLOTS[slot]
        c = deepcopy(self.reference)
        c.update(mode="local_qualification", provider="compatible", qualification=dict(
            revision=REV, variant=variant, format=form, baseline=self.pin, manifest=PIN if slot < 2 else "5"*64,
            platform="linux-arm64", hardware="fictional", runtime="fixture", weightRevision="fictional",
            templateSHA256="3"*64, precision="none", quantization="none", contextTokens=1, concurrency=1, memoryMiB=1))
        return c

    def read(self, *trials):
        return compare(self.fixture, raw(self.reference), self.pin, REV, 1,
                       [(v, f, PIN if v == SLOTS[0][0] else "5"*64, raw(d)) for v, f, d in trials])

    def test_slots_and_row_order(self):
        trials = []
        for i, slot in enumerate(SLOTS):
            candidate = self.candidate(i)
            candidate["results"].reverse()
            trials.append((*slot, candidate))
        result = self.read(*trials)
        self.assertEqual(len(result["results"]), 118)
        self.assertEqual(len(result["comparisons"]), 4)
        self.assertTrue(result["reviewRequired"])  # existing omission
        for row in result["results"]:
            self.assertEqual(len(row["comparisons"]), 4)
            for observed in row["comparisons"].values():
                self.assertEqual(observed, row["remote"])

    def test_missing_column_case_report(self):
        candidate = self.candidate()
        removed = candidate["results"].pop()
        candidate["runs"] -= 1
        candidate["reportComparison"].pop()
        result = self.read((*SLOTS[0], candidate))
        a, b = ["/".join(s) for s in SLOTS[:2]]
        self.assertEqual(result["comparisons"][a]["state"], "incomplete")
        self.assertEqual(result["comparisons"][a]["checks"]["unevaluated"], 2)
        self.assertEqual(result["comparisons"][b], {"state":"unmeasured"})
        self.assertTrue(all(r["comparisons"][b] is None for r in result["results"]))
        missing = {(r["case"],r["arm"]) for r in result["results"] if r["comparisons"][a] is None}
        self.assertEqual(missing, {(removed["case"],removed["arm"]), ("blurred_decimal_missing_unit","report")})

    def test_changed_build_plan_and_duplicate(self):
        for key, value in [("revision", "4"*40), ("baseline","b"*64), ("variant",SLOTS[2][0]),
                           ("format","prompt"), ("manifest","9"*64), ("memoryMiB",False),
                           ("templateSHA256","unavailable")]:
            with self.subTest(key=key), self.assertRaises(ValueError):
                d = self.candidate()
                d["qualification"][key] = value
                self.read((*SLOTS[0],d))
        trial = (*SLOTS[0],self.candidate())
        with self.assertRaises(ValueError):
            self.read(trial,trial)
        for key, value in (("appVersion","0.2.0"), ("taskMeasurements",[]), ("model","different")):
            with self.subTest(key=key), self.assertRaises(ValueError):
                d = self.candidate()
                d["results"][0][key] = value
                self.read((*SLOTS[0],d))
        for key in ("prompt","schema","validator","requestedModel"):
            with self.subTest(key=key), self.assertRaises(ValueError):
                d = self.candidate()
                d["results"][0]["taskMeasurements"][0][key] = "other"
                self.read((*SLOTS[0],d))

    def test_unstamped_or_unmetered_baseline(self):
        self.reference.pop("reportTasks")
        self.pin = fingerprint(raw(self.reference))
        with self.assertRaises(ValueError):
            self.read()
        self.reference["reportTasks"] = [dict(repetition=1, taskMeasurements=self.reference["results"][0]["taskMeasurements"])]
        for row in self.reference["results"]:
            row["appVersion"] = "0.2.0+unversioned"
        self.pin = fingerprint(raw(self.reference))
        with self.assertRaises(ValueError):
            self.read()

    def test_manifest_cannot_represent_both_variants(self):
        second = self.candidate(2)
        second["qualification"]["manifest"] = PIN
        with self.assertRaises(ValueError):
            compare(self.fixture, raw(self.reference), self.pin, REV, 1,
                    [(*SLOTS[0], PIN, raw(self.candidate())), (*SLOTS[2], PIN, raw(second))])

    def test_failed_baseline_validation(self):
        self.reference["reportComparison"].pop()
        with self.assertRaises(ValueError):
            self.read()
        self.pin = fingerprint(raw(self.reference))
        with self.assertRaises(ValueError):
            self.read()

    def test_remote_mode_is_explicit(self):
        d = self.reference
        d.update(mode="remote_api", provider="compatible")
        with self.assertRaises(ValueError):
            analyze(json.loads(self.fixture), d)
        self.pin = fingerprint(raw(d))
        self.assertEqual(self.read()["remote"]["mode"], "remote_api")
        d.update(provider="chatgpt")
        self.pin = fingerprint(raw(d))
        with self.assertRaises(ValueError):
            self.read()

    def test_cli_only_reads_synthetic_files(self):
        with tempfile.TemporaryDirectory() as folder:
            remote, local, out = [Path(folder)/s for s in ("reference","trial","comparison")]
            remote.write_bytes(raw(self.reference))
            local.write_bytes(raw(self.candidate()))
            cmd = [sys.executable, "scripts/compare_qualification.py", "evaluation/release-development-8.json",
                   remote, "--revision", REV, "--baseline-sha256", self.pin, "--repeat", "1",
                   "--trial", *SLOTS[0], PIN, local, "--out", out]
            run = subprocess.run(cmd, capture_output=True)
            self.assertEqual(run.returncode, 1, run.stderr)
            data = out.read_bytes()
            self.assertEqual(json.loads(data)["baselineSHA256"], self.pin)
            self.assertNotIn(b"reviewTrace", data)
            self.assertNotIn(b"missedTargets\": [", data)
            self.assertNotIn(b"scripted-v1", run.stdout)
            self.assertEqual(subprocess.run(cmd, capture_output=True).returncode, 2)
            self.assertEqual(data, out.read_bytes())
