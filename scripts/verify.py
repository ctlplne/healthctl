"""Rebuild and test the local QA project, isolated from the personal installation."""
import argparse
import base64
import json
import re
import os
from pathlib import Path
import secrets
import subprocess

root = Path(__file__).resolve().parents[1]
parser = argparse.ArgumentParser()
FOCUSED = {
    "carer": "Owner setup and synthetic encounter|A relative answering|Household profile requires|Clinic mode: the front desk",
    "operations": "Owner setup and synthetic encounter|Daily model limit|Fictional clinic on a throttled phone|Clinic mode: delegated roles",
    "registration": "Owner setup and synthetic encounter|Front desk recovers",
    "desk": "Owner setup and synthetic encounter|Front desk recovers|Fictional clinic on a throttled phone|Clinic mode:",
    "sources": "Owner setup and synthetic encounter|Fictional clinic on a throttled phone|Local evidence lookup|Staged literature",
    "documents": "Owner setup and synthetic encounter|Fictional clinic on a throttled phone",
    "language": "Owner setup and synthetic encounter|A mixed-language diary|Closing all sessions|Emergency guidance precedes|A lost episode receipt|Diary search stays|Earlier diary notices|A user records an episode|An unavailable local speech engine",
    "privacy": "Owner setup and synthetic encounter|Preview removes planted identifiers locally|Household profile requires",
    "reader": "Owner setup and synthetic encounter",
    "exports": "Urgent screen interrupts|Unfinished reports remain",
    "resume": "Continuous personal visit|Links, Back and reload|Compatible endpoint rejection",
    "connection": "Throttled connection retains|Links, Back and reload|A failed assessment needs",
    "scope": "Owner setup and synthetic encounter|Outside-scope history|Daily model limit pauses",
    "limits": "Daily model limit|Clinic mode: delegated roles",
    "handoff": "Clinic mode: the front desk",
    "journey": "Continuous personal visit|Report-first visit",
    "protection": "Owner setup and synthetic encounter|Backup status recovers|Daily model limit",
    "warnings": "Owner setup and synthetic encounter|Report-first visit|Emergency guidance precedes|Urgent screen interrupts",
    "rehearsal": "Fictional clinic on a throttled phone|Household profile requires|Medicine choices stay|Local evidence lookup|Staged literature|Owner setup and synthetic encounter|Clinic mode:",
}
parser.add_argument("suite", nargs="?", choices=("all", "backend", "browser", *FOCUSED), default="all")
parser.add_argument("--preview", type=Path, help="Exercise an already loaded model-free Linux archive")
parser.add_argument("--manifest-sha256", help="Trusted preview manifest hash from the build inventory")
options = parser.parse_args()
suite = options.suite
# QA never reads the personal installation's .env or credential files.
project = "healthctl-test-" + secrets.token_hex(6)
if suite != "backend" and os.environ.get("HEALTHCTL_MODEL_FREE") not in ("0", "1"):
    parser.error("Set HEALTHCTL_MODEL_FREE=1 for development. The full speech build requires separate approval.")
model_free = os.environ.get("HEALTHCTL_MODEL_FREE") == "1"
preview = None
if options.preview is not None or options.manifest_sha256 is not None:
    if (not options.preview or not re.fullmatch("[0-9a-f]{64}", options.manifest_sha256 or "")
            or not model_free or suite in ("backend", "all")):
        parser.error("Choose browser or a focused suite, HEALTHCTL_MODEL_FREE=1, --preview and --manifest-sha256")
    if __package__:
        from . import preview_bundle
    else:
        import preview_bundle
    preview = preview_bundle.verify(options.preview, options.manifest_sha256)
    if preview_bundle.check_image(preview["image"], preview["revision"]) != preview["imageID"]:
        raise RuntimeError("The staged image differs from the verified archive")
    print("Archive", preview["revision"], preview["imageID"], "test checkout", preview_bundle.current(), flush=True)
results = root / "build" / ("v1/test-results" if model_free else "test-results")
if suite in FOCUSED or preview:
    # Playwright empties its output directory at launch. A suite name
    # can also be an input directory (notably the native OCR reader).
    # Keep even simultaneous runs of the same selection disjoint.
    results = root / "build/v1/qa-results" / suite / project
