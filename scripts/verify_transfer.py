"""Rehearse both operator commands over private loopback with throwaway keys."""
import argparse
from datetime import datetime, timedelta, timezone
from functools import partial
import http.server
import json
from pathlib import Path
import ssl
import subprocess
import tempfile
import threading


class Delivery(http.server.SimpleHTTPRequestHandler):
    def log_message(self, *args):
        pass


def run(*cmd, reject=False):
    result = subprocess.run(cmd, capture_output=True, timeout=60)
    if result.returncode != (1 if reject else 0):
        raise RuntimeError("Unexpected exit from " + Path(cmd[0]).name)
    return result.stdout


def exercise(programs, root, target, revision, channel):
    source = root / channel
    source.mkdir()
    # All fixture secrets live outside the folder served by the HTTP handler.
    key = root / "signing"
    certificate = root / "mirror.crt"
    server_key = root / "mirror.key"
    payload = source / "exercise.txt"
    payload.write_bytes(b"Fictional staging exercise.")
    (source / "unlisted.txt").write_bytes(b"Excluded item")
    end = (datetime.now(timezone.utc) + timedelta(minutes=10)).isoformat(timespec="seconds")
    verifier = programs / "healthctl-bundle"
    downloader = programs / "healthctl-fetch"
    common = ["-channel", channel, "-platform", target]
    run(verifier, "-prepare", "-from", source, *common, "-revision", revision,
        "-sequence", "2", "-expires", end, payload.name)
    manifest = source / "release.json"
    if [item["name"] for item in json.loads(manifest.read_bytes())["files"]] != [payload.name]:
        raise RuntimeError("Incorrect selection")
    run("openssl", "genpkey", "-algorithm", "Ed25519", "-out", key)
    public = run("openssl", "pkey", "-in", key, "-pubout", "-outform", "DER")
    if len(public) != 44 or public[:12].hex() != "302a300506032b6570032100":
        raise RuntimeError("Unexpected fixture key")
    run("openssl", "pkeyutl", "-sign", "-rawin", "-in", manifest, "-inkey", key,
        "-out", source / "release.sig")
    run("openssl", "req", "-x509", "-newkey", "rsa:2048", "-nodes", "-days", "1",
        "-subj", "/CN=localhost", "-addext", "subjectAltName=IP:127.0.0.1",
        "-keyout", server_key, "-out", certificate)
    context = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
    context.load_cert_chain(certificate, server_key)
    trust = [*common, "-trusted-public", public[12:].hex()]
    stage = root / (channel + "-online")
    offline = root / (channel + "-offline")
    with http.server.ThreadingHTTPServer(("127.0.0.1", 0), partial(Delivery, directory=source)) as site:
        site.socket = context.wrap_socket(site.socket, server_side=True)
        address = f"https://127.0.0.1:{site.server_address[1]}"
        thread = threading.Thread(target=site.serve_forever)
        thread.start()
        try:
            args = [downloader, "-mirror", address, "-ca", certificate, *trust, "-max-bytes", "512", "-to", stage]
            run(*args, "-after", "2", reject=True)
            if stage.exists():
                raise RuntimeError("An old sequence became available")
            run(*args, "-after", "1")
        finally:
            site.shutdown()
            thread.join()
    run(verifier, "-from", stage, "-to", offline, *trust, "-after", "1")
    for folder in (stage, offline):
        if {p.name for p in folder.iterdir()} != {payload.name, "release.json", "release.sig"}:
            raise RuntimeError("Incorrect staged selection")
        if any(p.read_bytes() != (source / p.name).read_bytes() for p in folder.iterdir()):
            raise RuntimeError("Staged content mismatch")
    print("PASS", target, channel, "inventory, replay refusal, private mirror, offline staging and exact file comparison")


if __name__ == "__main__":
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("programs", type=Path)
    p.add_argument("--revision", required=True)
    p.add_argument("--target", required=True)
    args = p.parse_args()
    for choice in ("software", "content"):
        with tempfile.TemporaryDirectory() as folder:
            exercise(args.programs.resolve(), Path(folder), args.target, args.revision, choice)
