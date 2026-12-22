"""Exercise the built macOS image and a disposable signed launcher workspace."""

import argparse
from contextlib import ExitStack
import hashlib
import io
import json
import os
from pathlib import Path
import secrets
import socket
import subprocess
import tempfile
import wave
from urllib.error import HTTPError
from urllib.request import Request
import synthetic_reports as samples
from verify_restore import Client, reconcile, demo

ROOT = Path(__file__).resolve().parents[1]


def check_native_reports(work, client, setup):
    # Generate an image test pair from a real page returned by the mounted
    # app. Platform image conversion is a test harness dependency only.
    encounter = client.call("/encounters", "POST", {
        "age": 35, "reportFirst": True, "concern": "Fictional sample report",
        "pregnancyRelated": False, "urgentNow": False, "noticeVersion": setup["noticeVersion"],
        "requestId": secrets.token_hex(12), "disclosedProvider": demo,
    })
    base = "/encounters/" + encounter["id"] + "/documents/"
    originals = {}
    png = jpeg = b""
    for filename in ("digital.pdf", "scan.pdf", "mixed.pdf", "photo.png", "photo.jpg", "table.docx"):
        if filename == "digital.pdf":
            data = samples.digital()
        elif filename.endswith(".pdf"):
            data = samples.scanned(jpeg, 1238, 1650, mixed=filename == "mixed.pdf")
        else:
            data = {"photo.png": png, "photo.jpg": jpeg, "table.docx": samples.word()}[filename]
        encounter = samples.file_request(client, encounter, filename, data)
        assert not any(encounter.get(key) for key in ("facts", "reportReviews", "pending"))
        doc = encounter["documents"][-1]
        rows = doc["rows"]
        url = base + doc["id"]
        originals[url + "/original"] = data
        if filename == "table.docx":
            assert any(r.get("value")=="2.5" and r.get("units")=="mg/L" for r in rows)
            continue
        with client.browser.open(client.url + url + "/page/1") as response:
            preview = response.read()
            assert response.headers.get_content_type() == "image/png" and preview.startswith(b"\x89PNG")
        line = next(r for r in rows if r["original"] == "Leukocyte esterase: Trace")
        if filename == "digital.pdf":
            assert not line.get("uncertain") and "OCR" not in line["locator"]
            png = preview
            (work/"test.png").write_bytes(png)
            if os.name == "nt":
                powershell = Path(os.environ["SystemRoot"]) / "System32/WindowsPowerShell/v1.0/powershell.exe"
                conversion = ("$ErrorActionPreference='Stop'; Add-Type -AssemblyName System.Drawing; "
                              "$img=[System.Drawing.Image]::FromFile([IO.Path]::GetFullPath('test.png')); "
                              "try { $img.Save([IO.Path]::GetFullPath('test.jpg'),[System.Drawing.Imaging.ImageFormat]::Jpeg) } "
                              "finally { $img.Dispose() }")
                subprocess.run([powershell, "-NoProfile", "-NonInteractive", "-Command", conversion],
                               cwd=work, check=True, timeout=30)
            else:
                subprocess.run(["/usr/bin/sips", "-s", "format", "jpeg", work/"test.png",
                                "--out", work/"test.jpg"], check=True, stdout=subprocess.DEVNULL)
            jpeg = (work/"test.jpg").read_bytes()
        else:
            assert line["uncertain"] and "OCR" in line["locator"]
            region = line["region"]
            x, y = region["x"]/region["pageWidth"], region["y"]/region["pageHeight"]
            assert 0.068 < x < 0.09 and 0.098 < y < 0.12, (filename, x, y)
            assert 0.36 < region["width"]/region["pageWidth"] < 0.42
            if filename == "mixed.pdf":
                assert any(r["original"]=="Additional digital line" and "OCR" not in r["locator"] for r in rows)
        print("Verified native report and preview", filename, flush=True)
    try:
        samples.file_request(client, encounter, "damaged.pdf", b"%PDF-1.4\ntruncated")
    except HTTPError as failure:
        assert failure.code == 400
    else:
        raise AssertionError("Damaged PDF was accepted")
    latest = client.call("/encounters/" + encounter["id"])
    assert latest["revision"] == encounter["revision"] and not latest.get("facts")
    assert len(originals) == len(latest["documents"]) == 6
    return originals