env = {k: os.environ[k] for k in ("PATH","HOME","DOCKER_HOST","DOCKER_CONTEXT","TMPDIR","DOCKER_CONFIG") if k in os.environ}
env.update(CLINICAL_PORT=os.environ.get("CLINICAL_QA_PORT", "18437"),
           CLINICAL_DATA_KEY=base64.b64encode(secrets.token_bytes(32)).decode(),
           POSTGRES_PASSWORD=secrets.token_urlsafe(32),
           CLINICAL_E2E_PASSWORD=secrets.token_urlsafe(24),
           CLINICAL_QA_RESULTS=str(results),
           CLINICAL_QA_TARGET="core" if model_free else "application",
           CLINICAL_E2E_SPEECH_FIXTURE="1" if model_free else "",
           CLINICAL_EHR_NAME="Fictional QA hospital", CLINICAL_EHR_FHIR_BASE="http://127.0.0.1:8091/r4",
           CLINICAL_EHR_AUTHORIZE_URL="http://localhost:8091/authorize", CLINICAL_EHR_TOKEN_URL="http://127.0.0.1:8091/token",
           CLINICAL_EHR_CLIENT_ID="local-qa", CLINICAL_EHR_REDIRECT_URI="http://127.0.0.1:8080/ehr/callback",
           CLINICAL_EHR_AUTH_ISSUER="",
           # The QA installation runs with clinic mode on so its screens are tested.
           CLINICAL_CLINIC_MODE="on")
base = ["docker", "compose", "--env-file", os.devnull, "-p", project, "-f", "compose.yaml", "-f", "compose.verify.yaml"]

if preview:
    env["CLINICAL_QA_IMAGE"] = preview["image"]
    base.extend(["-f", "compose.verify-preview.yaml"])
    # Never print the generated Compose configuration. It contains test secrets.
    config = json.loads(subprocess.check_output(
        [*base, "config", "--format", "json"], cwd=root, env=env))
    service = config["services"]["app"]
    if (service.get("image") != preview["image"] or service.get("build") is not None
            or service.get("pull_policy") != "never"):
        raise RuntimeError("QA requires the pinned archive with build and pull disabled")

def running_preview():
    cid = subprocess.check_output([*base, "ps", "-q", "app"], cwd=root, env=env, text=True).strip()
    if not re.fullmatch("[0-9a-f]{64}", cid):
        raise RuntimeError("Expected one running preview container")
    actual = subprocess.check_output(["docker", "inspect", "--format", "{{.Image}}", cid],
                                     cwd=root, env=env, text=True).strip()
    if actual != preview["imageID"]:
        raise RuntimeError("Running preview differs from the verified archive")
    return cid

def run(*args):
    subprocess.run([*base, *args], cwd=root, env=env, check=True)

def cleanup():
    # The EHR fixture belongs to the optional verify profile. Without
    # explicitly enabling it, "down" can leave its process running.
    run("--profile", "verify", "down", "-v", "--remove-orphans")
    remaining = subprocess.check_output(["docker", "ps", "-aq", "--filter",
        "label=com.docker.compose.project=" + project], cwd=root, env=env, text=True)
    if remaining.strip():
        raise RuntimeError("Verification containers remain for " + project)

