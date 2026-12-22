"""Exercise the two real export functions and independent controls offline."""
import argparse
from collections import Counter
from hashlib import sha256
import json
import os
from pathlib import Path
import subprocess
import tarfile
from tempfile import TemporaryDirectory

ROOT = Path(__file__).resolve().parents[1]
BASE = "https://nrces.in/ndhm/fhir/r4/StructureDefinition/"
JAR = "2686590539f0b3ba7683149b25d78249f6886c04e2c326e884c5049d8947df89"
PACKAGES = {
    "hl7.terminology.r4-6.0.2.tgz": "8e59fc4e707c6924b6bdc7cf4fa9bc4b05dadb23892cf70eb2cd612158819881",
    "hl7.fhir.uv.extensions.r4-5.1.0.tgz": "f96eec24d8ad2c043cf295acdfab46b01e0e1fcc568740aab3fd1acee4cb0456",
    "package.tgz": "41fa99955adbd1983a235d7c7136b30f423ce34ff541d86b354d95b7704527d4",
}
CASES = {
    "abdm-sample.json": ("OPConsultRecord", "371530004"),
    "health-document.json": ("HealthDocumentRecord", "419891008"),
    "abdm-report.json": ("OPConsultRecord", "371530004"),
    "abdm-carer.json": ("OPConsultRecord", "371530004"),
}
FILE = "http://hl7.org/fhir/StructureDefinition/operationoutcome-file"
VERSION = "http://hl7.org/fhir/tools/StructureDefinition/validator-version"
MISSING = ("structure", f"Bundle.meta.versionId: minimum required = 1, but only found 0 (from {BASE}DocumentBundle|6.5.0)")
IDENTIFIER = ("business-rule", "Reference to draft CodeSystem https://nrces.in/ndhm/fhir/r4/CodeSystem/"
              "ndhm-identifier-type-code|6.5.0 from active ValueSet http://hl7.org/fhir/ValueSet/identifier-type|4.0.1")
SECTION = ("informational", f"This element does not match any known slice defined in the profile {BASE}OPConsultRecord|6.5.0 "
           "(this may not be a problem, but you should check that it's not intended to match a slice)")
MEDIA = ("code-invalid", "The value provided ('application/pdf') could not be validated in the absence of a terminology server")


def stage(source, target):
    # Never mount the caller's directory. Only copy the pinned bytes we read.
    for name, expected in PACKAGES.items():
        path = source / name
        if path.is_symlink() or not path.is_file() or path.stat().st_size > 16 * 1024 * 1024:
            raise ValueError("Missing or unexpected profile package " + name)
        data = path.read_bytes()
        if sha256(data).hexdigest() != expected:
            raise ValueError("Package digest mismatch for " + name)
        (target / name).write_bytes(data)


def verify_terms(package):
    # Use only the previously pinned bytes. Read the two standard displays
    # without extracting package members onto the host filesystem.
    with tarfile.open(package, "r:gz") as archive:
        terms = json.load(archive.extractfile("package/CodeSystem-v2-0203.json"))
    expected = {key: terms[key] for key in ("url", "version", "copyright")}
    expected["display"] = {item["code"]: item["display"] for item in terms["concept"]
                           if item["code"] in ("PI", "MR")}
    if expected != json.loads((ROOT / "internal/interchange/hl7-v2-0203.json").read_bytes()):
        raise ValueError("HL7 identifier terminology differs from the pinned release")


def controls(inputs):
    expected = {}
    for file, (profile, code) in CASES.items():
        original = (inputs / file).read_bytes()
        sample = json.loads(original)
        composition = sample["entry"][0]["resource"]
        if (sample["meta"]["profile"] != [BASE + "DocumentBundle"]
                or composition["meta"]["profile"] != [BASE + profile]
                or composition["type"]["coding"][0]["code"] != code):
            raise ValueError("Unexpected profile or type in " + file)
        allowed = [] if file == "abdm-report.json" else [IDENTIFIER]
        allowed.extend([SECTION, SECTION] if profile == "OPConsultRecord" else [MEDIA])
        if file == "abdm-carer.json":
            # This specific sample also carries the reporter and the question.
            # The Go fixture test checks all four section titles.
            allowed.extend([SECTION, SECTION])
        expected[file] = ([], allowed)
        del sample["meta"]["versionId"]
        (inputs / ("revision-" + file)).write_text(json.dumps(sample))
        expected["revision-" + file] = ([MISSING], allowed)
        sample = json.loads(original)
        sample["entry"][0]["resource"]["type"]["coding"][0]["code"] = "0"
        (inputs / ("type-" + file)).write_text(json.dumps(sample))
        wrong_type = ("value", f"Value is '0' but is fixed to '{code}' in the profile "
                      f"{BASE}{profile}|6.5.0#Composition.type.coding.code")
        expected["type-" + file] = ([wrong_type], allowed)
    return expected


