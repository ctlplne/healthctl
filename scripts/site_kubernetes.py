"""Render a private, digest-pinned application tier offline. Never contact a cluster."""
import argparse
import hashlib
import ipaddress
import json
from pathlib import Path
import re
from urllib.parse import urlsplit

APP = {"app.kubernetes.io/name": "healthctl"}
MOUNT = "/run/site/"


def valid_host(host):
    if not host or len(host) > 253:
        return False
    if re.fullmatch(r"[0-9.]+", host):
        try:
            ipaddress.IPv4Address(host)
        except ValueError:
            return False
        return True
    return all(re.fullmatch(r"[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?", piece)
               for piece in host.split("."))


def verify_image(image):
    # A bare team/repository can refer to the default public registry.
    # Check both pinned images, even in the preloaded (Never) configuration.
    name, _, digest = image.partition("@sha256:")
    registry, _, repository = name.partition("/")
    host, colon, port = registry.partition(":")
    if (not re.fullmatch(r"[0-9a-f]{64}", digest) or len(name) > 255 or not valid_host(host)
            or (host != "localhost" and "." not in host and not colon)
            or (colon and (not re.fullmatch(r"[1-9][0-9]{0,4}", port) or int(port) > 65535))
            or not all(re.fullmatch(r"[a-z0-9]+(?:(?:[._]|__|-+)[a-z0-9]+)*", part)
                       for part in repository.split("/"))):
        raise ValueError("Supply an explicit registry host, repository path and verified sha256 digest.")
    return digest


def secret_volume(name, secret, keys):
    return dict(name=name, secret=dict(secretName=secret, defaultMode=0o440,
                                       items=[dict(key=k, path=k) for k in keys]))


def backup_resources(image, pull, paused, db_env, egress, restrictions):
    """One scheduled encrypted snapshot. No site key, setup code or web credentials."""
    verify_image(image)
    labels = {"app.kubernetes.io/name": "healthctl-backup"}
    metadata = dict(name="healthctl-backup", labels=labels)
    policy = dict(apiVersion="networking.k8s.io/v1", kind="NetworkPolicy", metadata=metadata,
                  spec=dict(podSelector=dict(matchLabels=labels), policyTypes=["Ingress", "Egress"],
                            ingress=[], egress=egress))
    env = dict(db_env, BACKUP_DIR="/archives", BACKUP_DESTINATION="/archives",
               BACKUP_KEY_FILE="/run/archive/backup_key", BACKUP_KEY_REQUIRED="1",
               BACKUP_INTERVAL_HOURS="24", BACKUP_KEEP="7", BACKUP_KEEP_DAYS="30")
    worker = dict(name="backup", image=image, imagePullPolicy=pull, args=["once"],
                  env=[dict(name=k, value=v) for k, v in env.items()], securityContext=restrictions,
                  resources=dict(requests=dict(cpu="250m", memory="256Mi"), limits=dict(cpu="2", memory="1Gi")),
                  volumeMounts=[dict(name="database", mountPath=MOUNT, readOnly=True),
                                dict(name="backup-key", mountPath="/run/archive", readOnly=True),
                                dict(name="archives", mountPath="/archives"),
                                dict(name="work", mountPath="/tmp")])
    # The pinned Alpine worker uses the postgres account. A replacement
    # image needs a separate identity, volume ownership and restore review.
    pod = dict(automountServiceAccountToken=False, enableServiceLinks=False, restartPolicy="Never",
               securityContext=dict(runAsNonRoot=True, runAsUser=70, runAsGroup=70, fsGroup=70,
                                    seccompProfile=dict(type="RuntimeDefault")),
               containers=[worker], volumes=[
                   secret_volume("database", "healthctl-site", ["database_password", "db_ca"]),
                   secret_volume("backup-key", "healthctl-backup", ["backup_key"]),
                   dict(name="archives", persistentVolumeClaim=dict(claimName="healthctl-backups")),
                   dict(name="work", emptyDir=dict(medium="Memory", sizeLimit="64Mi"))])
    job = dict(backoffLimit=0, activeDeadlineSeconds=7200,
               template=dict(metadata=dict(labels=labels), spec=pod))
    cron = dict(apiVersion="batch/v1", kind="CronJob", metadata=metadata,
                spec=dict(schedule="0 2 * * *", timeZone="Etc/UTC", concurrencyPolicy="Forbid",
                          startingDeadlineSeconds=600, suspend=paused, successfulJobsHistoryLimit=2,
                          failedJobsHistoryLimit=3, jobTemplate=dict(spec=job)))
    return [policy, cron]


