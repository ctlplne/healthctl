"""The counters use fabricated syscall metadata only."""
from pathlib import Path
import subprocess
import tempfile
import unittest


class TestRuntimeCounters(unittest.TestCase):
    def check(self, role, calls, status, fields):
        script = Path(__file__).with_name("runtime-observe.awk")
        result = subprocess.run(["awk", "-v", "role="+role, "-f", str(script)], input="\n".join(calls)+"\n",
                                capture_output=True, text=True)
        self.assertEqual(result.returncode, status, result.stderr+result.stdout)
        self.assertEqual(result.stderr, "")
        self.assertNotIn("127.0.0.", result.stdout)
        self.assertNotIn("hidden", result.stdout)
        self.assertIn(fields, result.stdout)

    start = '7 socket(AF_INET, SOCK_STREAM, IPPROTO_TCP) = 10'
    app = '8 connect(9, {sa_family=AF_INET, sin_port=htons(8080), sin_addr=inet_addr("127.0.0.1")}, 16 <unfinished ...>'

    def test_browser_peer(self):
        self.check("browser", [self.start, self.app, '8 <... connect resumed>) = 0',
            '10 connect(11, {sa_family=AF_UNIX, sun_path="hidden"}, 21) = -1 ENOENT',
            '10 sendto(9, ""..., 1, 0, NULL, 0) = 1'], 0,
            "sockets 1 application 1 unix 1 kernel 0 connected 1 otherPeer 0 batch 0 unknown 0")

    def test_only_local_kernel_and_unix_for_database(self):
        self.check("database", [self.start,
            '6 sendmsg(7, {msg_name={sa_family=AF_NETLINK, nl_pid=0, nl_groups=00000000}}, 0) = 1'],
            0, "kernel 1")
        self.check("database", [self.start, self.app], 1, "otherPeer 1")

    def test_unknown_or_denied_attempts_fail(self):
        self.check("browser", [self.start, self.app,
            self.app.replace("8080", "53"), self.app.replace("127.0.0.1", "127.0.0.2"),
            '7 connect(11, {sa_family=AF_INET6}, 28) = -1 ENETUNREACH',
            '9 sendmmsg(8, [{msg_hdr={msg_name=NULL}}], 1, 0) = 1', '11 hidden malformed'],
            1, "otherPeer 3 batch 1 unknown 1")

    def test_process_diagnostics_never_waive_an_unknown_line(self):
        samples = ["hidden superseded by execve", "Process hidden detached",
                   "hidden execve", "Process hidden"]
        self.check("browser", [self.start, self.app, *samples], 1,
                   "PROCESS superseded 1 detached 1 execution 1 notice 1")
        self.check("browser", [self.start, self.app, *samples], 1, "unknown 4")
        for sample in samples:
            self.check("browser", [self.start, self.app, sample], 1, "unknown 1")

    def test_message_counts_keep_all_failures(self):
        samples = ['9 sendmsg(7, <unfinished ...>',
                   '9 sendmsg(7, {msg_name={sa_family=AF_NETLINK, nl_pid=10}}, 0) = 0',
                   '9 sendmsg(7, {msg_name=hidden}, 0) = 1',
                   '9 sendmsg(7, hidden, 0) = -1 EFAULT',
                   '9 sendmsg(7, hidden, 0) = 0']
        self.check("browser", [self.start, self.app, *samples], 1,
                   "MESSAGE unfinished 1 otherFamily 1 named 1 failed 1 opaque 1")
        self.check("browser", [self.start, self.app, *samples], 1, "unknown 5")
        for sample in samples:
            self.check("browser", [self.start, self.app, sample], 1, "unknown 1")

    def test_split_datagram(self):
        self.check("browser", [self.start, self.app,
            '21 sendto(7, ""..., 42, 0, NULL, 0 <unfinished ...>',
            '21 <... sendto resumed>) = 42'], 0, "connected 1")
        self.check("browser", [self.start, self.app,
            '21 sendto(7, ""..., 42, 0, <unfinished ...>',
            '21 <... sendto resumed>) = 42'], 1, "unknown 1")

    def test_address_comparisons_cannot_waive_a_peer(self):
        # Resolver values come from this fabricated file only. Include two
        # near misses so a prefix match cannot silently misattribute a call.
        with tempfile.TemporaryDirectory() as temp:
            config = Path(temp, "resolver")
            config.write_text("  nameserver 192.0.2.1\nsearch hidden.invalid\n")
            calls = [self.start, self.app]
            for addr in ("192.0.2.1", "192.0.2.10"):
                calls.append(self.app.replace("127.0.0.1", addr).replace("8080", "53"))
            for addr in ("2001:4860:4860::8888", "2001:db8::1"):
                calls.append(f'connect(7, {{sa_family=AF_INET6, sin6_port=htons(443), inet_pton(AF_INET6, "{addr}", &sin6_addr)}}, 28) = -1 ENETUNREACH')
            script = Path(__file__).with_name("runtime-observe.awk")
            result = subprocess.run(["awk", "-v", "role=browser", "-v", "resolverFile="+str(config),
                                     "-f", str(script)], input="\n".join(calls)+"\n", text=True, capture_output=True)
            self.assertEqual(result.returncode, 1, result.stdout)
            self.assertEqual(result.stderr, "")
            self.assertIn("resolverMatches 1 probeMatches 1", result.stdout)
            self.assertIn("otherPeer 4 batch 0 unknown 0", result.stdout)
            for value in ("192.0.", "2001:", "hidden"):
                self.assertNotIn(value, result.stdout)

    def test_missing_evidence_fails(self):
        self.check("browser", [self.start], 1, "application 0")
        self.check("browser", [self.app], 1, "sockets 0")
        self.check("database", [], 1, "sockets 0")