def check_printed_reports():
    guidance = (root / "internal/clinical/model-guidance.txt").read_text().strip()
    filenames = (
        "synthetic-report.pdf", "synthetic-urgent-report.pdf", "synthetic-nasal-clinician-brief.pdf",
        "synthetic-clinician-brief.pdf", "synthetic-provenance-appendix.pdf",
        "synthetic-corrected-urgent-brief.pdf", "earlier-diary-brief.pdf",
    )
    total_pages = 0
    total_reports = 0
    for filename in filenames:
        viewports = ("desktop",) if filename == "synthetic-nasal-clinician-brief.pdf" else ("desktop", "mobile")
        for viewport in viewports:
            matches = list(results.glob(f"*-{viewport}/{filename}"))
            if len(matches) != 1:
                raise RuntimeError(f"Expected one {viewport} {filename}, found {len(matches)}")
            data = subprocess.run(
                [*base, "exec", "-T", "app", "pdftotext", "-layout", "-", "-"],
                cwd=root, env=env, input=matches[0].read_bytes(), capture_output=True, check=True,
            ).stdout.decode()
            pages = [" ".join(page.split()) for page in data.rstrip("\f\n").split("\f")]
            for index, page in enumerate(pages, 1):
                if "ctlplne studio" not in page or "beta" not in page.lower():
                    raise RuntimeError(f"{viewport} {filename} page {index} is missing the preview attribution")
                if "Verify findings with a qualified healthcare professional" not in page:
                    raise RuntimeError(f"{viewport} {filename} page {index} is missing the clinician-verification reminder")
                if guidance not in page:
                    raise RuntimeError(f"{viewport} {filename} page {index} is missing the model recommendation")
            if filename.endswith("-brief.pdf") and len(pages) != 1:
                raise RuntimeError(f"{viewport} {filename} has {len(pages)} pages")
            if filename == "earlier-diary-brief.pdf":
                if "Earlier diary notice" not in pages[0] or "Seek local emergency care immediately." not in pages[0]:
                    raise RuntimeError(f"{viewport} {filename} is missing the original dated warning")
                if "active urgent warning" in pages[0].lower() or "since corrected" in pages[0].lower():
                    raise RuntimeError(f"{viewport} {filename} mislabels the earlier warning")
            if "urgent" in filename and not any("active warning" in p.lower() or "active urgent warning" in p.lower() for p in pages):
                raise RuntimeError(f"{viewport} {filename} is missing its urgent warning")
            total_pages += len(pages)
            total_reports += 1
    print(f"Verified model guidance on all {total_pages} pages across {total_reports} PDFs, plus urgent warnings and one-page briefs.")

try:
    if suite in ("all", "backend"):
        run("run", "--build", "--rm", "backend-tests")
    if suite != "backend":
        results.mkdir(parents=True, exist_ok=suite not in FOCUSED and preview is None)
        if suite in FOCUSED or preview:
            print("Browser results:", results.relative_to(root), flush=True)
        if preview:
            run("build", "fixture", "ehr-fixture")
            run("up", "-d", "--wait", "--no-build", "--pull", "never", "app", "fixture", "ehr-fixture")
            installed = running_preview()
        else:
            run("up", "-d", "--wait", "--build", "app", "fixture", "ehr-fixture")
        # The portal and browser share the live app network namespace. Recreating the
        # healthy app here would leave the portal listening in the old namespace.
        run("build", "browser-tests")
        if suite in FOCUSED:
            repeat = ["--repeat-each", "3"] if suite in ("resume", "exports") else []
            run("run", "--rm", "--no-deps", "browser-tests",
                "npm", "run", "test:e2e", "--", *repeat, "--grep", FOCUSED[suite])
        else:
            run("run", "--rm", "--no-deps", "browser-tests")
            check_printed_reports()
        if suite == "reader" or os.environ.get("HEALTHCTL_ORCA") == "1":
            app = subprocess.check_output([*base, "ps", "-q", "app"], cwd=root, env=env, text=True).strip()
            # An older local image may still contain an earlier reader test.
            # Always exercise this checkout, exposing only its reader test files.
            reader_files = []
            for name in ("orca-session.sh", "orca-smoke.mjs", "orca-key.py"):
                source = root / "web/e2e" / name
                reader_files.extend(["--mount", f"type=bind,src={source},dst=/ui/{name},readonly"])
            subprocess.run(["docker", "run", "--rm", "-i", "--network", "container:" + app,
                            *reader_files, "--shm-size=512m", "healthctl-1-qa:orca" if model_free else "healthctl-orca"], cwd=root, env=env,
                           input=env["CLINICAL_E2E_PASSWORD"].encode(), check=True)
        if preview:
            if running_preview() != installed:
                raise RuntimeError("The preview container was replaced during verification")
            print("Verified installed preview before and after", suite, preview["imageID"], flush=True)
finally:
    cleanup()