def render(image, origin, clinic, contact, *, mirror=False, maintenance=False, reconcile=False, backup_image=None):
    digest = verify_image(image)
    if maintenance and reconcile:
        raise ValueError("Choose one site state.")
    if backup_image is not None and verify_image(backup_image) == digest:
        raise ValueError("Supply a separate verified hospital backup worker.")
    url = urlsplit(origin)
    if (origin != "https://" + url.netloc or not valid_host(url.hostname) or url.username is not None or
            url.path or url.query or url.fragment or url.port == 0 or
            not re.fullmatch(r"[a-z0-9.-]+(?::[0-9]{1,5})?", url.netloc)):
        raise ValueError("Supply the clinic HTTPS origin only.")
    if not all(v.strip() and v.isprintable() and len(v) <= 100 for v in (clinic,contact)):
        raise ValueError("Supply non-sensitive, public organization and contact labels.")

    env = dict(HEALTHCTL_ROUTING_MODE="blocked", PGHOST="healthctl-db", PGUSER="clinicalhistory", PGDATABASE="clinicalhistory",
               PGSSLMODE="verify-full", PGSSLROOTCERT=MOUNT+"db_ca", PGPASSWORD_FILE=MOUNT+"database_password",
               CLINICAL_LISTEN=":8443", CLINICAL_CLINIC_MODE="on", CLINICAL_CLINIC_NAME=clinic,
               CLINICAL_CLINIC_CONTACT=contact, CLINICAL_SECURE_COOKIE="true", CLINICAL_PUBLIC_ORIGIN=origin,
               CLINICAL_DATA_KEY_FILE=MOUNT+"clinical_data_key", HEALTHCTL_TLS_CERT_FILE=MOUNT+"site_chain",
               HEALTHCTL_TLS_CA_FILE=MOUNT+"site_ca", HEALTHCTL_TLS_KEY_FILE=MOUNT+"site_key",
               HEALTHCTL_SETUP_CODE_FILE=MOUNT+"setup_code")
    db_env = {k: v for k, v in env.items() if k.startswith("PG")}
    container = dict(image=image, imagePullPolicy="IfNotPresent" if mirror else "Never",
                     env=[dict(name=k,value=v) for k,v in env.items()],
                     resources=dict(requests=dict(cpu="500m",memory="512Mi"),limits=dict(cpu="2",memory="2Gi")),
                     securityContext=dict(allowPrivilegeEscalation=False,readOnlyRootFilesystem=True,
                                          capabilities={"drop":["ALL"]}),
                     volumeMounts=[dict(name="site",mountPath=MOUNT,readOnly=True),dict(name="work",mountPath="/tmp")])
    probe = {"exec":{"command":["/app","healthcheck"]},"periodSeconds":5,"timeoutSeconds":4}
    pods = dict(automountServiceAccountToken=False,enableServiceLinks=False,terminationGracePeriodSeconds=35,
                securityContext=dict(runAsNonRoot=True,runAsUser=65532,runAsGroup=65532,fsGroup=65532,
                                     seccompProfile=dict(type="RuntimeDefault")),
                # Spread alone permits both replicas on the sole eligible host.
                # Share the selector across operational phases and revisions.
                affinity=dict(podAntiAffinity=dict(requiredDuringSchedulingIgnoredDuringExecution=[
                    dict(topologyKey="kubernetes.io/hostname", labelSelector=dict(matchLabels=APP))])),
                topologySpreadConstraints=[dict(maxSkew=1,topologyKey="kubernetes.io/hostname",
                    whenUnsatisfiable="DoNotSchedule",labelSelector=dict(matchLabels=APP))],
                volumes=[dict(name="work",emptyDir=dict(medium="Memory",sizeLimit="128Mi")),
                         secret_volume("site", "healthctl-site", ["database_password", "clinical_data_key", "db_ca",
                                                                "site_ca", "site_chain", "site_key", "setup_code"]),
                         secret_volume("schema", "healthctl-site", ["database_password", "clinical_data_key", "db_ca"])],
                initContainers=[dict(container, name="schema", args=["check-key"],
                                     env=[dict(name=k, value=v) for k, v in env.items()
                                          if k in db_env or k == "CLINICAL_DATA_KEY_FILE"],
                                     volumeMounts=[dict(name="schema", mountPath=MOUNT, readOnly=True),
                                                   dict(name="work", mountPath="/tmp")])],
                containers=[dict(container,name="app",ports=[dict(name="https",containerPort=8443)],
                                 startupProbe=dict(probe,failureThreshold=30),readinessProbe=probe,
                                 livenessProbe={"exec":{"command":["/app","livecheck"]},
                                                "timeoutSeconds":4,"periodSeconds":10,"failureThreshold":6})])
    items = []
    def add(version, kind, **spec):
        items.append(dict(apiVersion=version,kind=kind,metadata=dict(name="healthctl",labels=APP),spec=spec))
    def peer(label, value):
        return dict(podSelector=dict(matchLabels={label:value}))
    dns = dict(peer("k8s-app","kube-dns"),namespaceSelector=dict(matchLabels={"kubernetes.io/metadata.name":"kube-system"}))
    access = "reconcile" if reconcile else "closed" if maintenance else "normal"
    labels = dict(APP, **{"healthctl-access": access})
    ingress_role = "recovery-operator" if reconcile else "ingress"
    # Install the allowlist before creating any application pods.
    add("networking.k8s.io/v1","NetworkPolicy",podSelector=dict(matchLabels=APP),policyTypes=["Ingress","Egress"],
        ingress=[] if maintenance else [{"from":[peer("healthctl-role",ingress_role)],"ports":[dict(protocol="TCP",port=8443)]}],
        egress=[dict(to=[peer("healthctl-role","database")],ports=[dict(protocol="TCP",port=5432)]),
                dict(to=[dns],ports=[dict(protocol=p,port=53) for p in ["TCP","UDP"]])])
    add("v1","Service",selector=labels,ports=[dict(name="https",port=443,targetPort="https")],type="ClusterIP",
        sessionAffinity="ClientIP")
    add("policy/v1","PodDisruptionBudget",minAvailable=1,selector=dict(matchLabels=APP))
    add("apps/v1","Deployment",replicas=0 if maintenance else 1 if reconcile else 2,
        selector=dict(matchLabels=APP), strategy=dict(type="Recreate"),
        template=dict(metadata=dict(labels=labels),spec=pods))
    if backup_image is not None:
        items += backup_resources(backup_image, container["imagePullPolicy"], maintenance or reconcile,
                                  db_env, items[0]["spec"]["egress"], container["securityContext"])
    return dict(apiVersion="v1",kind="List",items=items)


