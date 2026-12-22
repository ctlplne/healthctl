import json
from pathlib import Path
import unittest

from scripts.analyze_live import analyze


class Reconcile(unittest.TestCase):
    def setUp(self):
        self.baseline = json.loads(Path("evaluation/release-development-8.json").read_text())
        self.report = dict(self.baseline, mode="personal_chatgpt_plan")

    def test_complete(self):
        summary = analyze(self.baseline, self.report)
        self.assertFalse(any(obs['kind'] == 'unevaluated' for obs in summary['observations']))
        self.assertEqual(summary["failures"], 0)

    def test_focused(self):
        run = self.report['results'][0]
        report = dict(self.report, runs=1, results=[run], reportComparison=[])
        name = run["case"] + "/" + run["arm"]
        observations = analyze(self.baseline, report, name, 2)['observations']
        self.assertEqual([o['trial'] for o in observations if o['kind'] == 'unevaluated'], [2])
        self.assertEqual(len([o for o in analyze(self.baseline, report)['observations'] if o['kind']=='unevaluated']),117)

    def test_invalid_comparison(self):
        for changes in [dict(failedRuns=1), dict(datasetFingerprint="different"),
                        dict(results=self.report["results"] * 2, runs=224),
                        dict(reportComparison=self.report["reportComparison"] * 2)]:
            with self.assertRaises(ValueError):
                analyze(self.baseline, dict(self.report, **changes))

    def test_variant_scope_and_task_measurements(self):
        scope=["medgemma-2-e4b","a"*64,"b"*64,"c"*40,"native"]
        plan=dict(zip(("variant","manifest","baseline","revision","format"),scope))
        report=dict(self.report,mode="local_qualification",provider="compatible",qualification=plan)
        report["results"][0]["taskMeasurements"]=[dict(task="interview",rejections={"unverified":2}),
            dict(task="interview",usage=dict(durationMs=900,requests=2,retries=1,repairs=1))]
        report["reportComparison"][0]["taskMeasurements"]=[dict(task="assessment",failure="timeout")]
        metrics=analyze(self.baseline,report,local=scope)["taskMeasurements"]
        self.assertEqual(metrics["report variants / assessment"]["failures"],1)
        self.assertEqual(metrics["interview cases / interview"]["unmeasured"],1)
        self.assertEqual(metrics["interview cases / interview"]["repairs"],1)
        report["reportTasks"]=[dict(repetition=1,taskMeasurements=report["reportComparison"][0].pop("taskMeasurements"))]
        self.assertEqual(metrics, analyze(self.baseline,report,local=scope)["taskMeasurements"])
        for alternate in [None,["medgemma-2-26b-a4b",*scope[1:]], [*scope[:-1],"prompt"],[scope[0],"f"*64,*scope[2:]]]:
            with self.assertRaises(ValueError):
                analyze(self.baseline,report,local=alternate)
