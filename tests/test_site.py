from pathlib import Path
import tempfile
import unittest

from scripts.site_tools import create_backup_key, initialize, sizing


class SiteTests(unittest.TestCase):
    def test_private_new_site_and_no_reinitialization(self):
        with tempfile.TemporaryDirectory() as root:
            path=Path(root)/"new"
            initialize(path)
            self.assertEqual(path.stat().st_mode & 0o777,0o700)
            first=(path/"clinical_data_key").read_bytes()
            archive_key=(path/"backup_key").read_bytes()
            self.assertNotEqual(archive_key,first)
            self.assertGreaterEqual(len(archive_key.strip()),32)
            with self.assertRaises(FileExistsError):
                create_backup_key(path)
            self.assertEqual(archive_key,(path/"backup_key").read_bytes())
            with self.assertRaises(FileExistsError):
                initialize(path)
            self.assertEqual(first,(path/"clinical_data_key").read_bytes())

    def test_capacity_is_monotone_and_separates_models(self):
        small=sizing(20,10,1,5,3)
        large=sizing(200,100,10,100,10)
        for name in ["cpu","ramGiB","snapshotsGiB","databaseGiB"]:
            self.assertGreater(large[name],small[name])
        self.assertEqual(small["modelResources"],"excluded")
        for invalid in [0,-1,float("nan"),float("inf")]:
            with self.assertRaises(ValueError):
                sizing(1,1,invalid,1,1)

    def test_cluster_policy_and_maintenance_are_local(self):
        from scripts.site_kubernetes import render
        args=["registry.invalid/healthctl@sha256:"+"a"*64,"https://clinic.invalid","Fictional","Demo"]
        policy, service, budget, deployment=render(*args)["items"]
        self.assertEqual(len(policy["spec"]["egress"]),2)
        self.assertEqual(service["spec"]["type"],"ClusterIP")
        self.assertEqual(budget["spec"]["minAvailable"],1)
        self.assertEqual(deployment["spec"]["replicas"],2)
        pod=deployment["spec"]["template"]["spec"]
        self.assertFalse(pod["automountServiceAccountToken"])
        app = pod["containers"][0]
        self.assertEqual(app["livenessProbe"]["exec"]["command"], ["/app","livecheck"])
        for probe in ("startupProbe", "readinessProbe"):
            self.assertEqual(app[probe]["exec"]["command"], ["/app","healthcheck"])
        for c in pod["containers"]+pod["initContainers"]:
            self.assertEqual(c["imagePullPolicy"],"Never")
            self.assertTrue(c["securityContext"]["readOnlyRootFilesystem"])
            env={v["name"]:v["value"] for v in c["env"]}
            self.assertEqual(env["PGSSLMODE"],"verify-full")
            self.assertNotIn("PGPASSWORD",env)
            self.assertNotIn("CLINICAL_DATA_KEY",env)
        paused=render(*args,maintenance=True)["items"]
        self.assertEqual(paused[0]["spec"]["ingress"],[])
        self.assertEqual(paused[-1]["spec"]["replicas"],0)
        for image,origin in [("latest",args[1]),(args[0],"http://clinic.invalid"),(args[0],"https://a:b@clinic.invalid")]:
            with self.assertRaises(ValueError):
                render(image,origin,*args[2:])

    def test_objective_grading_is_explicit_and_precedes_rounding(self):
        from scripts.site_tools import recovery_observation
        def exercise(seconds, age, rto=30, rpo=10):
            return recovery_observation("sealed_restore",seconds,age,1,rto,rpo)
        self.assertEqual(exercise(30,10)["outcome"],"within")
        self.assertEqual(exercise(30.00001,10)["outcome"],"missed")
        self.assertEqual(exercise(30,10.00001)["outcome"],"missed")
        ungraded=exercise(25,8,None,None)
        self.assertEqual(ungraded["outcome"],"ungraded")
        self.assertEqual(ungraded["missingFixtureWrites"],1)
        for values in [(1,2,None,1),(float('nan'),2,1,1),(3,-1,1,1),(0,0,-1,1)]:
            with self.assertRaises(ValueError):
                exercise(*values)
