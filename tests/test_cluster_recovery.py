import json
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest

from scripts.site_kubernetes import phase_files, render


class ClusterRecovery(unittest.TestCase):
    image = "registry.invalid/app@sha256:" + "a" * 64
    worker = "registry.invalid/backup@sha256:" + "b" * 64
    args = (image, "https://clinic.example.invalid", "Fictional", "Fictional reception")

    def test_replicas_require_distinct_nodes_across_access_phases(self):
        for mirror in (False, True):
            items = render(*self.args, mirror=mirror)["items"]
            template = items[-1]["spec"]["template"]
            pod = template["spec"]
            rule = {"labelSelector": {"matchLabels": {"app.kubernetes.io/name": "healthctl"}},
                    "topologyKey": "kubernetes.io/hostname"}
            required = pod.get("affinity", {}).get("podAntiAffinity", {}).get(
                "requiredDuringSchedulingIgnoredDuringExecution", [])
            self.assertIn(rule, required)
            self.assertEqual(pod["topologySpreadConstraints"], [
                dict(rule, maxSkew=1, whenUnsatisfiable="DoNotSchedule")])
            for phase in ({"maintenance": True}, {"reconcile": True}):
                other = render(*self.args, mirror=mirror, **phase)["items"]
                other_pod = other[-1]["spec"]["template"]
                self.assertEqual(other_pod["spec"]["affinity"], pod["affinity"])
                for key, value in rule["labelSelector"]["matchLabels"].items():
                    self.assertEqual(other_pod["metadata"]["labels"][key], value)

    def test_three_distinct_service_routes(self):
        selectors = set()
        for options, role, replicas in [({}, "ingress", 2), ({"maintenance": True}, None, 0),
                                        ({"reconcile": True}, "recovery-operator", 1)]:
            policy, service, _, app, jobs, cron = render(*self.args, backup_image=self.worker, **options)["items"]
            selector = service["spec"]["selector"]
            self.assertEqual(selector, app["spec"]["template"]["metadata"]["labels"])
            selectors.add(selector["healthctl-access"])
            self.assertEqual(app["spec"]["replicas"], replicas)
            self.assertEqual(app["spec"]["strategy"], {"type": "Recreate"})
            ingress = policy["spec"]["ingress"]
            if role:
                self.assertEqual(ingress, [{"from": [{"podSelector": {"matchLabels": {"healthctl-role": role}}}],
                                            "ports": [{"protocol": "TCP", "port": 8443}]}])
            else:
                self.assertFalse(ingress)
            self.assertEqual(cron["spec"]["suspend"], replicas != 2)
            worker_labels = cron["spec"]["jobTemplate"]["spec"]["template"]["metadata"]["labels"]
            self.assertNotEqual(worker_labels, selector)
            self.assertEqual(jobs["spec"]["podSelector"]["matchLabels"], worker_labels)
            self.assertEqual(jobs["spec"]["ingress"], [])
            self.assertEqual(jobs["spec"]["egress"], policy["spec"]["egress"])
        self.assertEqual(len(selectors), 3)

    def test_private_worker_and_migration_inputs(self):
        for mirror in (False, True):
            resources = render(*self.args, mirror=mirror, backup_image=self.worker)["items"]
            spec = resources[-1]["spec"]
            self.assertEqual(spec["concurrencyPolicy"], "Forbid")
            self.assertEqual(spec["timeZone"], "Etc/UTC")
            job = spec["jobTemplate"]["spec"]
            self.assertEqual(job["backoffLimit"], 0)
            pod = job["template"]["spec"]
            self.assertFalse(pod["automountServiceAccountToken"])
            self.assertEqual(pod["restartPolicy"], "Never")
            worker, = pod["containers"]
            self.assertEqual(worker["args"], ["once"])
            self.assertEqual(worker["imagePullPolicy"], "IfNotPresent" if mirror else "Never")
            self.assertEqual(worker["image"], self.worker)
            self.assertTrue(worker["securityContext"]["readOnlyRootFilesystem"])
            env = {v["name"]: v["value"] for v in worker["env"]}
            self.assertEqual(env["BACKUP_KEY_REQUIRED"], "1")
            self.assertEqual(env["BACKUP_KEY_FILE"], "/run/archive/backup_key")
            self.assertEqual(env["BACKUP_DIR"], "/archives")
            self.assertEqual(env["PGSSLMODE"], "verify-full")
            self.assertNotIn("PGPASSWORD", env)
            self.assertEqual({k["key"] for v in pod["volumes"] if "secret" in v for k in v["secret"]["items"]},
                             {"database_password", "db_ca", "backup_key"})
            app = resources[3]["spec"]["template"]["spec"]
            self.assertNotIn("backup_key", json.dumps(app))
            migration, = app["initContainers"]
            self.assertEqual(migration["args"], ["check-key"])
            self.assertEqual({v["name"] for v in migration["volumeMounts"]}, {"schema", "work"})
            self.assertNotIn("site_key", json.dumps(migration))
            self.assertNotIn("setup_code", json.dumps(migration))

    def test_mistakes_refused(self):
        self.assertEqual(len(render(*self.args)["items"]), 4)
        for bad in (self.image, "latest", "", "registry.invalid/backup:changing"):
            with self.assertRaises(ValueError):
                render(*self.args, backup_image=bad)
        with self.assertRaises(ValueError):
            render(*self.args, maintenance=True, reconcile=True)

    def test_explicit_registry_and_distinct_digest(self):
        for mirror in (False, True):
            for name in ("team/app", "registry.invalid//app", "registry.invalid:90000/app",
                         "registry.invalid:0/app", "one..two/app", "repo.invalid/../app",
                         "registry.invalid/app.", "999.0.0.1/app", "site.invalid/-app",
                         "registry.invalid/app/"):
                with self.subTest(name=name, mirror=mirror):
                    ref = name + "@sha256:" + "b"*64
                    with self.assertRaises(ValueError):
                        render(ref, *self.args[1:], mirror=mirror)
                    with self.assertRaises(ValueError):
                        render(*self.args, mirror=mirror, backup_image=ref)
            with self.assertRaises(ValueError):
                render(*self.args, mirror=mirror, backup_image=self.image.replace("/app@", "/worker@"))
            for name in ("registry:5000/team/app", "localhost:1000/one/a.b__c",
                         "192.0.2.1:65535/site/image", "mirror.invalid/one_base/app---a"):
                render(name + "@sha256:" + "a"*64, *self.args[1:], mirror=mirror)
        for origin in ("https://.invalid", "https://one..invalid", "https://host.invalid?",
                       "https://host.invalid#", "https://host.invalid\\n", "https://-host.invalid"):
            with self.assertRaises(ValueError):
                render(self.image, origin, "Fictional", "Fictional")

    def test_phase_file_compatibility(self):
        settings = dict(image=self.image, origin=self.args[1], clinic="Demo", contact="Fictional")
        with tempfile.TemporaryDirectory() as parent:
            folder = Path(parent) / "phases"
            expected = phase_files(folder, check=False, **settings)
            self.assertEqual(set(expected), {"normal.json", "maintenance.json", "reconcile.json"})
            with self.assertRaises(FileExistsError):
                phase_files(folder, check=False, **settings)
            self.assertEqual(expected, phase_files(folder, check=True, **settings))
            for changed in ({"backup_image": self.worker}, {"mirror": True}, {"clinic": "Other"},
                            {"image": self.worker}, {"origin": "https://other.invalid"}):
                with self.assertRaises(ValueError):
                    phase_files(folder, check=True, **dict(settings, **changed))
            extra = folder / "old.json"
            extra.write_text("{}")
            with self.assertRaises(ValueError):
                phase_files(folder, check=True, **settings)
            extra.rename(Path(parent) / "retired")
            target = folder / "reconcile.json"
            saved = target.rename(Path(parent) / "original")
            with self.assertRaises(ValueError):
                phase_files(folder, check=True, **settings)
            if sys.platform != "win32":
                target.symlink_to(saved)
                with self.assertRaises(ValueError):
                    phase_files(folder, check=True, **settings)
                target.unlink()
            target.write_bytes((folder/"normal.json").read_bytes())
            with self.assertRaises(ValueError):
                phase_files(folder, check=True, **settings)
            target.write_bytes(saved.read_bytes().replace(b"recovery-operator", b"recovery-operat0r"))
            with self.assertRaises(ValueError):
                phase_files(folder, check=True, **settings)

    def test_phase_command(self):
        with tempfile.TemporaryDirectory() as parent:
            folder = Path(parent) / "phases"
            cmd = [sys.executable, "scripts/site_kubernetes.py", "--image", self.image,
                   "--origin", self.args[1], "--clinic", self.args[2], "--contact", self.args[3],
                   "--backup-image", self.worker]
            hashes = subprocess.check_output([*cmd, "--write-phases", folder])
            self.assertEqual(len(hashes.splitlines()), 3)
            self.assertEqual(hashes, subprocess.check_output([*cmd, "--check-phases", folder]))
            for flags in (["--write-phases", folder], ["--check-phases", folder, "--maintenance"],
                          ["--check-phases", folder, "--mirror"]):
                bad = subprocess.run([*cmd, *flags], capture_output=True)
                self.assertEqual(bad.returncode, 2)
                self.assertEqual(bad.stdout, b"")

    def test_command_line(self):
        script = Path(__file__).resolve().parents[1] / "scripts/site_kubernetes.py"
        command = [sys.executable, str(script), "--image", self.image, "--origin", self.args[1],
                   "--clinic", self.args[2], "--contact", self.args[3], "--backup-image", self.worker, "--reconcile"]
        doc = json.loads(subprocess.check_output(command))
        self.assertEqual(doc, render(*self.args, backup_image=self.worker, reconcile=True))
        invalid = subprocess.run([*command, "--maintenance"], capture_output=True)
        self.assertNotEqual(invalid.returncode, 0)
        self.assertEqual(invalid.stdout, b"")
