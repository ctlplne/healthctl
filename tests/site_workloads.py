"""Run rendered application and backup commands on one isolated Docker network.

No Kubernetes credentials, cluster operations, published ports, registry requests
or host installation material. Docker does not exercise the scheduler or CNI.
Use PYTHONPATH=scripts python3 tests/site_workloads.py --help.
"""
import argparse
from concurrent.futures import ThreadPoolExecutor
import json
import os
from pathlib import Path
import re
import secrets
import shutil
import subprocess
import tempfile
import time

from check_hardening import PG_IMAGE
import preview_bundle
from site_kubernetes import phase_files, render
from site_tools import initialize

# Symbolic entries for the renderer only. Never pull or distribute these.
APP = "registry.invalid/fictional-app@sha256:" + "a" * 64
BACKUP = "registry.invalid/fictional-worker@sha256:" + "b" * 64


def fixture_files(folder):
    initialize(folder)
    for host, stem in [("clinic.invalid", "site"), ("healthctl-db", "db")]:
        key = folder / (stem + "_key")
        chain = folder / (stem + "_chain")
        subprocess.run(["openssl", "req", "-new", "-x509", "-newkey", "rsa:2048", "-nodes",
                        "-days", "1", "-subj", "/CN=" + host, "-addext", "subjectAltName=DNS:" + host,
                        "-keyout", str(key), "-out", str(chain)], check=True, stderr=subprocess.DEVNULL)
        # The parent is private. Mount individual files for the disposable users.
        key.chmod(0o444)
        chain.chmod(0o444)
        shutil.copyfile(chain, folder / (stem + "_ca"))
        (folder / (stem + "_ca")).chmod(0o444)


def bind(folder, name, target):
    assert re.fullmatch("[a-z_]+", name) and target.startswith("/run/")
    source = folder / name
    assert source.is_file() and not source.is_symlink()
    return ["--mount", f"type=bind,source={source},target={target},readonly"]


def command(spec, container, images, folder):
    user = spec["securityContext"]
    assert not spec["automountServiceAccountToken"] and not spec["enableServiceLinks"]
    assert user["runAsNonRoot"] and user["runAsUser"] == user["runAsGroup"] == user["fsGroup"]
    assert user["seccompProfile"]["type"] == "RuntimeDefault"
    assert container["imagePullPolicy"] == "Never"
    assert container["securityContext"] == dict(readOnlyRootFilesystem=True,
                                                allowPrivilegeEscalation=False, capabilities={"drop": ["ALL"]})
    uid = user["runAsUser"]
    flags = ["--user", f"{uid}:{uid}"]
    for item in container["env"]:
        assert set(item) == {"name", "value"} and item["name"] not in ("PGPASSWORD", "CLINICAL_DATA_KEY")
        flags.extend(["-e", item["name"] + "=" + item["value"]])
    volumes = {v["name"]: v for v in spec["volumes"]}
    projected = set()
    for mount in container["volumeMounts"]:
        volume = volumes[mount["name"]]
        path = mount["mountPath"]
        if "secret" in volume:
            assert mount["readOnly"] and volume["secret"]["defaultMode"] == 0o440
            for item in volume["secret"]["items"]:
                assert item["path"] == item["key"]
                projected.add(item["key"])
                flags.extend(bind(folder, item["key"], path.rstrip("/") + "/" + item["path"]))
        elif "emptyDir" in volume:
            temp = volume["emptyDir"]
            assert path == "/tmp" and temp["medium"] == "Memory"
            flags.extend(["--tmpfs", "/tmp:rw,mode=1777,size=" + temp["sizeLimit"].replace("Mi", "m")])
        else:
            assert path == "/archives" and volume["persistentVolumeClaim"]["claimName"] == "healthctl-backups"
            flags.extend(["--tmpfs", f"/archives:rw,uid={uid},gid={uid},mode=0700,size=128m"])
    expected = {"db_ca", "database_password"}
    if container["name"] == "backup":
        expected.add("backup_key")
    else:
        expected.add("clinical_data_key")
        if container["name"] == "app":
            expected.update(["site_ca", "site_chain", "site_key", "setup_code"])
    assert projected == expected
    return [*flags, images[container["image"]], *container.get("args", [])]