def evaluate(outcomes, expected):
    # In multi-file mode the CLI can exit zero even for invalid documents.
    if outcomes["resourceType"] != "Bundle" or outcomes["type"] != "collection":
        raise ValueError("Expected a collection of validation outcomes")
    pending = {"/input/" + name: checks for name, checks in expected.items()}
    for entry in outcomes["entry"]:
        item = entry["resource"]
        paths = [e["valueString"] for e in item["extension"] if e["url"] == FILE]
        versions = [e["valueString"] for e in item["extension"] if e["url"] == VERSION]
        if (item["resourceType"] != "OperationOutcome" or len(paths) != 1 or paths[0] not in pending
                or len(versions) != 1 or not versions[0].startswith("FHIR Validation tool Version 7.0.6 ")):
            raise ValueError("Duplicate, unknown or unversioned result")
        path = paths[0]
        errors, notes = pending.pop(path)
        observed = Counter((issue["severity"], issue["code"], issue["details"]["text"]) for issue in item["issue"])
        wanted = Counter(("error", *error) for error in errors)
        wanted.update(("information", *note) for note in notes)
        if observed != wanted:
            raise ValueError(f"{path} unexpected issues {observed - wanted}, missing {wanted - observed}")
    if pending:
        raise ValueError("Missing validation results for " + ", ".join(pending))


def verify(packages, image):
    work = ROOT / "build" / "v1"
    work.mkdir(parents=True, exist_ok=True)
    with TemporaryDirectory(prefix="abdm-check-", dir=work) as tmp:
        profiles, inputs, output = [Path(tmp) / name for name in ("profiles", "input", "output")]
        for directory in (profiles, inputs, output):
            directory.mkdir(mode=0o700)
        stage(packages, profiles)
        verify_terms(profiles / "hl7.terminology.r4-6.0.2.tgz")
        subprocess.run(["go", "test", "-count=1", "-run", "^Test(ABDMBundleMeetsTheProfilesMandatoryElements|HealthDocument|ABDMReportFirstWithoutRows|CarerQuestionSurvivesExport)$",
                        "./internal/interchange"], cwd=ROOT, check=True,
                       env=dict(os.environ, GOPROXY="off", HEALTHCTL_FIXTURE_DIR=str(inputs),
                                ABDM_SAMPLE_OUT=str(inputs / "abdm-sample.json")), timeout=300)
        expected = controls(inputs)
        # The validator can look for package updates. Deny egress for the
        # entire invocation, including startup. Keep terminology offline.
        command = ["docker", "run", "--rm", "--pull=never", "--network", "none", "--cpus", "2",
                   "-e", "JAVA_TOOL_OPTIONS=-Dfile.encoding=UTF-8", "-v", f"{inputs}:/input:ro",
                   "-v", f"{profiles}:/profiles:ro", "-v", f"{output}:/output", "--entrypoint", "sh", image,
                   "-ec", f"echo '{JAR}  /opt/validator.jar' | sha256sum -c - && "
                   'exec java -Xmx1400m -jar /opt/validator.jar "$@"', "validator",
                   *("/input/" + name for name in expected), "-version", "4.0.1", "-tx", "n/a"]
        for file in PACKAGES:
            command.extend(["-ig", "/profiles/" + file])
        command.extend(["-profile", BASE + "DocumentBundle", "-output", "/output/outcome.json"])
        subprocess.run(command, check=True, timeout=360)
        evaluate(json.loads((output / "outcome.json").read_bytes()), expected)
        print("PASS ndhm.in#6.5.0, four synthetic downloads and eight expected rejections.")
        print("Twelve informational issues on valid files. Eight extra narrative sections, three draft identifier"
              " code references and one media type without a terminology server. No gateway check.")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("packages", type=Path)
    parser.add_argument("--image", default="healthctl-1-qa:r4-profiles")
    args = parser.parse_args()
    verify(args.packages, args.image)