def verify(package, wav_source, resources_only=False, native_preview=False):
    with tempfile.TemporaryDirectory() as temp, ExitStack() as mounts:
        work = Path(temp)
        state = work / "workspace"
        windows = native_preview and os.name == "nt"
        if windows:
            assert not resources_only and (package/"Open healthctl.exe").is_file()
            res=package
        elif resources_only:
            res = package
        else:
            mount = work / "mounted"
            mount.mkdir()
            subprocess.run(
                ["hdiutil", "attach", "-readonly", "-nobrowse", "-mountpoint", str(mount), str(package)],
                check=True, stdout=subprocess.DEVNULL,
            )
            mounts.callback(subprocess.run, ["hdiutil", "detach", str(mount)], check=True, stdout=subprocess.DEVNULL)
            app = mount / "healthctl.app"
            subprocess.run(["codesign", "--verify", "--deep", "--strict", app], check=True)
            res = app / "Contents/Resources"
        model_free = wav_source is None
        if (res / "model-free").is_file() != model_free:
            raise ValueError("Verification mode must match the package")
        if native_preview:
            assert model_free and not resources_only
            controller=res/("healthctl-local.exe" if windows else "healthctl-local")
            assert controller.is_file() and not (res/"images.txt").exists()
            hashes=json.loads((res/"inventory.json").read_text())
            assert hashes and hashes=={p.relative_to(res).as_posix():hashlib.sha256(p.read_bytes()).hexdigest()
                for p in res.rglob("*") if p.is_file() and p.name!="inventory.json"}
            assert (res/"revision").read_text().strip()==subprocess.check_output(["git","rev-parse","HEAD"],text=True,cwd=ROOT).strip()
            db=subprocess.check_output([res/("pgsql/bin/postgres.exe" if windows else "pgsql/bin/postgres"),"--version"],text=True).strip()
            assert db=="postgres (PostgreSQL) 16.16"
            inventory=json.loads((res/"notices/native.spdx.json").read_text())
            assert inventory["spdxVersion"]=="SPDX-2.3"
            assert {"PostgreSQL","healthctl","healthctl-local","react","github.com/jackc/pgx/v5"} <= {p["name"] for p in inventory["packages"]}
            if windows and (res/"reader").exists():
                from build_native_windows import reader_inventory, check_reader_versions
                assert reader_inventory(res/"reader") == (res/"notices/reader.sha256").read_text().strip()
                assert {"Tesseract", "Leptonica", "English OCR data", "Poppler"} <= {p["name"] for p in inventory["packages"]}
                assert hashes["reader/tessdata/eng.traineddata"] == "7d4322bd2a7749724879683fc3912cb542f19906c83bcc1a52132556427170b2"
                check_reader_versions(res/"reader")
            if not windows:
                assert {"Tesseract", "Leptonica", "English OCR data", "healthctl-reader"} <= {p["name"] for p in inventory["packages"]}
                assert b"/Users/" not in (res/"healthctl-reader").read_bytes()
                assert hashes["eng.traineddata"] == "7d4322bd2a7749724879683fc3912cb542f19906c83bcc1a52132556427170b2"
            assert (res/"pgsql/notices/PostgreSQL.txt").is_file() and (res/"notices/healthctl-go/go-LICENSE").is_file()
            assert (res/"THIRD_PARTY_NOTICES.md").is_file()
            for source,bundled in [('internal/clinical/preview.txt','preview.txt'),('docs/use-notice.md','use-notice.md'),('LICENSE','LICENSE')]:
                assert (res/bundled).read_bytes()==(ROOT/source).read_bytes()
        if model_free and not native_preview and not ((res / "healthctl-source.tar.gz").is_file() and
                               (res / "images.txt").read_text().startswith("healthctl-local/core:")):
            raise ValueError("Missing model-free development package")
        notices = res / "notices"
        source_archive = res / "healthctl-source.tar.gz"
        image_packages = {"app": {"poppler-utils", "tesseract-ocr", "whisper.cpp", "ggml-base.en-q5_1.bin", "nih-adult-reference", "react"},
                          "db": {"postgresql", "musl"}}
        for name, required in ({} if source_archive.exists() or native_preview else image_packages).items():
            inventory = json.loads((notices / (name + ".spdx.json")).read_bytes())
            components = {p["name"] for p in inventory["packages"]}
            if inventory["spdxVersion"] != "SPDX-2.3" or required - components:
                raise ValueError(f"Incomplete {name} SBOM: {required - components}")
        if not resources_only and not native_preview:
            for source, bundled in [('internal/clinical/preview.txt', 'preview.txt'), ('docs/use-notice.md', 'use-notice.md'), ('LICENSE', 'LICENSE')]:
                if (res / bundled).read_bytes() != (ROOT / source).read_bytes():
                    raise ValueError(f"Packaged notice differs from the source: {bundled}")
            native = json.loads((notices / "desktop.spdx.json").read_bytes())
            if source_archive.exists():
                packaged = next(p for p in native["packages"] if p["SPDXID"] == "SPDXRef-source")
                revision = subprocess.check_output(["git", "rev-parse", "HEAD"], cwd=ROOT, text=True).strip()
                if (packaged["versionInfo"] != revision or
                        packaged["checksums"][0]["checksumValue"] != hashlib.sha256(source_archive.read_bytes()).hexdigest()):
                    raise ValueError("Packaged source differs from the release under test")
            else:
                refs = {r["externalDocumentId"]: r["checksum"]["checksumValue"] for r in native["externalDocumentRefs"]}
                for name in image_packages:
                    if refs["DocumentRef-" + name] != hashlib.sha256((notices / (name + ".spdx.json")).read_bytes()).hexdigest():
                        raise ValueError("Desktop SBOM does not match embedded " + name + " inventory")
            if not (notices / "archive-go/go-LICENSE").is_file() or not (res / "THIRD_PARTY_NOTICES.md").is_file():
                raise ValueError("Missing native distribution notices")
        env = {k: os.environ[k] for k in ("HOME", "PATH", "TMPDIR", "LANG","SystemRoot","TEMP","TMP","LOCALAPPDATA","APPDATA") if k in os.environ}
        env["HEALTHCTL_DESKTOP_STATE"] = str(state)
        password = secrets.token_urlsafe(26).encode() + b"\n"

        def manage(*args, data=b"", success=True):
            proc = subprocess.run(
                [controller if native_preview else res/"manage.sh", *args],
                capture_output=True,
                input=data,
                env=env,
                timeout=1800 if source_archive.exists() and args[0] == "start" else 190,
            )
            if success and proc.returncode:
                raise RuntimeError(proc.stderr.decode()[-1500:])
            assert success == (proc.returncode == 0), "unexpected launcher result"
            return proc.stdout.decode().strip()

        try:
            if native_preview:
                preflight = manage("preflight")
                assert not state.exists()
                for phrase in ("New workspace", "GiB RAM", "logical CPUs", "GiB free", "Two loopback ports available",
                               "Required files present", "plan quota"):
                    assert phrase in preflight, phrase
                assert str(state) not in preflight and str(res) not in preflight
            original = manage("start")
            if native_preview:
                assert manage("start")==original
                preflight = manage("preflight")
                assert "Existing workspace" in preflight and "ports in use" in preflight
                assert "Update workspace required" not in preflight
                assert (res/"revision").read_text().strip()[:12] in preflight
                same = work / "already-current.healthctl"
                manage("update", same, data=password, success=False)
                assert not same.exists() and manage("start") == original
                manage("stop")
                assert "Two loopback ports available" in manage("preflight")
                assert manage("start")==original
            port = original.rstrip("/").rsplit(":", 1)[1]
            client = Client(port)
            owner = {
                "username": "desktop-synthetic",
                "password": secrets.token_urlsafe(24),
            }
            setup = client.call("/setup", "POST", owner)
            client.call("/settings", "PUT", {"provider": demo})
            originals = check_native_reports(work, client, setup) if native_preview and (not windows or (res/"reader").exists()) else {}
            if native_preview and not windows:
                # Match the original two reader modes byte-for-byte on a
                # fictional scanned page. Only local generated content enters.
                reader = res / "healthctl-reader"
                def read_page(operation):
                    return subprocess.check_output([reader, operation, work / "test.png"],
                        env={"PATH":"/usr/bin:/bin", "HOME":"/nonexistent", "OMP_THREAD_LIMIT":"1"},
                        timeout=60)
                combined = read_page("page")
                assert combined == read_page("ocr") + b"\x00" + read_page("regions")
                print("One recognition matched the separate plain text and coordinate outputs.", flush=True)
            if windows and not originals:
                assert "Paste a transcription" in preflight
                print("Windows text-only package. No verification of PDF or scanned originals.", flush=True)
            encounter = client.call(
                "/encounters",
                "POST",
                {
                    "age": 35,
                    "concern": "My nose is runny and I keep sneezing.",
                    "pregnancyRelated": False,
                    "urgentNow": False,
                    "noticeVersion": setup["noticeVersion"],
                    "requestId": secrets.token_hex(12),
                    "disclosedProvider": demo,
                },
            )
            path = "/encounters/" + encounter["id"]
            for action, words in [
                ("answer", "Yesterday"),
                ("answer", "After being outdoors"),
                ("review", ""),
                ("confirm", ""),
                ("assess", ""),
            ]:
                encounter = client.call(
                    path + "/actions",
                    "POST",
                    {
                        "action": action,
                        **({"assessmentAcknowledged": True, "assessmentNoticeVersion": setup["assessmentNotice"]["version"]} if action == "assess" else {}),
                        "text": words,
                        "revision": encounter["revision"],
                        "requestId": secrets.token_hex(12),
                    },
                )
            report = client.call(path + "/export")
            assert report["assessments"][-1]["items"]
            revision = subprocess.check_output(["git","rev-parse","HEAD"], cwd=ROOT, text=True).strip()
            protection = client.call("/installation/safety")
            assert protection["desktopArchive"] is True
            assert "command" not in protection["recoveryKit"] and not protection["recoveryKit"]["confirmed"]
            assert protection["backup"]["state"] == "missing", "Fresh desktop claimed a backup"
            installed = client.call("/installation/operations")["appVersion"]
            assert installed.endswith("+git." + revision), "Running app differs from packaged revision"
            assert report["assessments"][-1]["provider"]["appVersion"] == installed
            print("Matched installed build and assessment", installed, flush=True)
            assert "Verify findings with a qualified healthcare professional" in report["previewNotice"]
            manage("platform-key", data=b"sk-fictional-local-drill-key\n")
            assert client.call("/voice")["openai"]
            manage("platform-key", data=b"\n")
            assert not client.call("/voice")["openai"]
            item = client.call(
                "/diary",
                "POST",
                {
                    "id": secrets.token_hex(16),
                    "onset": "2025-01-13T07:05:00Z",
                    "text": "Synthetic diary observation during a walk.",
                },
            )
            caps = client.call("/voice")
            if model_free:
                assert not any(caps.get(k) for k in ("local", "chatgptPlan", "openai"))
            else:
                assert caps["local"] and not caps["chatgptPlan"]
                with wave.open(str(wav_source)) as source:
                    assert (
                        source.getframerate() == 16000
                        and source.getnchannels() == 1
                        and source.getsampwidth() == 2
                    )
                    wav = io.BytesIO()
                    with wave.open(wav, "wb") as out:
                        out.setparams(source.getparams())
                        out.writeframes(source.readframes(source.getnframes()))
                request = Request(
                    client.url + "/voice?destination=local",
                    method="POST",
                    data=wav.getvalue(),
                    headers={"X-CSRF-Token": client.csrf, "Content-Type": "audio/wav"},
                )
                with client.browser.open(request, timeout=120) as response:
                    transcript = json.load(response)["draft"]
                assert (
                    "country" in transcript.lower()
                ), "offline reference speech did not transcribe"
            assert client.call("/diary") == [item], "draft modified a patient record"
            backup = work / "fixture.healthctl"
            manage("backup", work, data=password, success=False)
            manage("backup", backup, data=password)
            assert b"Synthetic diary observation" not in backup.read_bytes()
            outcome = client.call("/installation/safety")["backup"]
            assert outcome["state"]=="current" and outcome["destinationKind"]=="desktop_manual"
            assert 0 <= outcome["ageSeconds"] < 300
            print("Launcher-specific recovery and backup age verified", flush=True)
            if native_preview:
                selected = (state / "active").read_bytes()
                before = set(state.glob("native-*"))
                proof = manage("check-rollback", backup, data=password)
                assert proof.startswith("No saved specialist permissions were found.")
                assert len(proof.splitlines()) == 1 and str(state) not in proof
                manage("check-rollback", backup, data=b"incorrect synthetic passphrase\n", success=False)
                assert (state / "active").read_bytes() == selected and set(state.glob("native-*")) == before
                assert client.call("/diary") == [item]
                print("Verified native rollback preflight and cleanup without switching the active journal", flush=True)
            manage(
                "restore",
                backup,
                data=b"incorrect synthetic passphrase\n",
                success=False,
            )
            assert manage("start") == original
            restored = manage("restore", backup, data=password)
            assert restored != original
            dest = Client(restored.rstrip("/").rsplit(":", 1)[1])
            assert not dest.call("/session")["authenticated"]
            dest.call("/login", "POST", owner)
            reconcile(dest, owner)
            assert dest.call("/installation/safety")["backup"]["state"]=="missing"
            assert dest.call("/diary") == [item]
            for url, data in originals.items():
                with dest.browser.open(dest.url + url) as restored_file:
                    assert restored_file.read() == data
            if originals:
                print("Restored six original report files byte for byte.")
            recovered = dest.call(path + "/export")
            for record in (report, recovered):
                record.pop("exportedAt")
            assert report == recovered
            # Restore stopped the previous workspace; the original port no longer answers.
            old_port = int(original.rstrip("/").rsplit(":", 1)[1])
            with socket.socket() as probe:
                probe.settimeout(2)
                assert probe.connect_ex(("127.0.0.1", old_port)) != 0, "restore left the previous workspace running"
            logs = work / "launcher-logs.txt"
            manage("logs", logs)
            assert logs.stat().st_size > 0 and b"Synthetic diary observation" not in logs.read_bytes(), "logs missing or carrying clinical text"
            manage("stop")
            with socket.socket() as probe:
                probe.settimeout(2)
                assert probe.connect_ex(("127.0.0.1", int(restored.rstrip("/").rsplit(":", 1)[1]))) != 0, "stop left the workspace running"
            manage("delete")
            assert not (state / "active").exists(), "delete kept the active workspace"
            manage("uninstall")
            assert not state.exists(), "uninstall kept workspace data"
            print(
                ("Verified model-free startup, unavailable speech, " if model_free else
                 "Verified bundled startup, real offline speech, ") + "encrypted backup, wrong-passphrase recovery, restored diary and demo assessment equality, platform key configuration, fresh login, restore stopping the previous workspace, logs, stop, delete and uninstall."
            )
        finally:
            if native_preview and (state/"format").is_file():
                subprocess.run([controller,"uninstall"],env=env,capture_output=True,timeout=120,check=True)
            for folder in state.glob("healthctl-desktop-*"):
                imgs = (res / "images.txt").read_text().split()
                subprocess.run(
                    [
                        "docker",
                        "compose",
                        "--env-file",
                        str(folder / "settings.env"),
                        "-p",
                        folder.name.lower(),
                        "-f",
                        res / "compose.yaml",
                        "-f",
                        res / "desktop.yaml",
                        "down",
                        "-v",
                    ],
                    env=dict(
                        env, HEALTHCTL_APP_IMAGE=imgs[0], HEALTHCTL_DB_IMAGE=imgs[1]
                    ),
                    stdout=subprocess.DEVNULL,
                    stderr=subprocess.DEVNULL,
                )


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("package", type=Path, help="macOS disk image or staged resources directory")
    parser.add_argument("recording", type=Path, nargs="?")
    parser.add_argument("--model-free", action="store_true", help="Require the separate development package without speech")
    parser.add_argument("--resources-only", action="store_true", help="Exercise bundled services on a native Linux runner")
    parser.add_argument("--native", action="store_true",help="Require a native Mac disk image or an extracted Windows directory")
    args = parser.parse_args()
    if bool(args.recording) == args.model_free:
        parser.error("Provide a reference recording or --model-free")
    verify(args.package.resolve(), args.recording.resolve() if args.recording else None, args.resources_only, args.native)
