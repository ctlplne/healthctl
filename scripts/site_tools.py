"""Size, initialize and preflight an isolated HTTPS hospital installation."""
import argparse
import base64
import json
import math
import os
from pathlib import Path
import platform
import secrets
import shutil
import socket
import ssl
import subprocess
from urllib.parse import urlsplit

ROOT = Path(__file__).resolve().parents[1]
PROJECT = ROOT / "deploy/hospital.compose.yaml"


def sizing(visits, days, mib, peak, snapshots):
    if not (1 <= visits <= 1_000_000 and 1 <= days <= 36500 and 0 < mib <= 512
            and 1 <= peak <= 1_000_000 and 1 <= snapshots <= 365):
        raise ValueError("Check daily visits, retained days, MiB per visit, peak sessions and snapshots.")
    raw = visits * days * mib / 1024
    return dict(cpu=max(2, math.ceil(peak / 25)), ramGiB=4 + math.ceil(peak / 20),
                databaseGiB=math.ceil(8 + 2 * raw), snapshotsGiB=math.ceil(1.25 * raw * snapshots),
                modelResources="excluded", basis="planning estimate, no measured throughput guarantee")


def create_backup_key(folder):
    if not folder.is_absolute() or folder.is_symlink() or folder.stat().st_mode & 0o077:
        raise ValueError("Use an absolute private site directory.")
    key=folder/"backup_key"
    with key.open("x") as out:
        out.write(secrets.token_urlsafe(32)+"\n")
    key.chmod(0o444)


def initialize(folder):
    folder.mkdir(mode=0o700, parents=True, exist_ok=False)
    create_backup_key(folder)
    for name, value in {"clinical_data_key":base64.b64encode(secrets.token_bytes(32)).decode(),
                        "database_password":secrets.token_urlsafe(32),
                        "setup_code":secrets.token_hex(16)}.items():
        file = folder / name
        with file.open("x") as out:
            out.write(value + "\n")
        # Non-root containers read each separate bind mount. The site
        # directory is accessible only to the host operator.
        file.chmod(0o444)


def inspect_site(env, capacity, *, check_port=True):
    folder = Path(env["HEALTHCTL_SITE_DIR"])
    origin = urlsplit(env["HEALTHCTL_SITE_ORIGIN"])
    port = int(env.get("HEALTHCTL_SITE_PORT", "19443"))
    if origin.scheme != "https" or not origin.hostname or origin.username or origin.path or origin.query or origin.fragment:
        raise ValueError("Use an HTTPS origin without a path or credentials.")
    if not folder.is_absolute() or folder.is_symlink() or folder.stat().st_mode & 0o077:
        raise ValueError("Use an absolute path to a private site directory with permissions 0700.")
    for name in ["clinical_data_key","backup_key","database_password","setup_code","ca.pem","chain.pem","key.pem"]:
        file=folder/name
        if not file.is_file() or file.is_symlink() or not file.stat().st_size:
            raise ValueError("Missing or linked site file " + name)
    if len(base64.b64decode((folder/"clinical_data_key").read_text().strip(),validate=True))!=32:
        raise ValueError("Expected a 256-bit data key.")
    if len((folder/"database_password").read_text().strip())<24 or len(bytes.fromhex((folder/"setup_code").read_text()))<16:
        raise ValueError("Check the database and setup secrets.")
    key=(folder/"backup_key").read_text().strip()
    if len(key)<32 or len(key)>1024 or not key.isascii() or not key.isprintable() or any(
            key==(folder/name).read_text().strip() for name in ["clinical_data_key","database_password","setup_code"]):
        raise ValueError("Use a separate generated backup key.")
    ctx=ssl.create_default_context(ssl.Purpose.CLIENT_AUTH,cafile=str(folder/"ca.pem"))
    ctx.load_cert_chain(folder/"chain.pem", folder/"key.pem",password=lambda:"")
    subprocess.run(["openssl","verify","-CAfile",str(folder/"ca.pem"),"-untrusted",str(folder/"chain.pem"),
                    "-verify_hostname",origin.hostname,str(folder/"chain.pem")],check=True,stdout=subprocess.DEVNULL)
    subprocess.run(["openssl","x509","-checkend","86400","-in",str(folder/"chain.pem"),"-noout"],
                   check=True,stdout=subprocess.DEVNULL)
    if check_port:
        with socket.socket() as test:
            test.bind(("127.0.0.1",port))
    command=["docker","compose","--env-file",os.devnull,"-f",str(PROJECT),"config","--images"]
    images=set(subprocess.check_output(command,env=env,text=True).splitlines())
    versions=[subprocess.check_output(["docker","image","inspect","--format","{{.Id}}",tag],env=env,text=True).strip()
              for tag in sorted(images)]
    host=shutil.disk_usage(folder).free//2**30
    info=json.loads(subprocess.check_output(["docker","info","--format",'{"cpu":{{.NCPU}},"bytes":{{.MemTotal}}}'],env=env))
    return dict(os=platform.system(),hostArchitecture=platform.machine(),images=versions,port=port,
                dockerCPU=info["cpu"],dockerGiB=round(info["bytes"]/2**30,1),hostFreeGiB=host,estimate=capacity,
                belowEstimate=info["cpu"]<capacity["cpu"] or info["bytes"]<capacity["ramGiB"]*2**30 or host<capacity["databaseGiB"]+capacity["snapshotsGiB"],
                remaining="Confirm Docker volume space, GPU needs, certificate trust and backup target separately.")


