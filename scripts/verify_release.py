"""Exercise the combined release on isolated local volumes with fictional reports."""

import argparse
import base64
import hashlib
import json
import os
from pathlib import Path
import re
import secrets
import subprocess
import sys
import tempfile
import time
from urllib.error import HTTPError

import synthetic_reports as samples
import preview_bundle
from read_brief import read_brief
from verify_restore import Client, reconcile, demo, owner

ROOT = Path(__file__).resolve().parents[1]
MODEL_GUIDANCE = (ROOT / "internal/clinical/model-guidance.txt").read_text().strip()


def same(left, right, message):
    if left != right:
        if isinstance(left, dict) and isinstance(right, dict):
            fields = sorted(k for k in left.keys() | right.keys() if left.get(k) != right.get(k))
            message += " (fields that differ: " + ", ".join(fields) + ")"
        raise AssertionError(message)


def maintenance_environment(env, workspace, config, project, image):
    # maintenance.py is a separate Compose client. The parent's -f options
    # do not reach it. Pin the already tested tag without a build fallback.
    overlay = workspace / "maintenance.yaml"
    overlay.write_text("services:\n  app:\n    image: " + json.dumps(image) +
                       "\n    build: !reset null\n    pull_policy: never\n")
    pinned = dict(env, COMPOSE_FILE=os.pathsep.join(map(str, (ROOT / "compose.yaml", overlay))),
                  COMPOSE_PATH_SEPARATOR=os.pathsep)
    data = subprocess.check_output(["docker", "compose", "--env-file", str(config), "-p", project,
                                    "config", "--format", "json"], cwd=ROOT, env=pinned)
    app = json.loads(data)["services"]["app"]
    if app.get("build") is not None or app.get("image") != image or app.get("pull_policy") != "never":
        raise RuntimeError("Maintenance would not use the staged image exclusively")
    return pinned


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--v1-image", "--baseline-image", dest="baseline_image", default="clinical-history:verification-v1")
    parser.add_argument("--staged-preview", help="Run the exact model-free image already staged for this commit")
    parser.add_argument("--out", type=Path, default=ROOT / "build/release-drill.json")
    parser.add_argument(
        "--profile-validator",
        action="store_true",
        help="Also run the official HL7 FHIR validator image offline.",
    )
    parser.add_argument(
        "--study-pair",
        action="store_true",
        help="Save a matched pair of genuine printed synthetic reports for instrument practice.",
    )
    args = parser.parse_args()
    if os.environ.get("HEALTHCTL_MODEL_FREE") not in ("0", "1"):
        parser.error("Set HEALTHCTL_MODEL_FREE=1 for development. The full speech build requires separate approval.")
    base = secrets.token_hex(5)
    source, dest, rollback = (
        "clinical-upgrade-" + base,
        "clinical-restore-" + base,
        "clinical-rollback-" + base,
    )
    results = []
    model_free = os.environ.get("HEALTHCTL_MODEL_FREE") == "1"
    candidate = {}
    if args.staged_preview:
        if not model_free:
            parser.error("Preview drills require HEALTHCTL_MODEL_FREE=1")
        revision = preview_bundle.current()
        identity = preview_bundle.check_image(args.staged_preview, revision)
        candidate = dict(revision=revision, preview=args.staged_preview, imageID=identity)
    browser_image = "healthctl-study-" + base
    if args.study_pair:
        subprocess.run(["docker", "build", "-t", browser_image, "-f", "tests/browser.Dockerfile", "."],
                       cwd=ROOT, check=True)


    def passed(test):
        results.append(test)
        print("PASS", test, flush=True)

    with tempfile.TemporaryDirectory() as directory:
        workspace = Path(directory)
        config = workspace / ".env"
        config.write_text(
            "CLINICAL_DATA_KEY="
            + base64.b64encode(secrets.token_bytes(32)).decode()
            + "\nPOSTGRES_PASSWORD="
            + secrets.token_hex(32)
            + "\n"
        )
        config.chmod(0o600)
        v1 = workspace / "v1.yaml"
        v1.write_text(
            "services:\n  app:\n    image: " + json.dumps(args.baseline_image) + "\n"
        )
        staged = workspace / "staged.yaml"
        if candidate:
            staged.write_text("services:\n  app:\n    pull_policy: never\n    image: " + json.dumps(args.staged_preview) + "\n")
        env = dict(
            {k: os.environ[k] for k in ("PATH", "HOME", "DOCKER_HOST", "DOCKER_CONTEXT",
                                          "TMPDIR", "DOCKER_CONFIG") if k in os.environ},
            CLINICAL_QA_TARGET="core" if model_free else "application",
            CLINICAL_PUBLIC_ORIGIN="",
            CLINICAL_SECURE_COOKIE="false",
            OPENAI_API_KEY="",
            ANTHROPIC_API_KEY="",
            BYOM_API_KEY="",
            CLINICAL_ALLOWED_ENDPOINTS="http://fixture:8090/v1",
            CLINICAL_BACKUP_KEEP="1",
            CLINICAL_BACKUP_KEEP_DAYS="1",
            CLINICAL_BACKUP_INTERVAL_HOURS="24",
        )
        for name in (
            "CLINICAL_DATA_KEY",
            "POSTGRES_PASSWORD",
            "CLINICAL_BACKUP_DIRECTORY",
        ):
            env.pop(name, None)
        # The upgrade drill exercises the self-contained installation. The
        # separate browser suite provisions its own fictional SMART endpoints.
        for name in ("NAME", "FHIR_BASE", "AUTHORIZE_URL", "TOKEN_URL", "CLIENT_ID", "REDIRECT_URI", "AUTH_ISSUER"):
            env["CLINICAL_EHR_" + name] = ""

        def compose(project, *command, old=False, **kwargs):
            files = ["-f", "compose.yaml", "-f", "compose.verify.yaml"]
            if old:
                files += ["-f", str(v1)]
            elif candidate:
                files += ["-f", str(staged)]
            port = {source: "18441", dest: "18442", rollback: "18443"}[project]
            local = dict(env, CLINICAL_PORT=port)
            return subprocess.run(
                [
                    "docker",
                    "compose",
                    "--env-file",
                    str(config),
                    "-p",
                    project,
                    *files,
                    *command,
                ],
                cwd=ROOT,
                env=local,
                check=True,
                **kwargs,
            )

        def start_candidate(project, *extra):
            if candidate:
                if extra:
                    compose(project, "build", *extra)
                compose(project, "up", "-d", "--no-build", "--pull", "never", "--wait", "app", *extra)
                cid = compose(project, "ps", "-q", "app", stdout=subprocess.PIPE).stdout.decode().strip()
                actual = subprocess.check_output(["docker", "inspect", "--format", "{{.Image}}", cid], text=True).strip()
                same(actual, identity, "Running container differs from staged preview")
                passed("Running preview image matches the exact staged image on " + ("upgrade" if project == source else "restore"))
            else:
                compose(project, "up", "-d", "--build", "--wait", "app", *extra)

        def print_handout(candidate):
            pair = args.out.resolve().parent / "study-pair"
            pair.mkdir(parents=True, exist_ok=True)
            target = pair / ("brief.pdf" if candidate else "baseline.pdf")
            with target.open("wb") as output:
                subprocess.run(
                    [
                        "docker",
                        "run",
                        "--rm",
                        "-i",
                        "--network",
                        "container:" + source + "-app-1",
                        "--shm-size=512m",
                        "-v",
                        f"{ROOT / 'tests/print-study.cjs'}:/ui/print-study.cjs:ro",
                        browser_image,
                        "node",
                        "/ui/print-study.cjs",
                    ],
                    input=json.dumps(
                        {
                            "owner": owner,
                            "concern": "My nose is runny and I keep sneezing.",
                            "candidate": candidate,
                        }
                    ).encode(),
                    stdout=output,
                    check=True,
                )
            if candidate:
                for filename in ("baseline", "brief"):
                    data = (pair / (filename + ".pdf")).read_bytes()
                    readable = compose(
                        source,
                        "exec",
                        "-T",
                        "app",
                        "pdftotext",
                        "-layout",
                        "-",
                        "-",
                        input=data,
                        stdout=subprocess.PIPE,
                    ).stdout
                    assert b"sneezing" in readable.lower() and (
                        b"unreviewed" in readable.lower()
                        or b"not reviewed" in readable.lower()
                    )
                    if filename == "brief":
                        pages = readable.decode().strip().split("\f")
                        assert len(pages) == 1 and MODEL_GUIDANCE in " ".join(pages[0].split())
                    (pair / (filename + ".txt")).write_bytes(readable)
                manifest = {
                    "study": "Printed handoff rehearsal",
                    "practiceOnly": True,
                    "cases": [
                        {
                            "id": "nasal-print-rehearsal",
                            "complaint": "nasal symptoms",
                            "group": "adult",
                            "baseline": "baseline.pdf",
                            "candidate": "brief.pdf",
                            "expectedUrgent": False,
                            "expectedAbstain": False,
                            "facilitatorKey": {
                                "concern": "Runny nose and sneezing",
                                "timeline": "Yesterday, after being outdoors",
                                "warning": "No active warning was shown in this fictional encounter",
                                "outstanding": "Use the report's explicitly stated limitations",
                                "patientUnderstanding": "An AI-generated unreviewed estimate to discuss at a visit.",
                            },
                        }
                    ],
                }
                (pair / "case.json").write_text(json.dumps(manifest, indent=2) + "\n")
                passed(
                    "Matched handouts printed by the baseline and the combined UI for the same synthetic visit"
                )

        def act(c, e, action, **fields):
            if action == "assess" or (action == "retry" and e.get("failedTask") == "assessment"):
                # The baseline release predates the separate assessment acknowledgment.
                notice = c.call("/session").get("assessmentNotice")
                if notice:
                    fields.update(assessmentAcknowledged=True, assessmentNoticeVersion=notice["version"])
            return c.call(
                "/encounters/" + e["id"] + "/actions",
                "POST",
                dict(
                    fields,
                    action=action,
                    requestId=secrets.token_hex(12),
                    revision=e["revision"],
                ),
            )

        def create(c, cfg, concern, report=False):
            state = c.call("/session")
            c.call("/settings", "PUT", {"provider": cfg})
            body = dict(
                concern=concern,
                age=35,
                pregnancyRelated=False,
                urgentNow=False,
                noticeVersion=state["noticeVersion"],
                disclosedProvider=cfg,
                requestId=secrets.token_hex(12),
            )
            if report:
                body["reportFirst"] = True
            return c.call("/encounters", "POST", body)

        # Both operator accounts belong to this fictional installation. The
        # owner remains separate. Never transfer the owner journal or password.
        def operator(client, label):
            login = dict(username="fictional-" + label, password=secrets.token_urlsafe(24))
            created = client.call("/clinic/accounts", "POST",
                                  dict(login, displayName="Fictional " + label, role="operator"))
            account = next(a for a in created["accounts"] if a["username"] == login["username"])
            assert account["role"] == "operator"
            session = Client("18441")
            assert session.call("/login", "POST", login)["role"] == "operator"
            return session, account["id"], login

        def operator_limits(session):
            session.call("/installation/operations")
            assert all(a["role"] in ("staff", "vitals")
                       for a in session.call("/clinic/accounts")["accounts"])
            for url in ("/encounters", "/clinic/day", "/clinic/audit/export", "/diary"):
                try:
                    session.call(url, reauth=False)
                except HTTPError as refusal:
                    assert refusal.code == 403
                else:
                    raise AssertionError("Operator exceeded aggregate scope")

        def withdrawn_return(client, source_record, report, reviewed):
            """Copy one previously approved result and withdraw only the new copy."""
            item = next(r for r in source_record["reportReviews"]
                        if r["active"] and r["documentId"] == report and r["rowId"] == reviewed)
            state = client.call("/session")
            cfg = dict(kind="compatible", model="fixture-ok", structured="auto",
                       endpoint="http://fixture:8090/v1")
            client.call("/settings", "PUT", {"provider": cfg})
            request = dict(concern="Fictional return visit.", age=35,
                           pregnancyRelated=False, urgentNow=False, noticeVersion=state["noticeVersion"],
                           disclosedProvider=cfg, requestId=secrets.token_hex(12),
                           returnVisit=dict(source=source_record["id"], revision=source_record["revision"],
                                            consent=True, reviewIds=[item["id"]]))
            copied = client.call("/encounters", "POST", request)
            assert copied["returnSource"] == source_record["id"]
            assert len(copied["documents"]) == len(copied["reportReviews"]) == 1
            document = copied["documents"][0]
            assert document["priorEncounter"] == source_record["id"]
            assert document["priorRevision"] == source_record["historyRevision"]
            assert len(document["rows"]) == 1 and document["rows"][0]["id"] == reviewed
            assert copied["reportReviews"][0]["row"] == item["row"]
            repeat = client.call("/encounters", "POST", request)
            same(repeat["id"], copied["id"], "Repeated return created a second visit")
            revised = act(client, copied, "withdraw_report_row", documentId=report, rowId=reviewed)
            assert revised["revision"] > copied["revision"]
            assert revised["reportReviews"][0]["withdrawn"] and not revised["reportReviews"][0]["active"]
            assert not any(f["active"] and f.get("documentId") == report for f in revised["facts"])
            assert not revised.get("confirmedRevision")
            route = "/encounters/" + revised["id"]
            def check_return(reader):
                result = reader.call(route)
                for key in ("returnSource", "revision", "historyRevision", "confirmedRevision", "facts",
                            "documents", "reportReviews", "reportConsents", "warnings"):
                    same(result.get(key), revised.get(key), "Return changed " + key)
                current = reader.call("/encounters/" + source_record["id"])
                same(current["revision"], source_record["revision"], "Return altered the earlier visit")
                assert item in current["reportReviews"]
                original = reader.browser.open(reader.url + route + "/documents/" + report + "/original")
                assert hashlib.sha256(original.read()).digest() == hashlib.sha256(txt).digest()
                try:
                    act(reader, copied, "authorize_report", documentId=report, rowIds=[reviewed])
                except HTTPError as refused:
                    assert refused.code == 409
                else:
                    raise AssertionError("A stale operation disclosed a withdrawn report")
            check_return(client)
            return check_return

        def pending_consultation(client, history, warning, dependent):
            # Use a new pair of confirmed records and a separate visit session.
            # Exercise the real grant, without logging a reference or clinical text.
            name = "Fictional Devon"
            cfg = dict(kind="compatible", model="fixture-ok", structured="auto",
                       endpoint="http://fixture:8090/v1")
            client.call("/settings", "PUT", {"provider": cfg})
            practice_login = dict(username="synthetic-clinician", password=secrets.token_urlsafe(24))
            accounts = client.call("/clinic/accounts", "POST", dict(
                **practice_login, role="clinician", displayName="Fictional doctor"))["accounts"]
            clinician = next(a["id"] for a in accounts if a["username"] == "synthetic-clinician")
            person = client.call("/clinic/patients", "POST", dict(
                name=name, recordNumber="FIX-034", birthYear=1991))["patient"]
            submitted = dict(patientId=person["id"], clinicianId=clinician, requestId=secrets.token_hex(16))
            link = client.call("/clinic/visits", "POST", submitted)
            submitted["day"] = link["day"]
            saved = dict(visitId=link["visitId"], patientId=person["id"], day=link["day"], alreadyCreated=True)

            def receipt(who):
                reply = who.call("/clinic/visits", "POST", submitted)
                assert reply == saved, "A repeated visit submission must return only the saved receipt"

            receipt(client)

            def assigned(who):
                visits = who.call("/clinic/day?date=" + link["day"])["visits"]
                row = next(v for v in visits if v["visitId"] == link["visitId"])
                assert row["clinicianId"] == clinician and row["observerId"] == 0
                assert row["assignmentVersion"]
                return row["assignmentVersion"]

            version = assigned(client)
            def check_assignment(who):
                restored = assigned(who)
                assert restored != version
                try:
                    who.call("/clinic/visits/" + link["visitId"] + "/assignment", "PUT",
                             dict(clinicianId=0, assignmentVersion=version))
                except HTTPError as refused:
                    assert refused.code == 409
                else:
                    raise AssertionError("An assignment from before the restore cleared a clinician")
                assert assigned(who) == restored

            visit = Client("18441")
            state = visit.call("/visit/open", "POST", {"token": link["token"]})
            consent = visit.call("/visit")["consent"]
            record = visit.call("/visit/start", "POST", dict(
                requestId=secrets.token_hex(12), concern="Fictional follow-up.", age=35,
                pregnancyRelated=False, urgentNow=False, noticeVersion=state["noticeVersion"],
                consentVersion=consent["version"]))
            for action in ("review", "confirm"):
                record = act(visit, record, action)
            def handoff(who, account, action, **fields):
                return who.call("/encounters/" + account["id"] + "/consultation-brief", "POST",
                                dict(action=action, revision=account["revision"], confirm=True,
                                     policy="consultation-history/1", **fields))
            def approve():
                code = handoff(visit, record, "request")["reference"]
                pair = dict(registeredName=name, reference=code)
                preview = handoff(client, history, "preview", **pair)
                assert any(line.get("active") and warning["message"] in line["text"] for line in preview["lines"])
                assert "DO-NOT-DISCLOSE" not in json.dumps(preview)
                assert handoff(client, history, "approve", preview=preview["preview"], **pair)["ok"]

            approve()
            accounts = client.call("/clinic/accounts", "POST", dict(
                username="synthetic-cover", role="clinician",
                displayName="Fictional cover", password=secrets.token_urlsafe(24)))["accounts"]
            cover = next(a["id"] for a in accounts if a["username"] == "synthetic-cover")
            emergency = "/clinic/emergency"
            grant = client.call(emergency, "POST", dict(
                action="grant", reason="urgent_cover", visit=link["visitId"], recipient=cover, confirm=True))
            def cover_state():
                return next(g["status"] for g in client.call(emergency)["grants"] if g["id"] == grant["id"])
            assert cover_state() == "available"
            assert db("SELECT count(*) FROM consultation_briefs WHERE approved_at IS NOT NULL") == b"1"
            client.call("/profiles/switch", "POST", dependent)
            client.call("/profiles/switch", "POST", {"id": 1})
            assert db("SELECT count(*) FROM consultation_briefs") == b"0"
            assert cover_state() == "closed"
            passed("Switching profiles and back closed the active consultation and emergency grants")
            approve()
            assigned_user = Client("18441")
            assigned_user.call("/login", "POST", practice_login)
            review = "/encounters/" + record["id"] + "/answer-check"
            current = assigned_user.call(review)
            assert current["status"] == "none"
            answer = next(a for a in record["answers"] if a["active"] and a["kind"] == "concern")
            assigned_user.call(review, "POST", dict(id=secrets.token_hex(16), approved=True,
                               version=current["version"], revision=record["revision"],
                               action="request", answerId=answer["id"]))
            assert visit.call(review)["status"] == "requested"
            assert db("SELECT count(*) FROM visit_answer_checks") == b"1"
            return record["id"], record["revision"], receipt, check_assignment

        file_request = samples.file_request

        try:
            subprocess.run(
                ["docker", "image", "inspect", args.baseline_image],
                check=True,
                stdout=subprocess.DEVNULL,
            )
            compose(source, "up", "--no-build", "-d", "--wait", "db", "app", old=True)
            c = Client("18441")
            c.call("/setup", "POST", owner)
            v = create(c, demo, "My nose is runny and I keep sneezing.")
            for name, text in [
                ("answer", "Yesterday"),
                ("answer", "After being outdoors"),
                ("review", ""),
                ("confirm", ""),
                ("assess", ""),
            ]:
                v = act(c, v, name, text=text)
            vpath = "/encounters/" + v["id"]
            old = c.call(vpath + "/export")
            assert old["assessments"][0]["items"]
            passed("Baseline fixture installed, completed, assessed and exported")
            if args.study_pair:
                print_handout(False)
            snapshot = workspace / "pre-upgrade.dump"
            with snapshot.open("wb") as out:
                compose(
                    source,
                    "exec",
                    "-T",
                    "db",
                    "pg_dump",
                    "-U",
                    "clinicalhistory",
                    "-d",
                    "clinicalhistory",
                    "-Fc",
                    "--no-owner",
                    "--no-acl",
                    "--exclude-table-data=public.sessions", "--exclude-table-data=public.org_login_attempts",
                    "--exclude-table-data=public.consultation_briefs", "--exclude-table-data=public.visit_answer_checks",
                    stdout=out,
                )
            def db(query):
                return compose(source, "exec", "-T", "db", "psql", "-U", "clinicalhistory", "-d", "clinicalhistory",
                               "-Atc", query, stdout=subprocess.PIPE).stdout.strip()
            # A baseline from before the session policy has no record of when a
            # password was entered; a later one, such as beta 6, already does.
            had_session_policy = db("SELECT count(*) FROM schema_migrations WHERE name LIKE '%012_session_policy.sql'") == b"1"
            start_candidate(source, "fixture")
            if had_session_policy:
                # The session proved its password minutes ago under the same
                # policy, so it still downloads. Once that is no longer recent,
                # it is asked again.
                c.call(vpath + "/export", reauth=False)
                db("UPDATE sessions SET authenticated_at=now()-interval '1 hour'")
            # The session from before the upgrade still works, but a download
            # needs the password again (migration 012).
            try:
                c.call(vpath + "/export", reauth=False)
                raise AssertionError("a session from before the upgrade downloaded without the password")
            except HTTPError as refused:
                same(refused.code, 403, "a session from before the upgrade was not asked for the password")
            upgraded = c.call(vpath + "/export")
            same(c.call("/ehr"), {"enabled": False}, "unconfigured portal attempted to enable itself")
            passed("Upgraded installation keeps portal integration disabled until the operator configures it")
            for field in (
                "historyRevision",
                "answers",
                "facts",
                "warnings",
                "summaries",
                "assessments",
                "notice",
                "reviewStatus",
            ):
                same(old[field], upgraded[field], "migration changed " + field)
            same(upgraded["modelGuidance"], MODEL_GUIDANCE, "old encounter export lost current model guidance")
            passed(
                "Upgrade preserved the baseline owner, active session (which re-enters the password to download), evidence, warning state and historical assessment"
            )
            if args.study_pair:
                print_handout(True)
            compose(rollback, "up", "-d", "--wait", "db", old=True)
            with snapshot.open("rb") as inp:
                compose(
                    rollback,
                    "exec",
                    "-T",
                    "db",
                    "pg_restore",
                    "-U",
                    "clinicalhistory",
                    "-d",
                    "clinicalhistory",
                    "--exit-on-error",
                    "--single-transaction",
                    "--no-owner",
                    "--no-acl",
                    stdin=inp,
                )
            compose(rollback, "up", "-d", "--no-build", "--wait", "app", old=True)
            previous = Client("18443")
            previous.call("/login", "POST", owner)
            rolled = previous.call(vpath + "/export")
            same(
                {k: v for k, v in rolled.items() if k != "exportedAt"},
                {k: v for k, v in old.items() if k != "exportedAt"},
                "rollback report changed",
            )
            passed(
                "Application rollback restored the pre-upgrade snapshot under the baseline binary and reproduced the original export"
            )
            assert c.call("/region")["emergency"] == ""
            env.update(CLINICAL_LOCALE="en-US", CLINICAL_UNITS="us-customary")
            compose(source, "up", "-d", "--wait", "--no-build", "app")
            same(c.call("/region")["locale"], "en-US", "US locale not applied")
            passed("Generic emergency default and US English regional configuration")
            archived = upgraded["assessments"][0]
            e = create(
                c,
                {
                    "kind": "compatible",
                    "model": "fixture-report",
                    "structured": "auto",
                    "endpoint": "http://fixture:8090/v1",
                },
                "It burns when I urinate.",
                True,
            )
            path = "/encounters/" + e["id"]
            assert not e.get("pending") and not e.get("turns")
            txt = (
                "Patient name: DO-NOT-DISCLOSE\nTest | Result | Collected\n"
                "Leukocyte esterase | Trace | 2026-10-09\n"
            ).encode()
            receipt = secrets.token_hex(12)
            first = file_request(c, e, "urine.txt", txt, receipt)
            duplicate = file_request(c, e, "urine.txt", txt, receipt)
            same(
                first["revision"],
                duplicate["revision"],
                "duplicate upload changed record",
            )
            e = first
            d = e["documents"][0]
            row = next(x for x in d["rows"] if x["name"] == "Leukocyte esterase")
            assert row["value"] == "Trace" and row["collectionDate"] == "2026-10-09"
            row["subject"] = "self"
            e = act(
                c, e, "review_report_row", documentId=d["id"], rowId=row["id"], row=row
            )
            preview = c.call(
                path + "/documents/" + d["id"] + "/preview",
                "POST",
                {"rowIds": [row["id"]]},
            )
            assert len(
                preview["extracts"]
            ) == 1 and "DO-NOT-DISCLOSE" not in json.dumps(preview)
            e = act(c, e, "authorize_report", documentId=d["id"], rowIds=[row["id"]])
            e = act(c, e, "continue")
            assert e["questionSource"]["rowId"] == row["id"]
            e = act(c, e, "answer", text="Before the sample")
            if e["state"] != "history_review":
                e = act(c, e, "review")
            e = act(c, e, "confirm")
            e = act(c, e, "assess")
            assert (
                e["assessments"][-1]["outcome"] == "differential"
                and e["assessments"][-1]["items"]
            )
            if args.staged_preview:
                operations = c.call("/installation/operations")
                installed = operations["appVersion"]
                edition = upgraded["runningContent"]
                assert re.fullmatch(r"sha256:[0-9a-f]{64}", edition)
                check = next(row for row in operations["checks"] if row["area"] == "Clinical review")
                assert check["state"] == "blocked" and edition in check["evidence"]
                same(e["assessments"][-1]["contentEdition"], edition, "Incorrect assessment content")
                same(e["runningContent"], edition, "New encounter and older export disagree about installed content")
                passed("Clinical review stayed blocked. Installed content matched the new assessment and older export without changing historical decisions")
                assert installed.endswith("+git." + revision), "Installed app differs from staged revision"
                same(e["assessments"][-1]["provider"]["appVersion"], installed, "Incorrect model software attribution")
                passed("Running app and compatibility model assessment both identified the exact staged revision")
            passed(
                "Report-first compatibility wire fixture, line provenance, corrected context, consent and idempotence"
            )
            token = c.call(path + "/access", "POST", {})["token"]
            handoff = read_brief(c.url[:-4], token)
            same(handoff["modelGuidance"], MODEL_GUIDANCE, "scoped handoff lost model guidance")
            assert handoff["reportFindings"][0][
                "locator"
            ] and "DO-NOT-DISCLOSE" not in json.dumps(handoff)
            bundle = c.call(path + "/fhir")
            subprocess.run(
                [
                    "docker",
                    "run",
                    "--rm",
                    "-i",
                    "--network",
                    "none",
                    "clinical-history:r4-validator",
                ],
                input=json.dumps(bundle).encode(),
                check=True,
            )
            artifact_dir = args.out.resolve().parent
            artifact_dir.mkdir(parents=True, exist_ok=True)
            synthetic_fhir = artifact_dir / "synthetic-fhir-r4.json"
            synthetic_fhir.write_text(
                json.dumps(bundle, ensure_ascii=False, indent=2) + "\n"
            )
            passed(
                "Independent local consumer and official R4 schema validated a synthetic report-bearing handoff"
            )
            if args.profile_validator:
                subprocess.run(
                    [
                        "docker",
                        "run",
                        "--rm",
                        "--network",
                        "none",
                        "-v",
                        f"{synthetic_fhir}:/work/brief.json:ro",
                        "clinical-history:r4-profiles",
                        "/work/brief.json",
                        "-version",
                        "4.0.1",
                        "-tx",
                        "n/a",
                        "-profile",
                        "http://hl7.org/fhir/StructureDefinition/Bundle",
                    ],
                    check=True,
                )
                passed(
                    "Official HL7 validator evaluated the R4 Bundle and declared profiles offline"
                )
            c.call(path + "/access", "DELETE", {})
            try:
                read_brief(c.url[:-4], token)
            except HTTPError as exc:
                assert exc.code == 401
            else:
                raise AssertionError("revoked token still works")
            row["value"] = "Negative"
            e = act(
                c, e, "review_report_row", documentId=d["id"], rowId=row["id"], row=row
            )
            stale = c.call(path + "/export")
            assert stale["outdatedAssessmentVersions"] and not stale.get(
                "currentAssessmentVersion"
            )
            passed(
                "Revoked consumer access denied and correction invalidated the assessed revision"
            )
            def render_fixture(format_flag):
                # Only the fixture generator needs a writable cache. Keep it in
                # this disposable app's bounded tmpfs, away from user content.
                return compose(
                    source,
                    "exec",
                    "-T",
                    "-e",
                    "XDG_CACHE_HOME=/tmp/healthctl-qa-fonts",
                    "app",
                    "pdftoppm",
                    "-r",
                    "144",
                    "-singlefile",
                    format_flag,
                    "-",
                    input=samples.digital(),
                    stdout=subprocess.PIPE,
                ).stdout

            png = render_fixture("-png")
            jpeg = render_fixture("-jpeg")
            originals = {}
            for filename, data, fragment in [
                ("digital.pdf", samples.digital(), "Leukocyte"),
                ("table.docx", samples.word(), "Synthetic marker"),
                ("scan.pdf", samples.scanned(jpeg, 1080, 1440), "Leukocyte"),
                ("photo.png", png, "Leukocyte"),
                ("photo.jpg", jpeg, "Leukocyte"),
            ]:
                e = file_request(c, e, filename, data)
                doc = e["documents"][-1]
                line = next(
                    x for x in doc["rows"] if fragment.lower() in x["original"].lower()
                )
                if filename == "table.docx":
                    assert (
                        line["value"] == "2.5"
                        and line["units"] == "mg/L"
                        and line["referenceRange"] == "1.0–3.0"
                    )
                if filename in ("scan.pdf", "photo.png", "photo.jpg"):
                    assert line["uncertain"] and "OCR" in line["locator"]
                url = path + "/documents/" + doc["id"] + "/original"
                same(c.browser.open(c.url + url).read(), data, "original changed")
                originals[url] = hashlib.sha256(data).hexdigest()
                if filename.endswith((".pdf", ".png", ".jpg")):
                    preview_url = path + "/documents/" + doc["id"] + "/page/1"
                    with c.browser.open(c.url + preview_url) as response:
                        assert response.headers.get_content_type() == "image/png"
                        assert response.read(8) == b"\x89PNG\r\n\x1a\n"
                    try:
                        Client("18441").browser.open(c.url + preview_url)
                    except HTTPError as exc:
                        assert exc.code == 401
                    else:
                        raise AssertionError("page preview missing owner authorization")
                passed("Upload, local extraction, locator and original " + filename)
            # Interrupt the isolated model service itself. The local safety
            # screen and authorized exports must not require that service.
            compose(source, "stop", "fixture")
            assert not compose(source, "ps", "-q", "--status", "running", "fixture", stdout=subprocess.PIPE).stdout.strip()
            urgent = file_request(
                c,
                e,
                "urgent.txt",
                b"Critical result: contact the issuing service. Patient ID: DO-NOT-DISCLOSE",
            )
            warning = next(w for w in urgent["warnings"] if w["active"])
            assert (
                warning["documentId"] == urgent["documents"][-1]["id"]
                and urgent["state"] == "interrupted_for_safety"
            )
            e = act(
                c, urgent, "authorize_report", documentId=d["id"], rowIds=[row["id"]]
            )
            review_failure = act(c, e, "review")
            same(review_failure["state"], "failed_recoverably", "Review unexpectedly completed with provider stopped")
            same(review_failure.get("failedTask"), "interview", "Unfinished review extraction not identified")
            assert warning in review_failure["warnings"]
            try:
                act(c, review_failure, "confirm")
            except HTTPError as refusal:
                assert refusal.code == 400
            else:
                raise AssertionError("Unfinished review was confirmed")
            assert warning["message"] in json.dumps(c.call(path + "/export"))
            passed("Review extraction failed closed without the fixture. Saved account and original warning exportable before confirmation")
            compose(source, "up", "-d", "--no-build", "--pull", "never", "--wait", "fixture")
            e = act(c, review_failure, "retry")
            same(e["state"], "history_review", "Deliberate extraction retry lost review")
            assert warning in e["warnings"]
            e = act(c, e, "confirm")
            compose(source, "stop", "fixture")
            assert not compose(source, "ps", "-q", "--status", "running", "fixture", stdout=subprocess.PIPE).stdout.strip()
            previous_topics = len(e.get("assessments") or [])
            approvals = len(e.get("assessmentAcknowledgments") or [])
            failed = act(c, e, "assess")
            same(failed["state"], "failed_recoverably", "Provider outage did not pause assessment")
            same(failed.get("failedTask"), "assessment", "Provider outage lost the task")
            same(len(failed.get("assessments") or []), previous_topics, "Outage manufactured an assessment")
            same(len(failed["assessmentAcknowledgments"]), approvals + 1, "Missing original acknowledgment")
            assert warning in failed["warnings"]
            for endpoint in ("export", "brief", "fhir"):
                projection = c.call(path + "/" + endpoint)
                assert warning["message"] in json.dumps(projection)
                if endpoint != "export":
                    assert "DO-NOT-DISCLOSE" not in json.dumps(projection)
            outage_token = c.call(path + "/access", "POST", {})["token"]
            scoped = json.dumps(read_brief(c.url[:-4], outage_token))
            assert warning["message"] in scoped and "DO-NOT-DISCLOSE" not in scoped
            passed("Stopped provider before urgent upload. No substitute assessment. Warning retained through review, failure, export, FHIR and scoped handoff")
            compose(source, "up", "-d", "--no-build", "--pull", "never", "--wait", "fixture")
            saved = c.call(path)
            same(saved["revision"], failed["revision"], "Restart silently changed the failed assessment")
            assert warning in saved["warnings"]
            try:
                c.call(path + "/actions", "POST", dict(action="retry", revision=saved["revision"], requestId=secrets.token_hex(12)))
            except HTTPError as refusal:
                assert refusal.code == 400
            else:
                raise AssertionError("Unacknowledged retry succeeded")
            e = act(c, saved, "retry")
            same(len(e["assessmentAcknowledgments"]), approvals + 2, "Missing fresh approval on retry")
            same(len(e["assessments"]), previous_topics + 1, "Unexpected result count after retry")
            assert warning in e["warnings"]
            assert e["assessments"][-1]["outcome"] == "differential"
            passed("Returning provider kept the revision unchanged. Unapproved retry refused. Fresh acknowledgment produced one assessment with the original warning")
            for endpoint in ("export", "brief", "fhir"):
                projection = c.call(path + "/" + endpoint)
                assert warning["message"] in json.dumps(projection)
                if endpoint == "fhir":
                    assert MODEL_GUIDANCE in projection["entry"][0]["resource"]["text"]["div"]
                else:
                    same(projection["modelGuidance"], MODEL_GUIDANCE, "urgent handoff lost model guidance")
                if endpoint != "export":
                    assert "DO-NOT-DISCLOSE" not in json.dumps(projection)
            pending_token = c.call(path + "/access", "POST", {})["token"]
            passed(
                "Printed critical flag interrupted questioning and remained in JSON, brief and FHIR alongside a deliberately requested differential"
            )
            passed("Model recommendation retained on the upgraded historical export, scoped read-only brief and all urgent handoff formats")
            e = act(
                c,
                e,
                "add_outcome",
                text="I brought the report to the appointment.",
                date="2026-10-12",
                source="patient_reported",
            )
            try:
                read_brief(c.url[:-4], pending_token)
            except HTTPError as exc:
                assert exc.code == 401
            else:
                raise AssertionError("revised brief still available on old grant")
            before = c.call(path + "/export")
            # Starting a local sign-in creates a durable host ID. Stop before
            # opening the provider URL. No external account or tokens are used.
            start = c.call("/chatgpt/start", "POST", {"enablePlan": False})
            assert start["authorizationUrl"].startswith("/api/chatgpt/launch/")
            def vault_rows(project):
                return compose(project, "exec", "-T", "db", "psql", "-U", "clinicalhistory",
                               "-d", "clinicalhistory", "-Atc", "SELECT count(*) FROM chatgpt_vault",
                               stdout=subprocess.PIPE).stdout.strip()
            assert vault_rows(source) == b"1"
            person = c.call("/profiles", "POST", {
                "label": "Fictional dependent", "carer": "Sample witness",
                "relationship": "guardian", "authorized": True,
            })
            profiles = c.call("/profiles")
            assert profiles["profiles"][0]["id"] == person["id"]
            c.call("/profiles/switch", "POST", person)
            journal = c.call("/diary", "POST", {
                "id": secrets.token_hex(16), "onset": "2025-01-13T07:05:00Z",
                "text": "Synthetic household recovery sentinel.",
            })
            c.call("/profiles/switch", "POST", {"id": 1})

            def check_profile(client):
                same(client.call("/profiles"), profiles, "encrypted profile changed")
                assert journal not in client.call("/diary")
                client.call("/profiles/switch", "POST", person)
                same(client.call("/diary"), [journal], "dependent diary changed")
                client.call("/profiles/switch", "POST", {"id": 1})

            # Switch this isolated upgraded copy into practice mode only after
            # the personal checks. Reuse the tested image and loopback fixture.
            env.update(CLINICAL_CLINIC_MODE="on", CLINICAL_CLINIC_NAME="Fictional practice",
                       CLINICAL_CLINIC_CONTACT="Fictional reception")
            compose(source, "up", "-d", "--no-build", "--pull", "never", "--wait", "app")
            check_return = withdrawn_return(c, c.call(path), d["id"], row["id"])
            clinic_id, clinic_revision, visit_receipt, check_assignment = pending_consultation(c, c.call(path), warning, person)
            previous_operator, removed_id, departed = operator(c, "outgoing")
            successor, successor_id, successor_login = operator(c, "successor")
            assert removed_id != successor_id
            operator_limits(previous_operator)
            operator_limits(successor)
            assert db("SELECT count(*) FROM consultation_briefs WHERE approved_at IS NOT NULL") == b"1"
            limit_url = "/installation/request-limit"
            def probe_limit(client):
                ops = client.call("/installation/operations")
                return next(w for w in ops["windows"] if w["task"] == "probe")
            # A fictional connection test must leave the saved destination
            # and encounter measures alone. Both steps use reservations.
            def connection_activity(client):
                snapshot = client.call("/installation/operations")
                setup = [row for row in snapshot["taskActivity"] if row["purpose"] == "connection"]
                assert sorted(r["task"] for r in setup) == ["interview", "probe"]
                assert all(r["operations"] == r["requests"] == 1 and not r["failures"] for r in setup)
                assert "fixture-ok" not in json.dumps(snapshot) and "http://fixture" not in json.dumps(snapshot)
                return setup

            settings_before = c.call("/settings")["provider"]
            prior_usage = c.call("/qualification")["usage"]
            outcome = c.call("/settings/test", "POST", {"provider": dict(kind="compatible",
                              model="fixture-ok", structured="auto", endpoint="http://fixture:8090/v1")})
            assert outcome["ok"] and outcome["clinicalProbe"]["passed"]
            assert c.call("/settings")["provider"] == settings_before
            assert c.call("/qualification")["usage"] == prior_usage
            connection_before = connection_activity(c)
            before_limit = probe_limit(c)
            assert before_limit["limit"] is None
            c.call(limit_url, "PUT", dict(task="probe", limit=0, revision=before_limit["revision"], confirm=True))
            assert probe_limit(c)["limit"] == 0
            with tempfile.TemporaryFile() as backup:
                compose(source, "--profile", "backups", "up", "-d", "backup")
                for _ in range(50):
                    log = compose(
                        source, "logs", "backup", stdout=subprocess.PIPE
                    ).stdout
                    if b"Backup completed" in log:
                        break
                    time.sleep(0.3)
                else:
                    raise AssertionError("scheduler did not complete first backup")
                compose(source, "--profile", "backups", "stop", "backup")
                # Backups are kept by age: an archive goes only when it is past
                # the newest CLINICAL_BACKUP_KEEP and older than
                # CLINICAL_BACKUP_KEEP_DAYS. Age the first archive past the limit.
                aged = time.strftime("%Y%m%d%H%M", time.gmtime(time.time() - 3 * 86400))
                compose(source, "run", "--rm", "--no-deps", "-T", "--entrypoint", "sh", "backup", "-c",
                        "touch -t " + aged + " /var/lib/postgresql/data/clinical-*.dump")
                compose(source, "run", "--rm", "--no-deps", "-T", "backup", "once")
                count = compose(
                    source,
                    "run",
                    "--rm",
                    "--no-deps",
                    "-T",
                    "--entrypoint",
                    "sh",
                    "backup",
                    "-c",
                    "ls -1 /var/lib/postgresql/data/clinical-*.dump | wc -l",
                    stdout=subprocess.PIPE,
                ).stdout
                assert int(count) == 1
                passed(
                    "Scheduled worker created a restorable archive; the next backup removed an archive past the configured count and age"
                )
                compose(
                    source,
                    "run",
                    "--rm",
                    "--no-deps",
                    "-T",
                    "--entrypoint",
                    "sh",
                    "backup",
                    "-c",
                    "cat /var/lib/postgresql/data/clinical-*.dump",
                    stdout=backup,
                )
                # Rehearse a departure recorded *after* the snapshot.
                offboard = "/clinic/accounts/" + str(removed_id)
                c.call(offboard, "DELETE")
                assert not previous_operator.call("/session")["authenticated"]
                operator_limits(successor)
                backup.seek(0)
                compose(dest, "up", "-d", "--wait", "db")
                compose(
                    dest,
                    "exec",
                    "-T",
                    "db",
                    "pg_restore",
                    "-U",
                    "clinicalhistory",
                    "-d",
                    "clinicalhistory",
                    "--single-transaction",
                    "--exit-on-error",
                    "--no-owner",
                    "--no-acl",
                    stdin=backup,
                )
            # Inspect before the first boot, which separately revokes sessions.
            def restored_count(table, where="true"):
                return compose(dest, "exec", "-T", "db", "psql", "-U", "clinicalhistory", "-d",
                               "clinicalhistory", "-Atc", "SELECT count(*) FROM " + table + " WHERE " + where,
                               stdout=subprocess.PIPE).stdout.strip()
            assert restored_count("sessions") == restored_count("consultation_briefs") == b"0"
            assert restored_count("visit_answer_checks") == b"0"
            assert restored_count("audit_events", "event='answer_check_requested'") == b"1"
            passed("A pending answer review was omitted from the backup and its fixed audit event survived")
            assert restored_count("audit_events", "event='access consultation_history consultation-history/1 approved'") == b"2"
            assert restored_count("visits", "encounter_id IS NOT NULL") == b"1"
            env.update(
                CLINICAL_LOCALE="en-IN",
                CLINICAL_UNITS="metric",
                CLINICAL_EMERGENCY_CONTACT="Fictional district emergency desk: call 112",
            )
            start_candidate(dest)
            other = Client("18442")
            other.call("/login", "POST", owner)
            # Restore mode must deny access even though the snapshot still
            # contains the predecessor. Replay the external removal ledger.
            assert other.call("/session")["restoreReview"]
            assert any(a["id"] == removed_id for a in other.call("/clinic/accounts")["accounts"])
            def previous_denied():
                try:
                    Client("18442").call("/login", "POST", departed)
                except HTTPError as refused:
                    assert refused.code == 401
                else:
                    raise AssertionError("Former operator granted access after restore")
            previous_denied()
            other.call(offboard, "DELETE")
            reconcile(other, owner)
            previous_denied()
            budget = probe_limit(other)
            assert budget["limit"] == 0 and budget["review"]
            assert probe_limit(other)["reserved"] == before_limit["reserved"]
            other.call(limit_url, "PUT", dict(task="probe", limit=0, revision=budget["revision"], confirm=True))
            assert not probe_limit(other)["review"] and probe_limit(other)["limit"] == 0
            passed("Restored model limit required explicit review and retained the pause after confirmation")
            restored_operator = Client("18442")
            assert restored_operator.call("/login", "POST", successor_login)["role"] == "operator"
            operator_limits(restored_operator)
            passed("Separate operators tested before departure. Removal ended the old session. Restore review blocked the predecessor until offboarding was replayed. Successor retained only authorized scope")
            assert vault_rows(dest) == b"0"
            assert other.call("/chatgpt") == {"availableHere": True, "accounts": []}
            check_profile(other)
            check_return(other)
            assert restored_count("visits", "link_digest IS NOT NULL") == b"0"
            assert restored_count("model_operations", "purpose='connection' AND encounter_id IS NULL") == b"2"
            assert connection_activity(other) == connection_before
            passed("Connection checks survived restore separately from encounter usage without changing the selected destination")
            check_assignment(other)
            passed("Restored visit preserved both assignments and refused a stale pre-backup form")
            visit_receipt(other)
            assert restored_count("visit_receipts", "visit_id IS NOT NULL") == b"1"
            assert restored_count("visits") == b"1"
            assert restored_count("visits", "link_digest IS NOT NULL") == b"0"
            passed("Front desk receipt survived restore without duplicating the visit or reissuing the revoked credential")
            assert restored_count("encounters", "id=(SELECT encounter_id FROM visits) AND revision=" + str(int(clinic_revision))) == b"1"
            assert all(row["id"] != clinic_id for row in other.call("/encounters")["encounters"])
            passed("Approved consultation and session data excluded before startup. Audit event and separate clinic revision retained. Link revoked on restore")
            passed("A populated host-local ChatGPT vault was excluded from the scheduler backup and restored app")
            region = other.call("/region")
            assert region["locale"] == "en-IN" and region["units"] == "metric"
            after = other.call(path + "/export")
            for report in (before, after):
                report.pop("exportedAt")
            # Every export records the regional settings in effect. The
            # restored installation deliberately uses different ones.
            restored_settings = after.pop("installation")
            before.pop("installation")
            same(
                {k: restored_settings.get(k) for k in ("locale", "units", "emergencyContact")},
                {"locale": "en-IN", "units": "metric", "emergencyContact": "Fictional district emergency desk: call 112"},
                "the restored export does not record the settings in effect",
            )
            same(before, after, "restore altered encounter")
            for url, h in originals.items():
                same(
                    hashlib.sha256(
                        other.browser.open(other.url + url).read()
                    ).hexdigest(),
                    h,
                    "restored original differs",
                )
            passed(
                "Scheduler backup restored full report, follow-up, all binary originals and alternate regional settings"
            )
            if args.study_pair:
                subprocess.run([
                    "docker", "run", "--rm", "-i", "--network", "container:" + dest + "-app-1",
                    "--shm-size=512m", "-v", f"{ROOT / 'tests/print-study.cjs'}:/ui/print-study.cjs:ro",
                    browser_image, "node", "/ui/print-study.cjs",
                ], input=json.dumps({"owner": owner, "concern": e["concern"],
                                     "warning": warning["message"], "restored": True}).encode(), check=True)
                passed("Desktop and mobile Chromium reopened the restored urgent encounter from the journal and read its warning in the report")
            # The dedicated database for this test uses the same saved config before rotation.
            env["CLINICAL_PORT"] = "18442"
            def restored_image(field):
                cid = compose(dest, "ps", "-q", "app", stdout=subprocess.PIPE).stdout.decode().strip()
                return subprocess.check_output(["docker", "inspect", "--format", field, cid], text=True).strip()

            runtime_id = restored_image("{{.Image}}")
            runtime_tag = restored_image("{{.Config.Image}}")
            if candidate:
                same(runtime_id, identity, "Restore image changed before maintenance")
                same(runtime_tag, args.staged_preview, "Restore tag changed before maintenance")
            maintenance = maintenance_environment(env, workspace, config, dest, runtime_tag)

            def check_maintenance(phase):
                same(restored_image("{{.Image}}"), runtime_id, "Maintenance changed application image")
                passed("Exact restored image retained through " + phase)
            subprocess.run(
                [
                    sys.executable,
                    str(ROOT / "scripts/maintenance.py"),
                    "rotate-key",
                    "--env-file",
                    str(config),
                    "--project",
                    dest,
                ],
                cwd=ROOT,
                env=maintenance,
                check=True,
            )
            check_maintenance("key rotation")
            other.call("/session")
            same(
                other.call(vpath + "/export")["assessments"][0],
                archived,
                "rotated historical estimate changed",
            )
            for url, h in originals.items():
                same(
                    hashlib.sha256(
                        other.browser.open(other.url + url).read()
                    ).hexdigest(),
                    h,
                    "rotated original differs",
                )
            password = secrets.token_urlsafe(24)
            subprocess.run(
                [
                    sys.executable,
                    str(ROOT / "scripts/maintenance.py"),
                    "recover-owner",
                    "--env-file",
                    str(config),
                    "--project",
                    dest,
                    "--password-stdin",
                ],
                cwd=ROOT,
                env=maintenance,
                check=True,
                input=password.encode(),
            )
            check_maintenance("owner recovery")
            assert not other.call("/session")["authenticated"]
            assert not restored_operator.call("/session")["authenticated"]
            other.call("/login", "POST", dict(owner, password=password))
            check_profile(other)
            check_return(other)
            passed("One reviewed row carried forward once, withdrawn on the return only. Original, attribution, revision and stale refusal survived backup, rotation and owner recovery")
            passed("Separate encrypted household, authority and diary survived restore, key rotation and owner recovery")
            assert other.call(path + "/export")["outcomes"]
            passed(
                "Offline key rotation and owner recovery retained history and invalidated existing login sessions"
            )
            # No owner access, even to the original source bytes, after explicit deletion.
            c.call(path, "DELETE", {"revision": c.call(path)["revision"]})
            for url in [path + "/export", *originals]:
                try:
                    c.browser.open(c.url + url)
                except HTTPError as exc:
                    assert exc.code == 404
                else:
                    raise AssertionError("deleted encounter still available")
            passed("Owner deletion cascaded to document originals and report exports")
            args.out.parent.mkdir(parents=True, exist_ok=True)
            args.out.write_text(
                json.dumps(
                    {"synthetic": True, "passed": results, "baselineImage": args.baseline_image, **candidate, **({"v1Image": args.baseline_image} if args.baseline_image == "clinical-history:verification-v1" else {})},
                    indent=2,
                )
                + "\n"
            )
        finally:
            for project in (dest, source, rollback):
                compose(
                    project,
                    "--profile",
                    "backups",
                    "down",
                    "--volumes",
                    "--remove-orphans",
                )


if __name__ == "__main__":
    main()
