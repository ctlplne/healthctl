"""Exercise an encrypted pg_dump/pg_restore round trip using two disposable installations."""
import base64
import http.cookiejar
import json
import os
import secrets
import subprocess
import tempfile
from pathlib import Path
from urllib.error import HTTPError
from urllib.request import build_opener, HTTPCookieProcessor, Request

root = Path(__file__).resolve().parents[1]
run_id = secrets.token_hex(5)
# Match the other verification runners. Only pass Docker's host settings.
# No .env, Compose overrides, shared providers or existing clinic configuration.
env = {k: os.environ[k] for k in ("PATH", "HOME", "DOCKER_HOST", "DOCKER_CONTEXT",
                                 "TMPDIR", "DOCKER_CONFIG") if k in os.environ}
env.update(CLINICAL_DATA_KEY=base64.b64encode(secrets.token_bytes(32)).decode(),
           POSTGRES_PASSWORD=secrets.token_hex(32), CLINICAL_SECURE_COOKIE="false",
           CLINICAL_PUBLIC_ORIGIN="", OPENAI_API_KEY="", ANTHROPIC_API_KEY="",
           BYOM_API_KEY="", CLINICAL_ALLOWED_ENDPOINTS="")
source = ("clinical-history-restore-src-" + run_id, "18439")
restored = ("clinical-history-restore-dst-" + run_id, "18440")
owner = {"username": "restore-test-owner", "password": secrets.token_urlsafe(24)}
demo = {"kind": "demo", "model": "synthetic", "structured": "auto", "endpoint": ""}

def compose(project, *args, **kwargs):
    name, port = project
    mode = os.environ.get("HEALTHCTL_MODEL_FREE")
    if mode not in ("0", "1"):
        raise SystemExit("Set HEALTHCTL_MODEL_FREE=1 for the model-free restore drill.")
    base = ["docker", "compose", "--env-file", os.devnull, "-p", name, "-f", "compose.yaml"]
    if mode == "1":
        base.extend(["-f", "compose.synthetic.yaml"])
    return subprocess.run([*base, *args], cwd=root, env=dict(env, CLINICAL_PORT=port), check=True, **kwargs)


def check_target(project):
    # Do not print the rendered configuration. It contains the disposable keys.
    output = compose(project, "config", "--format", "json", stdout=subprocess.PIPE)
    service = json.loads(output.stdout)["services"]["app"]
    expected = "core" if os.environ["HEALTHCTL_MODEL_FREE"] == "1" else None
    if service["build"].get("target") != expected or service.get("image"):
        raise RuntimeError("Unexpected application build configuration for restore")

class Client:
    def __init__(self, port):
        self.url = "http://127.0.0.1:" + port + "/api"
        self.jar = http.cookiejar.CookieJar()
        self.browser = build_opener(HTTPCookieProcessor(self.jar))
        self.csrf = ""
        self.password = ""

    def call(self, path, method="GET", body=None, reauth=True):
        payload = json.dumps(body).encode() if body is not None else None
        request = Request(self.url + path, method=method, data=payload,
                          headers={"Content-Type": "application/json", "X-CSRF-Token": self.csrf})
        try:
            with self.browser.open(request, timeout=20) as response:
                value = json.load(response)
        except HTTPError as refused:
            # Like the app, enter the password again when a download, sharing
            # or deletion needs a recent sign-in, then retry once.
            if refused.code != 403 or not reauth or not self.password:
                raise
            if not json.loads(refused.read() or b"{}").get("reauth"):
                raise
            self.call("/reauth", "POST", {"password": self.password}, reauth=False)
            return self.call(path, method, body, reauth=False)
        if path in ("/setup", "/login") and body and body.get("password"):
            self.password = body["password"]
        if "csrf" in value:
            self.csrf = value["csrf"]
        return value

def reconcile(client, credentials):
    assert client.call("/session")["restoreReview"]
    assert client.call("/installation/reconciled","POST", dict(deletions=True,accounts=True,retention=True))["ok"]
    assert not client.call("/session")["authenticated"]
    assert not client.call("/login","POST",credentials)["restoreReview"]


def verify():
    check_target(source)
    check_target(restored)
    compose(source, "up", "-d", "--build", "--wait")
    client = Client(source[1])
    state = client.call("/setup", "POST", owner)
    client.call("/settings", "PUT", {"provider": demo})
    encounter = client.call("/encounters", "POST", {
        "age": 35, "concern": "My nose is runny and I keep sneezing.", "requestId": secrets.token_hex(12),
        "pregnancyRelated": False, "urgentNow": False, "noticeVersion": state["noticeVersion"],
        "disclosedProvider": demo})
    path = "/encounters/" + encounter["id"]
    for action, text in [("answer", "Yesterday"), ("answer", "After being outdoors"),
                         ("review", ""), ("confirm", ""), ("assess", "")]:
        acknowledgment = {"assessmentAcknowledged": True, "assessmentNoticeVersion": state["assessmentNotice"]["version"]} if action == "assess" else {}
        encounter = client.call(path + "/actions", "POST", {**acknowledgment, "action": action, "text": text,
                                "revision": encounter["revision"], "requestId": secrets.token_hex(12)})
    before = client.call(path + "/export")
    assert before["assessments"][-1]["items"]
    with tempfile.TemporaryFile() as backup:
        compose(source, "exec", "-T", "db", "pg_dump", "-U", "clinicalhistory", "-d", "clinicalhistory",
                "-Fc", "--no-owner", "--no-acl", "--exclude-table-data=public.sessions", "--exclude-table-data=public.installation_access", "--exclude-table-data=public.org_login_attempts", "--exclude-table-data=public.brief_access", "--exclude-table-data=public.consultation_briefs", "--exclude-table-data=public.visit_answer_checks", "--exclude-table-data=public.chatgpt_vault", stdout=backup)
        backup.seek(0)
        compose(restored, "up", "-d", "--wait", "db")
        compose(restored, "exec", "-T", "db", "pg_restore", "-U", "clinicalhistory", "-d", "clinicalhistory",
                "--exit-on-error", "--single-transaction", "--no-owner", "--no-acl", stdin=backup)
    compose(restored, "up", "-d", "--build", "--wait")
    other = Client(restored[1])
    other.jar = client.jar
    other.browser = build_opener(HTTPCookieProcessor(other.jar))
    state = other.call("/session")
    assert not state["setupRequired"] and not state["authenticated"]
    other.call("/login", "POST", owner)
    reconcile(other, owner)
    after = other.call(path + "/export")
    for record in (before, after):
        del record["exportedAt"]
    assert before == after
    print("Restored the complete encrypted synthetic report. Previous sessions were excluded.", flush=True)

if __name__ == "__main__":
    if not __debug__:
        raise SystemExit("Run the verification with assertions enabled.")
    if os.environ.get("HEALTHCTL_MODEL_FREE") not in ("0", "1"):
        raise SystemExit("Set HEALTHCTL_MODEL_FREE=1 for the model-free restore drill.")
    try:
        verify()
    finally:
        # Both project names are fresh random names generated for this invocation.
        try:
            compose(source, "down", "--volumes")
        finally:
            compose(restored, "down", "--volumes")
