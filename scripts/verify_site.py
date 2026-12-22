"""Disposable offline HTTPS installation of a staged, model-free core image."""
import argparse
import hashlib
import http.client
import json
import os
import re
from pathlib import Path
import secrets
import shutil
import socket
import ssl
import subprocess
import tempfile
import time

from site_restore import restore
from site_exit import export_final
import siem_spool
from site_tools import PROJECT, initialize, inspect_site, sizing, recovery_observation


def main():
    parser=argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--image",required=True)
    parser.add_argument("--backup-image",default="healthctl-1-qa:hospital-backup",help="Staged local hospital backup image for the QA project")
    parser.add_argument("--retirement",action="store_true",help="Verify a separate final handoff, last writes and retained volumes")
    parser.add_argument("--failover",action="store_true",help="Also rehearse fencing and physical PostgreSQL standby promotion")
    parser.add_argument("--primary-crash",action="store_true",help="End only the test database process during traffic after verifying synchronous replication")
    parser.add_argument("--database-partition",action="store_true",help="Temporarily detach only the new QA app from its own private records network")
    parser.add_argument("--storage-pressure",action="store_true",help="Fill a separate 1 MiB test tablespace before the first registration")
    parser.add_argument("--objectives",nargs=2,type=int,metavar=("RTO_SECONDS","RPO_SECONDS"),help="Grade restore and any promotion against declared exercise targets")
    args=parser.parse_args()
    if not __debug__:
        parser.error("Run with Python assertions enabled")
    if args.primary_crash and not args.failover:
        parser.error("The simulated crash requires --failover.")
    if args.objectives and min(args.objectives)<0:
        parser.error("Use non-negative objectives.")
    measurements=[]
    def measure(phase,elapsed,exposure,missing):
        result=recovery_observation(phase,elapsed,exposure,missing,*(args.objectives or [None,None]))
        measurements.append(result)
        print("RECOVERY",json.dumps(result,sort_keys=True),flush=True)
    if not re.fullmatch(r"healthctl-1-qa:hospital-backup(?:-[a-z0-9][a-z0-9.-]{0,75})?",args.backup_image):
        parser.error("Stage a healthctl-1-qa:hospital-backup image with an optional local version suffix.")
    if not args.image.startswith("healthctl-1-qa:hospital-"):
        parser.error("Stage a local model-free QA image named healthctl-1-qa:hospital-REV first.")
    with tempfile.TemporaryDirectory(prefix="hc-qa-") as tmp:
        folder=Path(tmp)/"site"
        initialize(folder)
        ha=[]
        if args.failover:
            password=folder/"standby_password"
            password.write_text(secrets.token_urlsafe(32)+"\n")
            password.chmod(0o444)
            ha=["-f",str(PROJECT.with_name("hospital-standby.compose.yaml"))]
        subprocess.run(["openssl","req","-new","-x509","-newkey","rsa:2048","-nodes","-days","2",
                        "-subj","/CN=localhost","-addext","subjectAltName=DNS:localhost",
                        "-keyout",str(folder/"key.pem"),"-out",str(folder/"chain.pem")],
                       check=True,stderr=subprocess.DEVNULL)
        (folder/"key.pem").chmod(0o444)
        shutil.copy(folder/"chain.pem",folder/"ca.pem")
        project="healthctl-site-test-"+secrets.token_hex(6)
        with socket.socket() as probe:
            probe.bind(("127.0.0.1",0))
            port=probe.getsockname()[1]
        overlay=[]
        if args.storage_pressure:
            # Only the disposable initial database has the extra mount. Never
            # fill PGDATA, a host path, or a replacement installation.
            extra=folder/"primary-pressure.yaml"
            extra.write_text('services:\n  db:\n    tmpfs: ["/isolated:rw,size=1m,mode=1777"]\n')
            overlay=["-f",str(extra)]
        origin=f"https://localhost:{port}"
        env={k:os.environ[k] for k in ["PATH","HOME","DOCKER_HOST","DOCKER_CONTEXT","DOCKER_CONFIG","TMPDIR"] if k in os.environ}
        env.update(HEALTHCTL_SITE_DIR=str(folder),HEALTHCTL_IMAGE=args.image,HEALTHCTL_SITE_PORT=str(port),
                   HEALTHCTL_BACKUP_IMAGE=args.backup_image,
                   HEALTHCTL_SITE_CONTACT="Fictional operator",HEALTHCTL_SITE_NAME="Fictional organization",
                   HEALTHCTL_SITE_ORIGIN=origin)
        print(json.dumps(inspect_site(env,sizing(4,3,1,1,2))),flush=True)
        def run(*cmd):
            return subprocess.run(cmd,check=True,env=env,capture_output=True,text=True,timeout=240).stdout.strip()
        def compose(*cmd):
            return run("docker","compose","--env-file",os.devnull,"-p",project,"-f",str(PROJECT),*overlay,*cmd)
        trust=ssl.create_default_context(cafile=str(folder/"ca.pem"))
        def request(path,data=None,cookie=None,csrf=None,method=None):
            conn=http.client.HTTPSConnection("localhost",port,context=trust,timeout=12)
            headers={"Origin":origin,"Content-Type":"application/json"}
            if csrf:
                headers["X-CSRF-Token"]=csrf
            if cookie:
                headers["Cookie"]=cookie
            try:
                conn.request(method or ("GET" if data is None else "POST"),path,None if data is None else json.dumps(data),headers)
                res=conn.getresponse()
                body=res.read()
                assert res.getheader("Cache-Control")=="no-store"
                assert res.getheader("Strict-Transport-Security")
                return res.status,body,res.getheader("Set-Cookie","")
            finally:
                conn.close()
        def sql(statement):
            return compose("exec","-T","db","psql","-U","clinicalhistory","-d","clinicalhistory","-Atc",statement)
        start=time.monotonic()
        try:
            compose("up","--no-build","--pull","never","--wait","-d","db")
            # Fresh disposable schema only. Force the last migration to abort
            # and verify that no partially migrated records or version remain.
            sql("CREATE TABLE installation_access (fault boolean)")
            try:
                compose("run","--rm","--no-deps","-T","app","check-key")
            except subprocess.CalledProcessError as failure:
                assert "database initialization" in failure.stderr
            else:
                raise AssertionError("migration conflict went undetected")
            assert sql("SELECT to_regclass('public.owners') IS NULL AND to_regclass('public.schema_migrations') IS NULL")=="t"
            sql("DROP TABLE installation_access")
            compose("up","--no-build","--pull","never","--wait","-d")
            print("PASS interrupted migration rolled back and clean retry completed",flush=True)
            for name in ("app","db","backup"):
                container=compose("ps","-q",name)
                networks=json.loads(run("docker","inspect","--format","{{json .NetworkSettings.Networks}}",container))
                assert len(networks)==(2 if name=="app" else 1)
                for network in networks:
                    assert run("docker","network","inspect","--format","{{.Internal}}",network)=="true"
            edge=compose("ps","-q","entrance")
            edge_nets=json.loads(run("docker","inspect","--format","{{json .NetworkSettings.Networks}}",edge))
            assert len(edge_nets)==2 and all(not n.endswith("_records") for n in edge_nets)
            assert compose("port","entrance","9443")==f"127.0.0.1:{port}"
            assert request("/readyz")[0]==200 and request("/")[0]==200
            print("PASS internal networks, HTTPS with trusted name, HSTS, no-store, ready and UI",flush=True)
            status,body,_=request("/api/session")
            assert status==200 and json.loads(body)["setupCodeRequired"]
            credentials=dict(username="fictional-owner",password=secrets.token_hex(18))
            assert request("/api/setup",credentials)[0]==403
            code=(folder/"setup_code").read_text().strip()
            status,body,cookie=request("/api/setup",dict(credentials,setupCode=code))
            assert status==200 and json.loads(body)["authenticated"]
            assert all(x in cookie for x in ("Secure","HttpOnly","SameSite=Strict"))
            assert request("/api/clinic/accounts",cookie=cookie.split(";")[0])[0]==200
            print("PASS setup code, private owner, session flags and clinic",flush=True)
            csrf=json.loads(body)["csrf"]
            session=cookie.split(";")[0]
            def post(path,payload):
                status,body,_=request(path,payload,session,csrf)
                assert status==200, (path.split("/")[2],status)
                return json.loads(body)
            status,settings,_=request("/api/settings",cookie=session)
            assert status==200 and json.loads(settings)["routing"]=={"state":"blocked","tasks":[]}
            status,denial,_=request("/api/settings/test",{"provider":{"kind":"openai","model":"fictional"}},session,csrf)
            assert status==400 and b"site has not authorized" in denial
            assert post("/api/settings/test",{"provider":{"kind":"demo","model":"synthetic"}})["synthetic"]
            print("PASS site routing denies external model selection and retains scripted practice",flush=True)
            patients="/api/clinic/patients"
            if args.database_partition:
                # Keep HTTPS reachable and isolate only this newly created
                # service from its database. Never change a host interface.
                app_id=compose("ps","-q","app")
                network=project+"_records"
                if (not app_id or not project.startswith("healthctl-site-test-") or
                        run("docker","inspect","--format",'{{index .Config.Labels "com.docker.compose.project"}} {{index .Config.Labels "com.docker.compose.service"}}',app_id)!=project+" app" or
                        run("docker","network","inspect","--format",'{{index .Labels "com.docker.compose.project"}} {{.Internal}}',network)!=project+" true"):
                    raise RuntimeError("Expected a disposable QA application and private database network")
                assert request("/readyz")[0]==200 and sql("SELECT count(*) FROM patients")=="0"
                outage=time.monotonic()
                run("docker","network","disconnect",network,app_id)
                try:
                    assert request("/readyz")[0]==503
                    assert request("/healthz")[0]==200
                    compose("exec","-T","app","/app","livecheck")
                    status,body,_=request(patients,dict(name="Fictional North",recordNumber="FIX-701"),session,csrf)
                    assert status==503 and b"Reload and check" in body,(status,"database partition")
                    assert b"FIX-701" not in body and b"clinicalhistory" not in body
                    assert sql("SELECT count(*) FROM patients")=="0"
                finally:
                    run("docker","network","connect","--alias","app",network,app_id)
                for _ in range(30):
                    if request("/readyz")[0]==200:
                        break
                    time.sleep(.25)
                else:
                    raise RuntimeError("Readiness did not recover when the database network returned")
                assert request("/api/installation/operations",cookie=session)[0]==200
                assert compose("ps","-q","app")==app_id
                measure("database_reconnect",time.monotonic()-outage,0,0)
                print("PASS database partition, live HTTPS, readiness refusal, redacted 503, session and same container",flush=True)
            if args.storage_pressure:
                def pressure_command(script):
                    return compose("exec","-T","-u","postgres","db","/bin/sh","-ec",script)
                assert sql("SELECT count(*) FROM patients")=="0"
                pressure_command("grep -q ' /isolated tmpfs ' /proc/mounts && mkdir /isolated/records")
                sql("CREATE TABLESPACE pressure LOCATION '/isolated/records'")
                sql("ALTER TABLE patients SET TABLESPACE pressure")
                try:
                    pressure_command("if dd if=/dev/zero of=/isolated/full bs=4096 count=512 2>/dev/null;then exit 2;fi")
                    status,body,_=request(patients,dict(name="Fictional North",recordNumber="FIX-701"),session,csrf)
                    assert status==503 and b"Storage is full" in body and b"Reload and check" in body,(status,"full tablespace")
                    assert b"/isolated" not in body and b"FIX-701" not in body
                    assert sql("SELECT count(*) FROM patients")=="0"
                    assert request("/readyz")[0]==200
                finally:
                    pressure_command("test -f /isolated/full && : > /isolated/full")
                    sql("ALTER TABLE patients SET TABLESPACE pg_default")
                    sql("DROP TABLESPACE pressure")
            saved=post(patients,{"name":"Fictional North","recordNumber":"FIX-701"})["patient"]
            if args.database_partition:
                assert sql("SELECT count(*) FROM patients")=="1"
                print("PASS one successful registration after database reconnection",flush=True)
            if args.storage_pressure:
                assert sql("SELECT count(*) FROM patients")=="1"
                assert "event=storage_full" in compose("logs","app")
                print("PASS primary registration exhausted a 1 MiB isolated tablespace, rollback, redacted 503 and single retry",flush=True)
            erased=post(patients,{"name":"Fictional East","recordNumber":"FIX-702"})["patient"]
            # Back up an active grant. Disposable credentials must be absent,
            # the event must survive and the old read must no longer work.
            assert request("/api/settings",dict(provider=dict(kind="demo",model="synthetic",structured="auto")),session,csrf,"PUT")[0]==200
            def doctor(label):
                accounts=post("/api/clinic/accounts",dict(username=label,password=secrets.token_hex(18),
                    role="clinician",displayName=label))["accounts"]
                return next(a["id"] for a in accounts if a["username"]==label)
            primary,cover=doctor("fictional-primary"),doctor("fictional-cover")
            link=post("/api/clinic/visits",dict(patientId=saved["id"],clinicianId=primary))
            status,intake,temporary=request("/api/visit/open",dict(token=link["token"]))
            assert status==200
            visit_session=temporary.split(";")[0]
            intake=json.loads(intake)
            def submit(path,values):
                status,body,_=request(path,dict(values,requestId=secrets.token_hex(12)),visit_session,intake["csrf"])
                assert status==200, (path.split("/")[2],status)
                return json.loads(body)
            consent=json.loads(request("/api/visit",cookie=visit_session)[1])["consent"]
            e=submit("/api/visit/start",dict(concern="My nose is runny and I keep sneezing.",age=41,urgentNow=False,
                pregnancyRelated=False,noticeVersion=intake["noticeVersion"],consentVersion=consent["version"]))
            for action in ("review","confirm"):
                e=submit("/api/encounters/"+e["id"]+"/actions",dict(action=action,revision=e["revision"]))
            grant=post("/api/clinic/emergency",dict(action="grant",reason="urgent_cover",visit=link["visitId"],recipient=cover,confirm=True))
            def grant_status():
                result,body,_=request("/api/clinic/emergency",cookie=session)
                assert result==200
                rows=json.loads(body)["grants"]
                assert len(rows)==1 and rows[0]["id"]==grant["id"]
                return rows[0]["status"]
            assert grant_status()=="available"
            # Lose a replica only after a second one reports healthy.
            original=compose("ps","-q","app")
            compose("up","--no-build","--pull","never","--scale","app=2","--wait","-d")
            ids=compose("ps","-q","app").splitlines()
            assert len(ids)==2 and original in ids
            loss=time.monotonic()
            run("docker","stop",original)
            assert request("/api/clinic/accounts",cookie=session)[0]==200
            assert len(json.loads(request(patients,cookie=session)[1])["patients"])==2
            print("PASS second application replica preserved session and both patients · %.1fs"%(time.monotonic()-loss),flush=True)
            compose("up","--no-build","--pull","never","--scale","app=1","--wait","-d")
            assert grant_status()=="available"
            checkpoint=post("/api/clinic/audit/verify",{})["checkpoint"]
            # Local POSIX file collector. No directory credentials or external
            # monitoring service. Only the operator's authorized export.
            spool=Path(tmp)/"collector"
            siem_spool.initialize(spool)
            def collect(after):
                status,raw,_=request("/api/clinic/audit/export?after="+str(after),cookie=session)
                assert status==200
                last,more,fresh=siem_spool.publish(spool,raw)
                assert fresh and not more and last>after
                assert siem_spool.publish(spool,raw)==(last,False,False)
                page=spool/f"{after+1:019}"
                events=(page/"events.ndjson").read_bytes()
                assert b"Fictional" not in events and b"checkpoint" not in events and b"FIX-" not in events
                assert all(set(json.loads(line))=={"category","service","installation","eventId","index","role","at"} for line in events.splitlines())
                return last,json.loads((page/"receipt.json").read_bytes())["checkpoint"]
            last,previous=collect(0)
            post("/api/clinic/audit/verify",{"checkpoint":previous})
            last,checkpoint=collect(last)
            print("PASS local SIEM collector accepted two consecutive pages exactly once through event",last,flush=True)
            compose("exec","-T","backup","/bin/sh","/opt/backup.sh","once")
            result=compose("exec","-T","db","psql","-d","clinicalhistory","-U","clinicalhistory","-Atc",
                           "SELECT last_success IS NOT NULL AND last_error='' FROM backup_status")
            assert result=="t"
            # A tiny, isolated tmpfs can fail a real encrypted write without
            # filling the host, database or working snapshot volume.
            previous=sql("SELECT last_success FROM backup_status")
            assert previous
            pressure=folder/"pressure.yaml"
            pressure.write_text('services:\n  backup:\n    tmpfs: ["/pressure:rw,size=16k,mode=1777"]\n')
            compose("-f",str(pressure),"run","--rm","--no-deps","--pull","never","-T","--entrypoint","/bin/sh","backup","-ec", """
                cd /pressure
                printf preserved > clinical-20000101T000000Z.dump.sealed
                if dd if=/dev/zero of=full bs=4096 count=8 2>/dev/null; then exit 2; fi
                if BACKUP_DIR=/pressure /bin/sh /opt/backup.sh once; then exit 3; fi
                test "$(cat clinical-20000101T000000Z.dump.sealed)" = preserved
                test "$(ls -A | wc -l)" = 2
            """)
            assert sql("SELECT last_error FROM backup_status")=="dump_failed"
            assert sql("SELECT last_success FROM backup_status")==previous
            snapshot_started=time.monotonic()
            compose("exec","-T","backup","/bin/sh","/opt/backup.sh","once")
            assert sql("SELECT last_error='' FROM backup_status")=="t"
            assert sql("SELECT last_success FROM backup_status")!=previous
            print("PASS full 16 KiB backup target, previous archive retained, failure recorded and healthy retry",flush=True)
            compose("restart","app")
            compose("up","--no-build","--pull","never","-d","--wait")
            assert request("/api/login",credentials)[0]==200
            log=compose("logs","--no-color","app","backup")
            assert all(x not in log for x in [code,credentials["password"],cookie.split(";")[0],
                                              (folder/"database_password").read_text().strip(),
                                              (folder/"clinical_data_key").read_text().strip(),(folder/"backup_key").read_text().strip()])
            print("PASS backup, restart, login and log hygiene · %.1fs"%(time.monotonic()-start))
            # Exercise a previous snapshot that predates a deletion. Never
            # reconnect normal ingress until that deletion has been replayed.
            assert request(patients+"/"+erased["id"],None,session,csrf,"DELETE")[0]==200
            def restored_patients():
                status,body,_=request(patients,cookie=session)
                assert status==200
                return json.loads(body)["patients"]
            assert restored_patients()==[saved]
            # A registration after the snapshot should be absent from the
            # replacement. Count it explicitly rather than assuming zero loss.
            absent=post(patients,dict(name="Fictional late registration",recordNumber="FIX-704"))["patient"]
            assert absent in restored_patients()
            if args.retirement:
                try:
                    export_final(env,project,compose("ps","-q","db"),folder/"busy.sealed")
                except ValueError as refused:
                    assert "Only the verified" in str(refused)
                else:
                    raise AssertionError("Final export started while the installation was active")
                assert not (folder/"busy.sealed").exists()
                print("PASS refused a final export from an active installation",flush=True)
            recovery=time.monotonic()
            with tempfile.TemporaryFile(buffering=0) as snapshot:
                base=["docker","compose","--env-file",os.devnull,"-p",project,"-f",str(PROJECT)]
                subprocess.run([*base,"exec","-T","backup","/bin/sh","-ec",
                    """cd /var/lib/postgresql/data
                    test -z "$(find . -name 'clinical-*.dump')"
                    archive=$(ls -1r clinical-*.dump.sealed | head -n 1)
                    test "$(head -n 1 "$archive")" = healthctl-desktop-backup-1
                    if healthctl-archive open 3</run/secrets/database_password <"$archive" >/dev/null 2>&1; then exit 1; fi
                    cat "$archive" """],
                    stdout=snapshot,env=env,check=True)
                assert snapshot.tell()>0
                snapshot.seek(0)
                compose("stop","entrance","app","backup")
                # Separate database, volume and containers. All names are
                # generated inside this temporary test, never user projects.
                source=project
                project=source+"-recovery"
                overlay=[]
                try:
                    compose(*ha,"up","--no-build","--pull","never","-d","--wait","db")
                    with tempfile.TemporaryFile(buffering=0) as damaged:
                        damaged.write(snapshot.read(128))
                        damaged.seek(0)
                        try:
                            restore(env,project,damaged,ha)
                        except subprocess.CalledProcessError as refused:
                            if "run" not in refused.cmd:
                                raise
                        else:
                            raise AssertionError("Truncated encrypted archive accepted")
                    snapshot.seek(0)
                    restore(env,project,snapshot,ha)
                    try:
                        snapshot.seek(0)
                        restore(env,project,snapshot,ha)
                    except ValueError as refused:
                        assert "empty writable database" in str(refused)
                    else:
                        raise AssertionError("Restore did not refuse a populated database")
                    print("PASS replacement authenticated sealed archive and refused a second restore over records",flush=True)
                    compose(*ha,"up","--no-build","--pull","never","-d","--wait","entrance")
                    assert request("/api/clinic/accounts",cookie=session)[0]==401
                    status,body,cookie=request("/api/login",credentials)
                    assert status==200
                    session=cookie.split(";")[0]
                    csrf=json.loads(body)["csrf"]
                    assert json.loads(body)["restoreReview"]
                    assert request("/api/clinic/audit/export",cookie=session)[0]==423
                    assert request("/api/settings/test",{},session,csrf)[0]==423
                    assert post("/api/clinic/audit/verify",{"checkpoint":checkpoint})["count"]>0
                    assert erased in restored_patients()
                    assert absent not in restored_patients()
                    assert request(patients+"/"+erased["id"],None,session,csrf,"DELETE")[0]==200
                    assert restored_patients()==[saved]
                    assert post("/api/installation/reconciled",dict(deletions=True,accounts=True,retention=True))["ok"]
                    assert request("/api/clinic/accounts",cookie=session)[0]==401
                    status,body,cookie=request("/api/login",credentials)
                    assert status==200 and not json.loads(body)["restoreReview"]
                    session=cookie.split(";")[0]
                    assert grant_status()=="closed"
                    print("PASS active emergency grant survived as closed audit metadata without restoring its login",flush=True)
                    assert restored_patients()==[saved]
                    assert request("/api/installation/operations",cookie=session)[0]==200
                    measure("sealed_restore",time.monotonic()-recovery,recovery-snapshot_started,1)
                    print("PASS first-host loss, prior checkpoint and deletion replay · one retained row, one reconciled deletion · %.1fs"%(time.monotonic()-recovery))
                    if args.failover:
                        # Only in this temporary restoration project. The standby
                        # begins with an empty, independent Docker volume.
                        compose(*ha,"exec","-T","-u","postgres","db","sh","/opt/prepare-replication.sh")
                        compose(*ha,"up","--no-build","--pull","never","--wait","-d","standby")
                        def replica(statement):
                            return compose(*ha,"exec","-T","standby","psql","-X","-v","ON_ERROR_STOP=1",
                                           "-U","clinicalhistory","-d","clinicalhistory","-Atc",statement)
                        assert replica("SELECT pg_is_in_recovery()")=="t"
                        assert sql("SELECT count(*) FROM pg_stat_replication WHERE state='streaming' AND usename='healthctl_standby'")=="1"
                        csrf=json.loads(body)["csrf"]
                        primary_id=compose(*ha,"ps","-q","db")
                        assert primary_id and project==source+"-recovery"
                        assert run("docker","inspect","--format",'{{index .Config.Labels "com.docker.compose.project"}}',primary_id)==project
                        assert run("docker","inspect","--format",'{{index .Config.Labels "com.docker.compose.service"}}',primary_id)=="db"
                        if args.primary_crash:
                            # Applied to this synthetic primary only, after its
                            # standby is running. Acknowledgement requires replay.
                            sql("ALTER SYSTEM SET synchronous_standby_names = 'healthctl_rehearsal'")
                            sql("ALTER SYSTEM SET synchronous_commit = 'remote_apply'")
                            assert sql("SELECT pg_reload_conf()")=="t"
                            for _ in range(30):
                                if sql("SELECT count(*) FROM pg_stat_replication WHERE application_name='healthctl_rehearsal' AND sync_state='sync'")=="1":
                                    break
                                time.sleep(.25)
                            else:
                                raise RuntimeError("No synchronous test standby")
                            assert sql("SHOW synchronous_commit")=="remote_apply"
                            run("docker","update","--restart=no",primary_id)
                        later=post(patients,dict(name="Fictional after streaming",recordNumber="FIX-703"))["patient"]
                        point=post("/api/clinic/audit/verify",{})["checkpoint"]
                        if not args.primary_crash:
                            failover=time.monotonic()
                            compose(*ha,"stop","entrance","app")
                        position=sql("SELECT pg_current_wal_flush_lsn()")
                        for _ in range(60):
                            if replica("SELECT pg_last_wal_replay_lsn() >= '"+position+"'::pg_lsn")=="t":
                                break
                            time.sleep(.25)
                        else:
                            raise RuntimeError("Standby missed the last acknowledged write")
                        if args.primary_crash:
                            failover=time.monotonic()
                            run("docker","kill","--signal=KILL",primary_id)
                            assert request("/readyz")[0]==503
                            assert request("/healthz")[0]==200
                            compose(*ha,"stop","entrance","app")
                            print("PASS abrupt synthetic primary outage, readiness failed while liveness stayed available",flush=True)
                        else:
                            run("docker","update","--restart=no",primary_id)
                            compose(*ha,"stop","db")
                        assert run("docker","inspect","--format","{{.State.Running}} {{.HostConfig.RestartPolicy.Name}}",primary_id)=="false no"
                        compose(*ha,"exec","-T","standby","sh","-ec",'pg_ctl -D "$PGDATA" promote -w -t 40')
                        assert replica("SELECT pg_is_in_recovery()")=="f"
                        promoted=[*ha,"-f",str(PROJECT.with_name("hospital-promoted.compose.yaml"))]
                        compose(*promoted,"up","--no-build","--pull","never","--wait","-d","entrance","backup")
                        assert run("docker","inspect","--format","{{.State.Running}}",primary_id)=="false"
                        assert restored_patients()==[later,saved]
                        assert post("/api/clinic/audit/verify",{"checkpoint":point})["count"]>0
                        assert post(patients,dict(name="Fictional after promotion"))["patient"]["name"]=="Fictional after promotion"
                        assert grant_status()=="closed"
                        assert (folder/"standby_password").read_text().strip() not in compose(*ha,"logs","db","standby")
                        measure("crash_promotion" if args.primary_crash else "planned_promotion",time.monotonic()-failover,0,0)
                        print("PASS streaming standby, replay confirmed, primary fenced, promotion, session, audit, deletion and subsequent write · %.1fs"%(time.monotonic()-failover),flush=True)
                finally:
                    try:
                        compose(*ha,"down","--remove-orphans","-v")
                    finally:
                        project=source
            if args.retirement:
                # The source is still quiescent. This separate final handoff
                # must retain the write omitted by the scheduled snapshot
                # and must not undo the subsequent deletion.
                assert project==source and source.startswith("healthctl-site-test-")
                database_id=compose("ps","-q","db")
                archive=folder/"exit.sealed"
                receipt=export_final(env,project,database_id,archive)
                assert receipt["archiveVerified"] and receipt["isolatedRestore"]=="pending"
                with archive.open("rb") as complete:
                    assert hashlib.file_digest(complete,"sha256").hexdigest()==receipt["sha256"]
                assert archive.stat().st_size==receipt["bytes"]
                assert archive.stat().st_mode & 0o077 == 0
                try:
                    export_final(env,project,database_id,archive)
                except ValueError as refused:
                    assert "new absolute" in str(refused)
                else:
                    raise AssertionError("Final archive was overwritten")
                print("PASS final encrypted export, independent digest check and refusal to overwrite",flush=True)
                project=source+"-exit-recovery"
                overlay=[]
                try:
                    compose("up","--no-build","--pull","never","-d","--wait","db")
                    with archive.open("rb",buffering=0) as sealed:
                        restore(env,project,sealed)
                    assert sql("SELECT count(*) FROM sessions")=="0"
                    assert sql("SELECT count(*) FROM chatgpt_vault")=="0"
                    compose("up","--no-build","--pull","never","-d","--wait","entrance")
                    assert request("/api/clinic/accounts",cookie=session)[0]==401
                    status,body,cookie=request("/api/login",credentials)
                    assert status==200 and json.loads(body)["restoreReview"]
                    session=cookie.split(";")[0]
                    csrf=json.loads(body)["csrf"]
                    assert post("/api/clinic/audit/verify",{"checkpoint":checkpoint})["count"]>0
                    assert restored_patients()==[absent,saved]
                    assert post("/api/installation/reconciled",dict(deletions=True,accounts=True,retention=True))["ok"]
                    assert request("/api/clinic/accounts",cookie=session)[0]==401
                    status,body,cookie=request("/api/login",credentials)
                    assert status==200 and not json.loads(body)["restoreReview"]
                    session=cookie.split(";")[0]
                    assert restored_patients()==[absent,saved]
                    assert grant_status()=="closed"
                    print("PASS final handoff restored the last registration, earlier deletion, closed grants and audit continuity",flush=True)
                finally:
                    try:
                        compose("down","--remove-orphans","-v")
                    finally:
                        project=source
                volumes=[source+"_"+name for name in ("database","snapshots")]
                def created():
                    return [run("docker","volume","inspect","--format","{{.CreatedAt}}",v) for v in volumes]
                before=created()
                compose("down")
                assert not run("docker","ps","-aq","--filter","label=com.docker.compose.project="+source)
                assert created()==before and all(before)
                print("PASS source shutdown kept both original volumes before disposal of the fictional test project",flush=True)
        except Exception:
            print(compose("ps","--format","{{.Service}} {{.Status}}"))
            raise
        finally:
            compose("down","--remove-orphans","-v")

    if any(m["outcome"]=="missed" for m in measurements):
        raise SystemExit("One or more declared exercise objectives were missed.")

if __name__=="__main__":
    main()