def exercise(image, backup, folder):
    if not re.fullmatch(r"healthctl-1-qa:hospital-backup-[a-z0-9.-]{1,75}", backup):
        raise ValueError("Use the local staged QA backup worker")
    if not re.fullmatch(r"healthctl-1-qa:hospital-[0-9a-f]{12}-(arm64|amd64)", image):
        raise ValueError("Use the local model-free hospital preview")
    revision = preview_bundle.inspect(image)["Config"]["Labels"]["org.opencontainers.image.revision"]
    images = {APP: preview_bundle.check_image(image, revision), BACKUP: preview_bundle.inspect(backup)["Id"]}
    database = preview_bundle.inspect(PG_IMAGE)["Id"]
    print("Revision", revision, "worker", images[BACKUP], flush=True)
    args = [APP, "https://clinic.invalid", "Fictional", "Practice"]
    settings = dict(image=APP, origin=args[1], clinic=args[2], contact=args[3], backup_image=BACKUP)
    phases = folder.parent / "phases"
    receipts = phase_files(phases, check=False, **settings)
    assert receipts == phase_files(phases, check=True, **settings)
    normal = json.loads((phases / "normal.json").read_bytes())
    assert normal == render(*args, backup_image=BACKUP)
    items = {v["kind"]: v["spec"] for v in normal["items"]}
    deploy = items["Deployment"]
    pod = deploy["template"]["spec"]
    cron = items["CronJob"]
    worker = cron["jobTemplate"]["spec"]["template"]["spec"]
    assert deploy["replicas"] == 2 and not cron["suspend"]
    for phase in ("maintenance", "reconcile"):
        other = json.loads((phases / (phase+".json")).read_bytes())["items"]
        assert other == render(*args, backup_image=BACKUP, **{phase: True})["items"]
        assert next(x for x in other if x["kind"] == "CronJob")["spec"]["suspend"]
    print("Verified the three site phases and backup schedules against one configuration", flush=True)
    fixture_files(folder)
    env = {k: os.environ[k] for k in ("HOME", "PATH", "DOCKER_CONFIG", "DOCKER_HOST", "DOCKER_CONTEXT", "TMPDIR")
           if k in os.environ}
    prefix = "healthctl-workloads-" + secrets.token_hex(8)
    owned = []

    def docker(*cmd, check=True):
        result = subprocess.run(["docker", *cmd], env=env, check=check, timeout=150,
                                stdout=subprocess.PIPE, stderr=subprocess.PIPE, text=True)
        return result.stdout.strip() if check else result.returncode

    network = docker("network", "create", "--internal", prefix)

    def start(name, *cmd):
        cid = docker("run", "--pull=never", "--detach", "--name", prefix + "-" + name,
                     "--network", prefix, "--read-only", "--cap-drop=ALL", "--security-opt=no-new-privileges", *cmd)
        owned.append(cid)
        return cid

    def probe(cid, cmd, success=True):
        end = time.monotonic() + 65
        while time.monotonic() < end:
            if docker("inspect", "--format", "{{.State.Running}}", cid) != "true":
                raise RuntimeError("Workload stopped before probe")
            if docker("exec", cid, *cmd, check=False) == (0 if success else 1):
                return
            time.sleep(.5)
        raise TimeoutError("Rendered workload probe")

    try:
        assert docker("network", "inspect", "--format", "{{.Internal}}", network) == "true"
        mounts = [flag for f in ["database_password", "db_key", "db_chain"]
                  for flag in bind(folder, f, "/run/db/" + f)]
        db = start("db", "--network-alias=healthctl-db", "--user=70:70",
                   "--tmpfs", "/tmp:rw,uid=70,gid=70,mode=0700,size=512m",
                   "--entrypoint=/bin/sh", *mounts, database, "-ec", """
            umask 077
            cp /run/db/db_key /tmp/key
            chmod 0600 /tmp/key
            initdb -D /tmp/data -U clinicalhistory --pwfile=/run/db/database_password \
                --auth-local=trust --auth-host=scram-sha-256 >/dev/null
            sed -i 's/^host /hostssl /' /tmp/data/pg_hba.conf
            # initdb permits only loopback. Allow this isolated Docker subnet
            # only for the fictional database and account over verified TLS.
            echo "hostssl clinicalhistory clinicalhistory $1 scram-sha-256" >>/tmp/data/pg_hba.conf
            exec postgres -D /tmp/data -k /tmp -c listen_addresses='*' -c ssl=on \
                -c ssl_cert_file=/run/db/db_chain -c ssl_key_file=/tmp/key
        """, "workload", docker("network", "inspect", "--format", "{{(index .IPAM.Config 0).Subnet}}", network))
        probe(db, ["pg_isready", "-h", "/tmp", "-U", "clinicalhistory", "-d", "postgres"])
        docker("exec", db, "createdb", "-h", "/tmp", "-U", "clinicalhistory", "clinicalhistory")
        print("Private PostgreSQL ready", flush=True)

        def query(sql):
            return docker("exec", db, "psql", "-h", "/tmp", "-U", "clinicalhistory", "-d", "clinicalhistory",
                          "-XAt", "-v", "ON_ERROR_STOP=1", "-c", sql)

        def run_once(name, spec, container):
            cid = start(name, *command(spec, container, images, folder))
            if docker("wait", cid) != "0":
                raise RuntimeError("Disposable workload failed at " + name)

        init, = pod["initContainers"]
        with ThreadPoolExecutor(max_workers=2) as pool:
            futures = [pool.submit(run_once, "schema-" + str(i), pod, init) for i in range(2)]
            for future in futures:
                future.result()
        print("Both migration and key checks passed", flush=True)
        app, = pod["containers"]
        ready = app["readinessProbe"]["exec"]["command"]
        live = app["livenessProbe"]["exec"]["command"]
        replicas = [start("app-" + str(i), *command(pod, app, images, folder)) for i in range(2)]
        for cid in replicas:
            probe(cid, app["startupProbe"]["exec"]["command"])
            probe(cid, ready)
            probe(cid, live)
            assert docker("exec", cid, "/app", "version").endswith("+git." + revision)
        assert query("""SELECT count(DISTINCT client_addr)>=2 AND bool_and(ssl)
            FROM pg_stat_activity JOIN pg_stat_ssl USING(pid)
            WHERE datname=current_database() AND client_addr IS NOT NULL""") == "t"
        print("Both HTTPS replicas ready with verified database TLS settings", flush=True)
        docker("network", "disconnect", network, replicas[0])
        probe(replicas[0], ready, success=False)
        probe(replicas[0], live)
        probe(replicas[1], ready)
        docker("network", "connect", network, replicas[0])
        probe(replicas[0], ready)
        print("One disconnected replica stayed live but unready. Peer remained ready. Both recovered.", flush=True)
        run_once("backup", worker, worker["containers"][0])
        assert query("SELECT last_error='' AND last_success IS NOT NULL FROM backup_status WHERE id=1") == "t"
        print("Sealed one-shot backup verified. No cluster, persistent volume or scheduler exercised.", flush=True)
    finally:
        errors = [docker("rm", "-f", "-v", cid, check=False) for cid in reversed(owned)]
        errors.append(docker("network", "rm", network, check=False))
        if any(errors):
            raise RuntimeError("Check disposal of the private test: " + prefix)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--image", required=True)
    parser.add_argument("--backup-image", required=True)
    opts = parser.parse_args()
    if not __debug__:
        parser.error("Run with Python assertions enabled")
    with tempfile.TemporaryDirectory(prefix="hc-workload-") as temp:
        exercise(opts.image, opts.backup_image, Path(temp) / "files")
