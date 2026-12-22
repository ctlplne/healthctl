"""Package the x64 native preview from a locally vetted PostgreSQL tree."""
import argparse
from hashlib import sha256
import json
import os
import re
from pathlib import Path
import shutil
import subprocess
import tempfile
import zipfile

if __package__:
    from .native_inventory import inventory
else:
    from native_inventory import inventory

ROOT = Path(__file__).resolve().parents[1]
REQUIRED = {"bin/" + item + ".exe" for item in (
    "postgres", "pg_ctl", "initdb", "createdb", "psql", "pg_restore", "pg_dump"
)} | {"notices/PostgreSQL.txt", "share/postgres.bki", "bin/libpq.dll"}


def digest(path):
    with path.open("rb") as src:
        value = sha256()
        for chunk in iter(lambda: src.read(1 << 20), b""):
            value.update(chunk)
    return value.hexdigest()


def runtime_inventory(root):
    if not root.is_dir() or root.is_symlink() or getattr(root, "is_junction", lambda: False)():
        raise ValueError("Expected a staged PostgreSQL directory")
    hashes = {}
    for path in sorted(root.rglob("*")):
        if path.is_symlink() or getattr(path, "is_junction", lambda: False)():
            raise ValueError("No linked PostgreSQL entries allowed")
        if path.is_dir():
            continue
        if not path.is_file():
            raise ValueError("Unexpected PostgreSQL entry")
        hashes[path.relative_to(root).as_posix()] = digest(path)
    if not REQUIRED <= hashes.keys():
        raise ValueError("Required PostgreSQL runtime files or notices missing")
    return sha256(json.dumps(hashes, sort_keys=True, separators=(",", ":")).encode()).hexdigest()


def stage_runtime(source, destination, approved):
    if runtime_inventory(source) != approved:
        raise ValueError("PostgreSQL tree failed independent digest check")
    shutil.copytree(source, destination, symlinks=True)
    if runtime_inventory(destination) != approved:
        raise ValueError("Staged PostgreSQL changed while copying")


READERS = ("pdfinfo", "pdftotext", "pdftoppm", "pdfimages", "tesseract")
READER_FILES = {"bin/" + name + ".exe" for name in READERS} | {
    "tessdata/eng.traineddata", "tessdata/configs/tsv", "versions.json",
    "notices/Poppler.txt", "notices/Tesseract.txt", "notices/Leptonica.txt", "notices/English.txt"
}


def reader_inventory(root):
    if not root.is_dir() or root.is_symlink() or getattr(root, "is_junction", lambda: False)():
        raise ValueError("Expected a private printed reader directory")
    hashes = {}
    seen = set()
    for path in root.rglob("*"):
        name = path.relative_to(root).as_posix()
        if (not name.isascii() or not name.isprintable() or any(c in name for c in '<>&\\:') or
                path.is_symlink() or getattr(path, "is_junction", lambda: False)() or name.lower() in seen):
            raise ValueError("Reader paths must be distinct, portable names and cannot be links")
        seen.add(name.lower())
        if path.is_dir():
            continue
        if not path.is_file() or (name in READER_FILES and path.stat().st_size == 0):
            raise ValueError("Unexpected reader component")
        if name.lower().endswith(".traineddata") and name != "tessdata/eng.traineddata":
            raise ValueError("Only the approved English text data can be included")
        hashes[name] = digest(path)
    if not READER_FILES <= hashes.keys():
        raise ValueError("Missing reader, data, versions or notices")
    versions = json.loads((root / "versions.json").read_text(encoding="utf-8"))
    if (not isinstance(versions, dict) or not {"Poppler", "Tesseract", "Leptonica"} <= versions.keys() or
            any(not re.fullmatch(r"[a-zA-Z0-9_.+ -]{1,80}", k) or not isinstance(v, str) or
                not re.fullmatch(r"[0-9][a-zA-Z0-9_.+-]{0,63}", v) for k, v in versions.items())):
        raise ValueError("Record the exact approved reader component versions")
    return sha256(json.dumps(hashes, sort_keys=True, separators=(",", ":")).encode()).hexdigest()


def stage_reader(source, destination, approved):
    if reader_inventory(source) != approved:
        raise ValueError("Reader tree failed independent digest check")
    shutil.copytree(source, destination, symlinks=True)
    if reader_inventory(destination) != approved:
        raise ValueError("Staged reader changed while copying")


def check_reader_versions(root):
    versions = json.loads((root / "versions.json").read_text())
    for name in READERS:
        ocr = name == "tesseract"
        command = root / "bin" / (name + ".exe")
        output = subprocess.check_output([command, "--version" if ocr else "-v"], cwd=command.parent,
                                         text=True, timeout=15, stderr=subprocess.STDOUT)
        expected = versions["Tesseract" if ocr else "Poppler"]
        if expected not in output.splitlines()[0].split():
            raise ValueError("Reader version does not match the approved inventory")
        if ocr and "leptonica-" + versions["Leptonica"] not in output.lower().split():
            raise ValueError("Leptonica version does not match the approved inventory")


