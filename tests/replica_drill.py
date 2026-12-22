"""In-container driver for verify_replicas.py. No published ports or credentials."""
import json
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path
import secrets
import threading
import time
from urllib.request import Request

from verify_restore import Client


class Gate(BaseHTTPRequestHandler):
    lock = threading.Lock()
    received = []
    waiting = {i: threading.Event() for i in (0, 2)}
    release = {i: threading.Event() for i in (0, 2)}

    def log_message(self, *args):
        pass

    def do_POST(self):
        request = json.loads(self.rfile.read(int(self.headers["Content-Length"])))
        if self.path != "/v1/chat/completions" or request["model"] != "fixture-lease":
            self.send_error(400)
            return
        message = request["messages"][-1]["content"]
        index = None
        if message == "Check the configured model connection.":
            proposal = {"status": "ready"}
        else:
            if json.loads(message)["task"] != "interview":
                self.send_error(400)
                return
            with self.lock:
                index = len(self.received)
                self.received.append(time.monotonic())
            if index in self.waiting:
                self.waiting[index].set()
                if not self.release[index].wait(60):
                    self.send_error(504)
                    return
            proposal = dict(action="ask", question="When did you first notice the change?",
                            choices=["Yesterday", "Not sure"], reason="The timing remains unknown.",
                            findings=[], urgentEvidence=[], outstanding=[], items=[])
        data = json.dumps({"model": "fixture-returned-v1", "choices": [{"finish_reason": "stop",
                           "message": {"role": "assistant", "content": json.dumps(proposal)}}]}).encode()
        try:
            self.send_response(200)
            self.send_header("Content-Type", "application/json")
            self.send_header("Content-Length", str(len(data)))
            self.end_headers()
            self.wfile.write(data)
        except (BrokenPipeError, ConnectionResetError):
            if index != 2:
                raise


def wait_for(test, seconds=60):
    deadline = time.monotonic() + seconds
    while time.monotonic() < deadline:
        if value := test():
            return value
        time.sleep(0.25)
    raise TimeoutError("Replica did not reach the required state")


def checkpoint(name):
    print("WAIT", name, flush=True)
    wait_for(lambda: Path("/tmp", name).is_file(), 55)


