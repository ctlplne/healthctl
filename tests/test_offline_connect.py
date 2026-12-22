"""Only aggregate synthetic syscall metadata. Nothing here opens a socket."""
import shutil
import subprocess
import unittest
from pathlib import Path


class TestOfflineConnect(unittest.TestCase):
    def counts(self, *lines):
        awk = shutil.which("awk")
        if not awk:
            self.fail("The offline observation tests require awk")
        script = Path(__file__).with_name("offline-connect.awk")
        result = subprocess.run([awk, "-f", str(script)], text=True,
                                input="\n".join(lines)+"\n", check=True,
                                capture_output=True)
        self.assertEqual(result.stderr, "")
        return result.stdout.strip()

    def test_known_peer_and_local_activity(self):
        self.assertEqual(self.counts(
            '10 connect(9, {sa_family=AF_INET, sin_port=htons(5432), sin_addr=inet_addr("127.0.0.1")}, 16 <unfinished ...>',
            '10 <... connect resumed>) = -1 EINPROGRESS',
            '14 connect(10, {sa_family=AF_UNIX, sun_path="..."}, 20) = -1 ENOENT',
            '17 sendto(19, ""..., 11, 0, NULL, 0) = 11',
            '17 --- SIGURG {si_signo=SIGURG} ---'), "1 1 1 0")

    def test_fail_closed_on_unexpected_peers_even_if_call_failed(self):
        self.assertEqual(self.counts(
            '10 connect(8, {sa_family=AF_INET, sin_port=htons(5432), sin_addr=inet_addr("192.0.2.1")}, 16) = -1 ENETUNREACH',
            '10 connect(8, {sa_family=AF_INET, sin_port=htons(53), sin_addr=inet_addr("127.0.0.1")}, 16) = -1 ECONNREFUSED',
            '21 sendto(6, ""..., 44, 0, {sa_family=AF_INET6}, 28) = -1 ENETUNREACH',
            '25 sendmmsg(8, [{msg_hdr={msg_name={sa_family=AF_UNIX}}}], 1, 0) = -1 ENETUNREACH',
            '26 sendmsg(8, {msg_name={sa_family=AF_INET}}, 0) = 3',
            '31 malformed'), "0 0 0 6")