def main():
    p=argparse.ArgumentParser(description=__doc__)
    p.add_argument("action",choices=["size","init","check","add-backup-key"])
    p.add_argument("--visits",type=int,default=50)
    p.add_argument("--days",type=int,default=30)
    p.add_argument("--mib",type=float,default=1)
    p.add_argument("--peak",type=int,default=5)
    p.add_argument("--snapshots",type=int,default=7)
    a=p.parse_args()
    try:
        capacity=sizing(a.visits,a.days,a.mib,a.peak,a.snapshots)
        if a.action=="add-backup-key":
            create_backup_key(Path(os.environ["HEALTHCTL_SITE_DIR"]))
            print("Added a backup key. Escrow it separately before starting the new worker.")
            return
        if a.action=="init":
            folder=Path(os.environ["HEALTHCTL_SITE_DIR"])
            if not folder.is_absolute():
                raise ValueError("Use an absolute private site path.")
            initialize(folder)
            print("Created site secrets. Add ca.pem, chain.pem and key.pem privately, then run check.")
            return
        result=inspect_site(os.environ.copy(),capacity) if a.action=="check" else capacity
        print(json.dumps(result,indent=2))
        if result.get("belowEstimate"):
            raise SystemExit("Capacity below estimate. Review requirements before installation.")
    except (ValueError,OSError,KeyError,subprocess.CalledProcessError) as exc:
        raise SystemExit("Preflight could not complete. Check site files, local Docker images, TLS, port and settings. "+str(exc)) from None

def recovery_observation(phase, downtime, exposure, missing_writes, rto, rpo):
    """Summarize a synthetic drill. Always compare before rounding."""
    if phase not in ("sealed_restore", "planned_promotion", "crash_promotion", "database_reconnect", "wal_recovery"):
        raise ValueError("Unknown recovery phase")
    if any(not math.isfinite(t) or t < 0 for t in (downtime, exposure, missing_writes)):
        raise ValueError("Invalid recovery measurement")
    if (rto is None) != (rpo is None) or any(type(t) is not int or t < 0 for t in (rto,rpo) if t is not None):
        raise ValueError("Supply both objectives in whole seconds, or neither")
    return dict(phase=phase, durationSeconds=round(downtime,3), exposureBoundSeconds=round(exposure,3),
                missingFixtureWrites=missing_writes, targetSeconds=dict(recovery=rto, exposure=rpo),
                outcome="ungraded" if rto is None else "within" if downtime<=rto and exposure<=rpo else "missed")


if __name__=="__main__":
    main()