PHASES = {"maintenance.json": {"maintenance": True}, "reconcile.json": {"reconcile": True}, "normal.json": {}}


def phase_files(folder, *, check, **settings):
    """Use one configuration for all phases. Always compare to independent inputs."""
    expected = {name: (json.dumps(render(**settings, **options), indent=2) + "\n").encode()
                for name, options in PHASES.items()}
    if check:
        if (folder.is_symlink() or not folder.is_dir()
                or {file.name for file in folder.iterdir()} != expected.keys()):
            raise ValueError("Expected a dedicated folder with exactly the three phase files.")
    else:
        folder.mkdir(mode=0o700)
    for name, data in expected.items():
        path = folder / name
        if not check:
            with path.open("xb") as out:
                out.write(data)
        if (path.is_symlink() or not path.is_file() or path.stat().st_size != len(data)
                or path.read_bytes() != data):
            raise ValueError("Review the settings and regenerate a fresh folder. Mismatch in " + name)
    return {name: hashlib.sha256(data).hexdigest() for name, data in expected.items()}


if __name__=="__main__":
    p=argparse.ArgumentParser(description=__doc__)
    for field in ("image","origin","clinic","contact"):
        p.add_argument("--"+field,required=True)
    p.add_argument("--mirror",action="store_true",help="Allow a pull from the named private mirror")
    p.add_argument("--backup-image",help="Verified digest reference of the optional hospital-backup worker")
    phase=p.add_mutually_exclusive_group()
    phase.add_argument("--maintenance",action="store_true",help="Remove application ingress and scale to zero")
    phase.add_argument("--reconcile",action="store_true",help="One replica for an isolated operator restore review")
    phase.add_argument("--write-phases", type=Path, help="Create a new folder with all three deployment phases")
    phase.add_argument("--check-phases", type=Path, help="Check all three files against the supplied settings")
    opts = vars(p.parse_args())
    create = opts.pop("write_phases")
    verify = opts.pop("check_phases")
    try:
        if create or verify:
            opts.pop("maintenance")
            opts.pop("reconcile")
            hashes = phase_files(create or verify, check=bool(verify), **opts)
            for name, digest in hashes.items():
                print(digest, " " + name)
        else:
            print(json.dumps(render(**opts),indent=2))
    except OSError:
        p.error("Check the private folder and file permissions. Use a new folder when creating phase files.")
    except ValueError as exc:
        p.error(str(exc))