def go_notices(dest, binary, env):
    dest.mkdir()
    info = subprocess.check_output(["go", "version", "-m", binary], text=True, env=env).splitlines()
    info[0] = binary.name + ": " + info[0].split()[-1]
    (dest / "build-info.txt").write_text("\n".join(info) + "\n", encoding="utf-8")
    goroot = Path(subprocess.check_output(["go", "env", "GOROOT"], env=env, text=True).strip())
    shutil.copyfile(goroot / "LICENSE", dest / "go-LICENSE")
    modules = []
    for row in info:
        words = row.split()
        if not words or words[0] != "dep":
            continue
        module, version = words[1:3]
        modules.append(module + " " + version)
        meta = json.loads(subprocess.check_output(["go", "list", "-m", "-json", module], env=env))
        if meta.get("Replace") or version != meta.get("Version"):
            raise ValueError("Unexpected module version")
        folder = Path(meta["Dir"])
        target = dest / (module + "@" + version)
        for path in folder.rglob("*"):
            if path.is_file() and path.name.lower().startswith(("license", "copying", "notice", "patents")):
                output = target / path.relative_to(folder)
                output.parent.mkdir(parents=True, exist_ok=True)
                shutil.copyfile(path, output)
        if not target.is_dir():
            raise ValueError("Missing dependency notice for " + module)
    (dest / "modules.txt").write_text("\n".join(modules) + "\n", encoding="utf-8")


def build(pg, approved, reader=None, approved_reader=None):
    if (reader is None) != (approved_reader is None):
        raise ValueError('Supply the reader and its independent digest together')
    if os.name != "nt" or not hasattr(Path,"is_junction"):
        raise SystemExit("Windows x64 build host and Python 3.12+ required")
    os.chdir(ROOT)
    if (subprocess.check_output(["git", "status", "--porcelain", "--untracked-files=no"]) or
            subprocess.check_output(["git", "ls-files", "--others", "--exclude-standard", "--",
                                     "cmd", "internal", "evaluation", "web", "desktop", "scripts"])):
        raise SystemExit("Use a clean tracked revision")
    revision = subprocess.check_output(["git", "rev-parse", "HEAD"], text=True).strip()
    out = ROOT / "build/v1/native"
    out.mkdir(parents=True, exist_ok=True)
    with tempfile.TemporaryDirectory(dir=out) as directory:
        res = Path(directory) / "healthctl"
        notices = res / "notices"
        notices.mkdir(parents=True)
        stage_runtime(pg, res / "pgsql", approved)
        if reader is not None:
            stage_reader(reader, res / "reader", approved_reader)
            if digest(res / "reader/tessdata/eng.traineddata") != "7d4322bd2a7749724879683fc3912cb542f19906c83bcc1a52132556427170b2":
                raise ValueError("Unapproved English printed reader data")
            check_reader_versions(res / "reader")
            (notices / "reader.sha256").write_text(approved_reader + "\n", encoding="ascii")
        for exe in REQUIRED:
            if exe.endswith(".exe"):
                version = subprocess.check_output([res / "pgsql" / exe, "--version"], cwd=res, text=True).strip()
                if not version.endswith(" (PostgreSQL) 16.16"):
                    raise ValueError("Unexpected PostgreSQL tool version")
        for file in ("LICENSE", "THIRD_PARTY_NOTICES.md", "docs/use-notice.md", "internal/clinical/preview.txt"):
            shutil.copy(file, res)
        (res / "model-free").write_bytes(b"Model-free native development build\n")
        (res / "revision").write_text(revision + "\n", encoding="ascii")
        (notices / "runtime.sha256").write_text(approved + "\n", encoding="ascii")
        subprocess.run(["npm.cmd", "--offline", "run", "build"], cwd=ROOT / "web", check=True)
        shutil.copytree(ROOT / "web/dist", res / "ui")
        for pkg in ("@fontsource/geist", "@fontsource/instrument-serif", "lucide-react", "react", "react-dom", "scheduler"):
            shutil.copyfile(ROOT / "web/node_modules" / pkg / "LICENSE", notices / (pkg.split("/")[-1] + ".txt"))
        env = dict(os.environ, GOOS="windows", GOARCH="amd64", CGO_ENABLED="0", GOTOOLCHAIN="local", GOPROXY="off")
        for name in ("healthctl", "healthctl-local"):
            binary = res / (name + ".exe")
            flags = "-s -w -X github.com/ctlplne/healthctl/internal/buildinfo.revision=" + revision
            if name == "healthctl":
                package = "github.com/ctlplne/healthctl/internal/documents"
                flags += " -X " + package + ".bundledReader=" + ("windows" if reader else "windows-text")
                if reader:
                    flags += " -X " + package + ".windowsReaderHash=" + approved_reader
            elif reader:
                flags += " -X main.windowsReaderHash=" + approved_reader
            subprocess.run(["go", "build", "-mod=readonly", "-buildvcs=false", "-trimpath", "-ldflags=" + flags,
                            "-o", binary, "./cmd/" + name], env=env, check=True)
            go_notices(notices / (name + "-go"), binary, env)
        compiler = Path(os.environ["WINDIR"]) / "Microsoft.NET/Framework64/v4.0.30319/csc.exe"
        subprocess.run([compiler, "/nologo", "/target:winexe", "/platform:x64", "/optimize+", "/codepage:65001",
                        "/reference:System.Windows.Forms.dll", "/reference:System.Drawing.dll",
                        "/out:" + str(res / "Open healthctl.exe"), "desktop/windows/NativeLauncher.cs"], check=True)
        inventory(res, pg_source="NOASSERTION")
        target = out / ("healthctl-windows-x64-native-" + revision[:12] + ".zip")
        with zipfile.ZipFile(target, "x", zipfile.ZIP_DEFLATED) as archive:
            for file in sorted(res.rglob("*")):
                if file.is_file():
                    archive.write(file, file.relative_to(res.parent).as_posix())
        print(digest(target), target)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--pg", required=True, type=Path)
    parser.add_argument("--approved-tree-sha256", required=True)
    parser.add_argument("--reader", type=Path, help="Approved English printed reader tree")
    parser.add_argument("--approved-reader-sha256")
    args = parser.parse_args()
    build(args.pg.absolute(), args.approved_tree_sha256, args.reader.absolute() if args.reader else None, args.approved_reader_sha256)