def run():
    client = Client("8080")
    state = client.call("/setup", "POST", {"username": "synthetic-jobs", "password": secrets.token_urlsafe(24)})
    config = dict(kind="compatible", endpoint="http://127.0.0.1:8090/v1", model="fixture-lease", structured="prompt")
    client.call("/settings", "PUT", {"provider": config})

    def submit(label):
        body = dict(requestId=secrets.token_hex(16), concern=label, age=35, pregnancyRelated=False,
                    urgentNow=False, noticeVersion=state["noticeVersion"], disclosedProvider=config)
        req = Request(client.url + "/encounters", method="POST", data=json.dumps(body).encode(),
                      headers={"Content-Type": "application/json", "X-CSRF-Token": client.csrf, "Prefer": "respond-async"})
        with client.browser.open(req, timeout=15) as response:
            assert response.status == 202 and response.headers["Preference-Applied"] == "respond-async"
            saved = json.load(response)
            path = "/encounters/" + saved["id"]
            assert response.headers["Location"] == "/api" + path
        assert saved["pending"] == "interview" and len(saved["answers"]) == 2
        return body, saved, path

    def finished(path):
        value = client.call(path)
        return value if not value["pending"] else None

    def demand(busy, running, waiting, unknown=0):
        report = client.call("/installation/operations?download=1")
        assert report["workers"] == {"busy": busy, "capacity": 1}
        assert report["running"] == running and report["queued"] == waiting
        assert report["unknownOutcomes"] == report["failed"] == unknown
        assert report["expiredJobs"] == report["unleasedJobs"] == report["futureJobs"] == 0
        check = next(row for row in report["checks"] if row["area"] == "Job queue")
        assert check["state"] == ("attention" if unknown else "busy" if waiting else "observed")
        if unknown:
            assert "Never resubmit automatically" in check["action"]
        data = json.dumps(report)
        assert not any(token in data for token in ("Synthetic first", "Synthetic queued", "Synthetic second",
                                                   "fixture-lease", "127.0.0.1", "synthetic-jobs", first["id"]))

    first_body, first, path = submit("Synthetic first shoulder concern")
    assert Gate.waiting[0].wait(15)
    # Replica A has one worker, already waiting for the first response.
    # Only the second process can serve this independent queued request.
    _, queued, queued_path = submit("Synthetic queued ankle concern")
    assert queued_path != path and len(Gate.received) == 1
    demand(busy=1, running=1, waiting=1)
    checkpoint("second-ready")
    client.url = "http://127.0.0.1:8081/api"
    assert client.call("/session")["authenticated"]
    replay = client.call("/encounters", "POST", first_body)
    assert replay["id"] == first["id"] and replay["revision"] == first["revision"]
    assert replay["answers"] == first["answers"] and replay["pending"] == "interview"
    served = wait_for(lambda: finished(queued_path), 15)
    assert served["answers"] == queued["answers"] and len(served["turns"]) == 1
    assert not served["failure"] and len(Gate.received) == 2
    wait_for(lambda: client.call("/installation/operations")["workers"]["busy"] == 0, 10)
    demand(busy=0, running=1, waiting=0)
    print("PASS capacity is local, outstanding work shared, and snapshots omitted record and provider details", flush=True)
    print("PASS survivor took one queued job while the original call stayed in flight", flush=True)
    Gate.release[0].set()
    done = wait_for(lambda: finished(path), 15)
    assert not done["failure"] and len(done["turns"]) == 1 and len(Gate.received) == 2
    print("PASS startup and receipt replay on a second process preserved one live call and one result", flush=True)
    checkpoint("second-stopped")
    client.url = "http://127.0.0.1:8080/api"
    body, before, path = submit("Synthetic second shoulder concern")
    assert Gate.waiting[2].wait(15)
    checkpoint("worker-lost")
    Gate.release[2].set()
    client.url = "http://127.0.0.1:8081/api"
    assert client.call("/session")["authenticated"]
    current = wait_for(lambda: finished(path), 75)
    assert current["state"] == "failed_recoverably" and current["failedTask"] == "interview"
    assert "previous request may have reached" in current["failure"] and "charge" in current["failure"]
    assert current["answers"] == before["answers"] and not current["turns"]
    replay = client.call("/encounters", "POST", body)
    assert replay["id"] == current["id"] and replay["revision"] == current["revision"]
    assert replay["answers"] == before["answers"] and not replay["pending"] and len(Gate.received) == 3
    print("PASS cost uncertainty, retained inputs, no late result or automatic retry after %.1fs" %
          (time.monotonic() - Gate.received[2]), flush=True)
    demand(busy=0, running=0, waiting=0, unknown=1)
    request = dict(action="retry", revision=current["revision"], requestId=secrets.token_hex(16))
    result = client.call(path + "/actions", "POST", request)
    again = client.call(path + "/actions", "POST", request)
    assert not result["failure"] and not result["pending"] and result["answers"] == before["answers"]
    assert len(result["turns"]) == 1 and result["turns"] == again["turns"]
    assert result["revision"] == again["revision"] and len(Gate.received) == 4
    demand(busy=0, running=0, waiting=0, unknown=1)
    print("PASS explicit retry and receipt replay produced exactly one replacement result", flush=True)
    print("PASS interruption count and retry caution persisted after a later successful response", flush=True)


if __name__ == "__main__":
    if not __debug__ or not Path("/tmp/disconnected-drill").exists():
        raise SystemExit("Run only through scripts/verify_replicas.py")
    with ThreadingHTTPServer(("127.0.0.1", 8090), Gate) as fixture:
        threading.Thread(target=fixture.serve_forever, daemon=True).start()
        try:
            run()
        finally:
            fixture.shutdown()
