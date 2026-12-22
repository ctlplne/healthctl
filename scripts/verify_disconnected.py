"""Stage first, then start disposable loopback-only namespaces with no pulls.
All in-container processes share only their own database's network namespace.
This exercises software with scripted fictional responses and no local models.
"""
import argparse
import base64
import json
from pathlib import Path
import os
import re
import secrets
import subprocess
import tempfile
import time

from check_hardening import PG_IMAGE

ROOT=Path(__file__).resolve().parents[1]


def main():
    p=argparse.ArgumentParser(description=__doc__)
    p.add_argument("--core",required=True)
    p.add_argument("--browser",required=True)
    p.add_argument("--from-browser", help="Earlier staged test image when the two revisions need different UI checks")
    p.add_argument("--from-core", help="Earlier local synthetic preview for an in-place upgrade and separate snapshot rollback")
    p.add_argument("--fixture", help="Preloaded Python protocol fixture for additional upgrade and outage checks")
    p.add_argument("--observe",action="store_true",help="Require the isolated trace QA image and reject unrecognized connection attempts")
    p.add_argument("--printed-only",action="store_true",help="Only the independent printed-panel exercise")
    p.add_argument("--save-printed-screen",action="store_true",help="Capture the synthetic line viewer in build/v1")
    p.add_argument("--observe-runtime",metavar="NUMBER",help="Also observe matching disposable browser and database counters")
    p.add_argument("--observe-journeys",action="store_true",help="Include the 22 Playwright checks in the runtime measurement")
    p.add_argument("--compare-shell",action="store_true",help="Separate Chromium headless shell control only, no desktop browser verdict")
    p.add_argument("--record-browser", choices=["chromium", "firefox", "webkit"],
                   help="Supplemental diary and printed tests with a matching QA driver. The 22 journeys still use Chromium.")
    p.add_argument("--specialist-upgrade",action="store_true",help="Check three earlier fictional specialist histories in a separate upgrade rehearsal")
    args=p.parse_args()
    if args.specialist_upgrade and not args.from_core:
        p.error("The specialist history check requires the earlier packaged application")
    if args.record_browser and (args.from_core or args.compare_shell or
                                (args.observe_journeys and args.record_browser != "chromium") or
                                not args.browser.startswith("healthctl-1-qa:browser-engines-")):
        p.error("Stage a QA browser-engines image. Run updates, shell and other engine checks separately.")
    if args.observe_journeys and (not args.observe_runtime or args.printed_only):
        p.error("The full browser comparison needs --observe --observe-runtime NUMBER without --printed-only")
    if args.compare_shell and not args.observe_journeys:
        p.error("Use --observe-journeys to compare the test shell")
    if args.observe_runtime is not None and (not args.observe or not re.fullmatch(r"[0-9]+",args.observe_runtime)):
        p.error("Use --observe-runtime NUMBER with --observe")
    if not __debug__:
        p.error("Run with Python assertions enabled")
    if args.from_browser and (not args.from_core or not args.from_browser.startswith("healthctl-1-qa:browser-")):
        p.error("Use the previous staged browser only with a previous preview")
    if args.fixture and (not args.from_core or not args.fixture.startswith("healthctl-1-qa:fixture-")):
        p.error("Only a pre-staged synthetic protocol fixture can be used during this upgrade")
    if args.from_core and (args.observe or args.printed_only):
        p.error("Run the instrumented or printed-only test separately from the upgrade")
    env={k:os.environ[k] for k in ("HOME","PATH","DOCKER_CONFIG","DOCKER_HOST","DOCKER_CONTEXT","TMPDIR") if k in os.environ}
    env.update(POSTGRES_PASSWORD=secrets.token_urlsafe(24),CLINICAL_DATA_KEY=base64.b64encode(secrets.token_bytes(32)).decode(),
               CLINICAL_E2E_PASSWORD=secrets.token_urlsafe(24))
    env["PGPASSWORD"]=env["POSTGRES_PASSWORD"]
    def run(*cmd,**kwargs):
        output=subprocess.run(["docker",*cmd],check=True,env=env,timeout=1200,**kwargs)
        return (output.stdout or b"").decode().strip()
    def output(*cmd):
        return run(*cmd,stdout=subprocess.PIPE)
    if not all(x.startswith(("healthctl-test-","healthctl-1-qa:")) for x in (args.core,args.browser)):
        p.error("Stage the model-free QA images first.")
    pg,core,browser=[output("image","inspect","--format","{{.Id}}",v) for v in (PG_IMAGE,args.core,args.browser)]
    fixture=output("image","inspect","--format","{{.Id}}",args.fixture) if args.fixture else None
    fixture_url="http://127.0.0.1:8090/v1"
    def instrumented(role, base):
        name="healthctl-1-qa:observed-"+role+"-"+args.observe_runtime
        image=output("image","inspect","--format","{{.Id}}",name)
        def layers(ref):
            return json.loads(output("image","inspect","--format","{{json .RootFS.Layers}}",ref))
        parent,child=layers(base),layers(image)
        if not parent or len(child)<=len(parent) or child[:len(parent)]!=parent:
            raise RuntimeError("Unexpected counter image base for "+role)
        entry=json.loads(output("image","inspect","--format","{{json .Config.Entrypoint}}",image))
        if entry[:2]!=["/counter/runtime-observe.sh",role]:
            raise RuntimeError("Missing counter entry point")
        return image

    executable="/ms-playwright/chromium-1193/chrome-linux/chrome"
    if args.compare_shell:
        executable="/ms-playwright/chromium_headless_shell-1193/chrome-linux/headless_shell"
        print("Comparison only · headless test shell · no ordinary browser verdict",flush=True)
    runtime_browser=browser
    trace_args=[]
    if args.observe_runtime:
        trace_args=["--tmpfs","/observations:rw,nosuid,nodev,noexec,size=128m,mode=1777"]
        pg=instrumented("database",pg)
        runtime_browser=instrumented("browser",browser)
        print("Observed browser image",runtime_browser,flush=True)
    earlier_browser=browser
    previous=None
    if args.from_core:
        from preview_bundle import check_image, inspect, PREFIX
        def checked(tag):
            if not tag.startswith(PREFIX):
                p.error("Only tagged synthetic previews can be used for this drill")
            item=inspect(tag)
            revision=item["Config"]["Labels"]["org.opencontainers.image.revision"]
            return check_image(tag,revision),item["Architecture"]
        previous,arch=checked(args.from_core)
        candidate,target=checked(args.core)
        if core!=candidate or previous==candidate or arch!=target:
            p.error("Stage two distinct builds for the same platform")
        if args.from_browser:
            earlier_browser=output("image","inspect","--format","{{.Id}}",args.from_browser)
        print("Previous image and test image IDs",previous,earlier_browser,flush=True)
    print("Staged image IDs",pg,core,browser,flush=True)
    runtime_failures=[]
    phases=["source","restore","printed"]
    if previous:
        phases.insert(2,"rollback")
    with tempfile.TemporaryFile() as snapshot, tempfile.TemporaryFile() as before:
        for phase in (["printed"] if args.printed_only else phases):
            tag="healthctl-loop-"+secrets.token_hex(6)
            db=tag+"-db"
            app=tag+"-app"
            namespace="container:"+db
            running=[]
            pg_args=["-e","PGDATA=/var/lib/postgresql/data/observed"] if args.observe_runtime else []
            try:
                run("run","--pull=never","-d","--network=none","--name",db,
                    "-e","POSTGRES_PASSWORD","-e","POSTGRES_DB=clinicalhistory","-e","POSTGRES_USER=clinicalhistory",
                    "--tmpfs","/var/lib/postgresql/data:rw,size=1g",*trace_args,*pg_args,pg,stdout=subprocess.DEVNULL)
                running.append(db)
                assert output("inspect","--format","{{.HostConfig.NetworkMode}}",db)=="none"
                def verify_isolation():
                    # Docker Desktop's kernel creates dormant, unaddressed
                    # tunnel devices even in an empty network namespace.
                    interfaces=output("exec",db,"cat","/proc/net/dev")
                    counters={r.split(":")[0].strip():list(map(int,r.split(":")[1].split()))
                              for r in interfaces.splitlines() if ":" in r}
                    assert "lo" in counters
                    for name,stats in counters.items():
                        if name=="lo":
                            continue
                        assert name in {"tunl0","gre0","gretap0","erspan0","ip_vti0","ip6_vti0","sit0","ip6tnl0","ip6gre0"}
                        assert len(stats)==16 and all(n==0 for n in stats)
                    links=output("exec",db,"ip","addr").splitlines()
                    seen=set()
                    for line in links:
                        if line and line[0].isdigit():
                            interface=line.split(":")[1].split("@")[0].strip()
                            seen.add(interface)
                            if interface!="lo":
                                assert "state DOWN" in line
                        elif line.strip().startswith(("inet ","inet6 ")):
                            assert interface=="lo"
                    assert seen==set(counters)
                    assert not output("exec",db,"ip","route")
                    assert not output("exec",db,"ip","-6","route")
                    print("PASS lo only active, no IPv4/IPv6 route, no non-loopback packets",flush=True)
                verify_isolation()
                for _ in range(90):
                    try:
                        output("exec",db,"pg_isready","-h","127.0.0.1","-U","clinicalhistory","-d","clinicalhistory")
                        break
                    except subprocess.CalledProcessError:
                        time.sleep(1)
                else:
                    raise RuntimeError("Private PostgreSQL failed to start")
                print(phase,"PostgreSQL ready · only lo active, no published ports",flush=True)
                if phase in ("restore","rollback"):
                    saved=before if phase=="rollback" else snapshot
                    saved.seek(0)
                    run("exec","-i",db,"pg_restore","-U","clinicalhistory","-d","clinicalhistory","--single-transaction",
                        "--exit-on-error","--no-owner","--no-acl",stdin=saved)
                options=["-e","CLINICAL_ALLOWED_ENDPOINTS="+fixture_url] if fixture else []
                def start(identity):
                    legacy = []
                    if args.specialist_upgrade and phase == "source" and identity == previous:
                        legacy = ["-e","CLINICAL_SCOPE_CHILDREN=on","-e","CLINICAL_SCOPE_PREGNANCY=on"]
                    run("run","--pull=never","-d","--name",app,"--network",namespace,
                        "-e","PGHOST=127.0.0.1","-e","PGUSER=clinicalhistory","-e","PGDATABASE=clinicalhistory",
                        "-e","PGPASSWORD","-e","PGSSLMODE=disable","-e","CLINICAL_DATA_KEY","-e","CLINICAL_LISTEN=127.0.0.1:8080",
                        "--read-only","--tmpfs","/tmp:rw,size=128m","--cap-drop=ALL",*options,*legacy,identity,stdout=subprocess.DEVNULL)
                    running.append(app)
                    assert output("inspect","--format","{{.Image}}",app)==identity
                start(previous if previous and phase in ("source","rollback") else core)
                def verify_attempts():
                    if not args.observe:
                        return
                    # The program and its children write only address metadata
                    # to a short-lived tmpfs. Never copy trace lines or bodies.
                    counts=output("exec",app,"awk","-f","/offline-connect.awk","/tmp/offline.calls")
                    if len(counts.split())!=4 or not all(x.isdecimal() for x in counts.split()):
                        raise RuntimeError("Missing connection attempt counters")
                    postgres,unix,connected,unknown=map(int,counts.split())
                    print(f"{phase} calls · loopback database={postgres} Unix={unix} connected writes={connected} unexplained={unknown}",flush=True)
                    if args.observe_runtime:
                        run("exec",db,"awk","-v","role=database","-f","/counter/runtime-observe.awk","/observations/calls")
                    if not postgres or unknown:
                        raise RuntimeError("Connection observation was incomplete or included an unexpected destination")
                def ready():
                    for _ in range(45):
                        try:
                            output("exec",app,"/app","healthcheck")
                            return
                        except subprocess.CalledProcessError:
                            time.sleep(1)
                    raise RuntimeError("Core failed readiness")
                ready()
                common=["run","--pull=never","--rm","--network",namespace,"--shm-size=512m",
                        "-e","PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH="+executable,
                        "-e","CLINICAL_E2E_URL=http://127.0.0.1:8080","-e","CLINICAL_E2E_PASSWORD","-e","CLINICAL_E2E_SPEECH_FIXTURE=1"]
                def exercise_node(script, *options):
                    auxiliary=[]
                    if args.record_browser:
                        auxiliary=["-e","QA_RECORD_BROWSER="+args.record_browser]
                        print("Supplemental",args.record_browser,phase,script,flush=True)
                    cmd=[*common,*trace_args,"-i",*options,*auxiliary,runtime_browser,"node","-"]
                    program=(ROOT/"tests"/script).read_bytes()
                    if not args.observe_runtime:
                        return run(*cmd,input=program,stdout=subprocess.PIPE)
                    step=next((item.split("=",1)[1] for item in options if item.startswith("STEP=")), "printed")
                    return observe_browser(cmd,step,program)

                def observe_browser(cmd,step,program=None):
                    # Collect all the independent checkpoints, including the
                    # database, when a functioning browser fails its egress gate.
                    result=subprocess.run(["docker",*cmd],env=env,input=program,capture_output=True,timeout=1200)
                    counters=[line for line in result.stderr.decode(errors="replace").splitlines()
                              if re.fullmatch(r"(?:GROUPS|DATAGRAM|MESSAGE|TARGETS|UNPARSED|PROCESS|OBSERVED browser)(?: [A-Za-z]+ [0-9]+)+",line)]
                    for line in counters:
                        print(phase+"/"+step, line,flush=True)
                    observed=[line for line in counters if line.startswith("OBSERVED browser ")]
                    if len(observed)!=1:
                        raise RuntimeError("Missing browser counters")
                    fields=observed[0].split()[2:]
                    counts={k:int(n) for k,n in zip(fields[::2],fields[1::2],strict=True)}
                    if set(counts)!={"sockets","application","unix","kernel","connected","otherPeer","batch","unknown"}:
                        raise RuntimeError("Invalid browser counters")
                    if not counts["sockets"] or not counts["application"]:
                        raise RuntimeError("Missing connection observation")
                    failed=any(counts[k] for k in ("otherPeer","batch","unknown"))
                    if result.returncode!=(1 if failed else 0):
                        if step=="journeys" and result.returncode!=0:
                            raise subprocess.CalledProcessError(result.returncode,["docker","run"],output=result.stdout)
                        # Never echo unfiltered test stderr (cookies, raw rows, traces).
                        for line in result.stderr.decode(errors="replace").splitlines():
                            if re.fullmatch(r"VISIT_ACTION (obscured|moving|disabled|outside|hidden|unknown) [01]{12}",line):
                                print(line,flush=True)
                            if re.fullmatch(r"VISIT_FAILURE (startup|login|reconcile|diary|journal|configure|intake|answers|confirm|topics|report|correct|reopen|position|click|history|verify|research|cache) (AssertionError|TimeoutError|TypeError|Error) [0-9]{1,4}",line):
                                print(line,flush=True)
                        if step=="printed":
                            for line in result.stderr.decode(errors="replace").splitlines():
                                if re.fullmatch(r"PANEL_FAILURE (startup|setup|render|upload|extraction|viewer|geometry|summary) ([0-9]|[12][0-9]|30) (0|[1-5][0-9]{2}) (AssertionError|TimeoutError|TypeError|Error) [0-9]{1,4}", line):
                                    print(line,flush=True)
                        raise RuntimeError("Observed browser exercise failed")
                    if failed:
                        runtime_failures.append(f"{phase}/{step}")
                    return result.stdout.decode().strip()
                if phase=="printed":
                    evidence=exercise_node("printed.cjs","-e","QA_SCREEN="+("printed" if args.save_printed_screen else ""))
                    saved=False
                    for line in evidence.splitlines():
                        if line.startswith("SYNTHETIC_SCREEN "):
                            assert args.save_printed_screen and not saved
                            png=base64.b64decode(line.split(" ",1)[1],validate=True)
                            assert png.startswith(b"\x89PNG\r\n\x1a\n") and len(png)<4<<20
                            folder=ROOT/"build/v1"
                            folder.mkdir(exist_ok=True,parents=True)
                            path=folder/("printed-"+secrets.token_hex(6)+".png")
                            with path.open("xb") as target:
                                target.write(png)
                            print("Synthetic screenshot",path,flush=True)
                            saved=True
                        else:
                            print(line,flush=True)
                    assert saved==args.save_printed_screen
                    verify_isolation()
                    verify_attempts()
                    continue
                def exercise_browser(image, cases, *options):
                    # Require both viewport runs for each selected journey.
                    # A matching subset must never pass as the complete set.
                    try:
                        command=["npm","run","test:e2e","--","--reporter=list","--grep","|".join(cases)]
                        if args.observe_journeys:
                            report=observe_browser([*common,*trace_args,*options,runtime_browser,*command],"journeys")
                        else:
                            report=run(*common,*options,image,*command,stdout=subprocess.PIPE)
                    except subprocess.CalledProcessError as exc:
                        for line in (exc.stdout or b"").decode(errors="replace").splitlines():
                            if re.search(r"^\s*(?:✘|✓|\d+\) \[|\d+ failed|\d+ passed|Error: |TimeoutError: |.*workflow.spec.ts:\d+:\d+\))",line):
                                print(line[:220],flush=True)
                        raise
                    print(report,flush=True)
                    result=re.search(r"^\s*(\d+) passed\b",report,re.M)
                    if not result or int(result.group(1)) < 2*len(cases):
                        raise RuntimeError("Disconnected browser coverage incomplete")
                    for case in cases:
                        for target in ("desktop","mobile"):
                            if not any("✓" in line and "["+target+"]" in line and case in line for line in report.splitlines()):
                                raise RuntimeError("Missing disconnected check "+target+" "+case)
                additions=["Front desk recovers","Local evidence lookup","Staged literature needs",
                           "A mixed-language diary","Emergency guidance precedes","A lost episode receipt"]
                if phase=="source":
                    original=["Owner setup and synthetic encounter","Fictional clinic on a throttled phone",
                              "Household profile requires","Open-ended fictional practice","Main screens pass automated"]
                    exercise_browser(earlier_browser,original if previous else original+additions)
                def specialist(step):
                    if not args.specialist_upgrade:
                        return
                    proof=exercise_node("scope-upgrade.cjs","-e","STEP="+step,"-e","QA_SCOPE_RECEIPT")
                    if step=="seed":
                        fixtures=json.loads(proof)
                        assert len(fixtures)==3 and all(set(x)=={"id","digest"} and
                            re.fullmatch("[A-Za-z0-9_-]{8,96}",x["id"]) and
                            re.fullmatch("[a-f0-9]{64}",x["digest"]) for x in fixtures)
                        env["QA_SCOPE_RECEIPT"]=proof
                    else:
                        assert proof==env["QA_SCOPE_RECEIPT"]
                    print("PASS three prior specialist histories",phase,step,flush=True)
                def verify(mode,updated=False):
                    entry="after" if updated or phase=="restore" else "before"
                    marker=["-e","SNAPSHOT="+entry] if previous else []
                    if args.record_browser and mode!="source":
                        marker.extend(["-e","QA_VISIT_RECEIPT"])
                    proof=exercise_node("offline.cjs","-e","STEP="+mode,*marker)
                    if args.record_browser and mode=="source":
                        receipts=re.findall(r"^VISIT_RECEIPT ([a-f0-9]{64})$",proof,re.M)
                        assert len(receipts)==1
                        env["QA_VISIT_RECEIPT"]=receipts[0]
                        proof=re.sub(r"^VISIT_RECEIPT .*$","",proof,flags=re.M)
                    print(proof,flush=True)
                verify("restore" if phase=="rollback" else phase)
                if phase in ("restore","rollback"):
                    specialist("rollback" if phase=="rollback" else "restricted")
                verify_attempts()
                run("restart",app,stdout=subprocess.DEVNULL)
                ready()
                verify("restart")
                verify_isolation()
                verify_attempts()
                def save(target):
                    run("exec",db,"pg_dump","-U","clinicalhistory","-d","clinicalhistory","-Fc","--no-owner","--no-acl",
                        *["--exclude-table-data=public."+table for table in ("sessions","installation_access","org_login_attempts","brief_access","consultation_briefs","visit_answer_checks","chatgpt_vault")],
                        stdout=target)
                    assert target.tell()>0
                    print("Portable snapshot completed",flush=True)
                if phase=="source":
                    if previous:
                        specialist("seed")
                        save(before)
                        run("stop",app,stdout=subprocess.DEVNULL)
                        run("rm","-v",app,stdout=subprocess.DEVNULL)
                        running.remove(app)
                        verify_isolation()
                        start(core)
                        ready()
                        verify("upgrade",True)
                        specialist("restricted")
                        if args.from_browser:
                            exercise_browser(browser, additions)
                        if fixture:
                            fake=tag+"-protocol"
                            run("run","--pull=never","-d","--network",namespace,"--name",fake,
                                "--read-only","--cap-drop=ALL",fixture,stdout=subprocess.DEVNULL)
                            running.append(fake)
                            exercise_browser(browser,["Local evidence lookup","Medicine choices stay optional",
                                "Staged literature needs","Continuous personal visit","Urgent screen interrupts"],
                                "-e","CLINICAL_E2E_PROVIDER_URL="+fixture_url)
                            verify("reachable",True)
                            run("stop",fake,stdout=subprocess.DEVNULL)
                            verify("outage",True)
                        run("restart",app,stdout=subprocess.DEVNULL)
                        ready()
                        verify("restart",True)
                        specialist("restricted")
                        verify_isolation()
                        print("PASS offline replacement on the same database and restart",flush=True)
                    save(snapshot)
                if phase=="rollback":
                    print("PASS earlier build and original snapshot in fresh isolation",flush=True)
            finally:
                for container in reversed(running):
                    run("rm","-f","-v",container,stdout=subprocess.DEVNULL)
    if runtime_failures:
        raise RuntimeError("Unexpected or unclassified browser connection attempts in "+", ".join(runtime_failures))
    if args.record_browser:
        print("Supplemental record browser:",args.record_browser,"· Linux test build only. All Playwright suite checks use Chromium.")
    if args.printed_only:
        print("PASS isolated OCR and printed regions")
        return
    if args.observe_journeys:
        print("PASS sampled application, database and", "headless test shell only" if args.compare_shell else "Chromium",
              "counters including 22 journeys, diary, restart, restore and printed checks. No inference.")
    elif args.observe_runtime:
        print("PASS sampled application, database and browser counters for diary, restart, restore and printed checks. Other browser journeys and inference require separate coverage.")
    elif args.observe:
        print("PASS no unexplained app connection attempts at sampled checkpoints. Browser, database and model processes require separate coverage.")
    print("PASS", "three" if previous else "two",
          "isolated installations, restart and recovered fictional diary · external networking absent. Model qualification pending.")


if __name__=="__main__":
    main()
