"""Exercise the packaged CLI layout with already staged Linux tools, no network."""
import argparse
import json
import os
from pathlib import Path
import platform
import subprocess
import tempfile

from build_native_windows import ROOT, reader_inventory
from preview_bundle import check_image, tag
from synthetic_reports import digital


def exercise(revision, work, ci=False, constrained=False):
    arch = {"arm64": "arm64", "aarch64": "arm64", "x86_64": "amd64"}[platform.machine().lower()]
    image = check_image(tag(revision, arch), revision)
    command = ["docker", "run", "--rm", "--pull=never", "--read-only", "--network=none",
               "--user", f"{os.getuid()}:{os.getgid()}", "--cap-drop=ALL",
               "--security-opt=no-new-privileges:true", "--tmpfs", "/tmp:rw,size=128m,mode=1777"]
    if constrained:
        command.append("--cpus=0.05")
    # Keep these copies in a disposable test directory. They are Linux ELF
    # programs and libraries from the exact preview, never shipped as Windows.
    setup = r"""
set -eu
cd /qa
mkdir -p reader/bin reader/tessdata/configs reader/notices
for name in tesseract pdfinfo pdftotext pdfimages pdftoppm; do
  cp "/usr/bin/$name" "reader/bin/$name.exe"
done
cp /usr/share/tesseract-ocr/5/tessdata/eng.traineddata reader/tessdata/
cp /usr/share/tesseract-ocr/5/tessdata/configs/tsv reader/tessdata/configs/
cp /usr/share/doc/poppler-utils/copyright reader/notices/Poppler.txt
cp /usr/share/doc/tesseract-ocr/copyright reader/notices/Tesseract.txt
cp /usr/share/doc/tesseract-ocr-eng/copyright reader/notices/English.txt
cp /usr/share/doc/liblept5/copyright reader/notices/Leptonica.txt
pdfinfo -v 2>&1 | head -1
tesseract --version 2>&1 | head -2
"""
    versions = subprocess.check_output([*command, "-v", str(work) + ":/qa", "--entrypoint=/bin/sh", image,
                                        "-c", setup], text=True).splitlines()
    declared = dict(Poppler=versions[0].split()[-1], Tesseract=versions[1].split()[-1],
                    Leptonica=versions[2].split()[-1].removeprefix("leptonica-"))
    (work / "reader/versions.json").write_text(json.dumps(declared))
    print("Linux CLI compatibility only", declared, flush=True)
    pin = reader_inventory(work / "reader")
    (work / "fictional.pdf").write_bytes(digital())
    env = dict(os.environ, GOOS="linux", GOARCH=arch, CGO_ENABLED="0", GOTOOLCHAIN="local", GOPROXY="off")
    compile_test = ["go", "test", "-mod=readonly", "-trimpath", "-c", "-o"]
    if ci:
        subprocess.run(["docker", "run", "--rm", "--network=none", "--pull=never",
                        "-e", "CGO_ENABLED=0", "-e", "GOPROXY=off", "-v", str(work) + ":/out",
                        "healthctl-transfer-test", *compile_test, "/out/probe", "./internal/documents"], check=True)
    else:
        subprocess.run([*compile_test, work / "probe", "./internal/documents"], cwd=ROOT, env=env, check=True)
    subprocess.run([*command, "-v", str(work) + ":/qa:ro", "--entrypoint=/qa/probe",
                    "-e", "HEALTHCTL_FIXTURE_READER_SHA256=" + pin, image,
                    "-test.v", "-test.run", "^TestPortablePrintReader$"], check=True)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--revision", required=True, help="Staged model-free preview revision")
    parser.add_argument("--ci", action="store_true", help="Compile the probe with the staged CI build image")
    parser.add_argument("--constrained", action="store_true", help="Also repeat the full reader test with a 0.05 CPU quota")
    args = parser.parse_args()
    (ROOT/"build/v1").mkdir(parents=True, exist_ok=True)
    with tempfile.TemporaryDirectory(dir=ROOT / "build/v1") as folder:
        exercise(args.revision, Path(folder), args.ci)
    if args.constrained:
        with tempfile.TemporaryDirectory(dir=ROOT / "build/v1") as folder:
            exercise(args.revision, Path(folder), args.ci, constrained=True)
