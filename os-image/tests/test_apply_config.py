import json
import os
import pathlib
import stat
import subprocess
import tempfile
import unittest

SCRIPT = pathlib.Path(__file__).resolve().parents[1] / "stage-torgate/01-torgate-system/files/usr/local/sbin/torgate-apply-config"


def make_mock_bin(mock_dir: pathlib.Path) -> None:
    wg = mock_dir / "wg"
    wg.write_text(
        """#!/usr/bin/env python3
import sys
cmd = sys.argv[1]
if cmd == "genkey":
    print("mock_priv_key_0123456789abcdef0123456789ab=")
elif cmd == "pubkey":
    _ = sys.stdin.read()
    print("mock_pub_key_0123456789abcdef0123456789abc=")
else:
    sys.exit(1)
""",
        encoding="utf-8",
    )
    wg.chmod(0o755)

    openssl = mock_dir / "openssl"
    openssl.write_text(
        """#!/usr/bin/env python3
import pathlib, sys
args = sys.argv[1:]
if args and args[0] == "req":
    for i, a in enumerate(args):
        if a in ("-keyout", "-out") and i + 1 < len(args):
            pathlib.Path(args[i + 1]).write_text("MOCK-PEM\\n", encoding="utf-8")
elif args and args[0] == "x509":
    print("sha256 Fingerprint=AA:BB:CC:DD:EE:FF")
else:
    sys.exit(1)
""",
        encoding="utf-8",
    )
    openssl.chmod(0o755)

    qrencode = mock_dir / "qrencode"
    qrencode.write_text(
        """#!/usr/bin/env python3
import sys
_ = sys.stdin.buffer.read()
sys.stdout.buffer.write(b"\\x89PNG\\r\\n\\x1a\\nMOCKQR")
""",
        encoding="utf-8",
    )
    qrencode.chmod(0o755)

    torgate = mock_dir / "tor-gate"
    torgate.write_text(
        """#!/usr/bin/env python3
import sys
if sys.argv[1:] == ["hash-password"]:
    pw = sys.stdin.read()
    assert len(pw) >= 12
    print("pbkdf2-250k:00112233445566778899aabbccddeeff:deadbeef")
else:
    sys.exit(1)
""",
        encoding="utf-8",
    )
    torgate.chmod(0o755)


class ApplyConfigTests(unittest.TestCase):
    def setUp(self) -> None:
        self.tmp = tempfile.TemporaryDirectory()
        self.root = pathlib.Path(self.tmp.name) / "rootfs"
        self.root.mkdir(parents=True)
        self.mock_bin = pathlib.Path(self.tmp.name) / "bin"
        self.mock_bin.mkdir(parents=True)
        make_mock_bin(self.mock_bin)
        self.env = os.environ.copy()
        self.env["PATH"] = f"{self.mock_bin}:{self.env['PATH']}"
        self.env["TG_ROOT"] = str(self.root)
        self.env["TG_BIN_TORGATE"] = str(self.mock_bin / "tor-gate")
        self.env["TG_SKIP_CHOWN"] = "1"

    def tearDown(self) -> None:
        self.tmp.cleanup()

    def run_apply(self, payload: dict) -> subprocess.CompletedProcess:
        return subprocess.run(
            ["python3", str(SCRIPT)],
            input=json.dumps(payload),
            text=True,
            capture_output=True,
            env=self.env,
        )

    def test_lan_duckdns_provisioning_and_idempotency(self) -> None:
        res = self.run_apply({
            "mode": "lan",
            "endpoint_mode": "duckdns",
            "duckdns_domain": "meu-pi.duckdns.org",
            "duckdns_token": "12345678-abcd-ef01-234567",
            "wg_port": 51900,
            "admin_port": 51821,
            "admin_password": "SenhaSuperForte123!",
            "wifi_country": "BR",
        })
        self.assertEqual(res.returncode, 0, res.stderr)
        data = json.loads(res.stdout)
        self.assertEqual(data["tls_fingerprint_sha256"], "AA:BB:CC:DD:EE:FF")
        self.assertEqual(data["wg_port"], 51900)
        self.assertEqual(data["admin_port"], 51821)
        self.assertIn("Endpoint = meu-pi.duckdns.org:51900", data["vpn_profile"])
        self.assertIn("Endpoint = meu-pi.duckdns.org:51821", data["admin_profile"])

        wg0 = self.root / "etc/wireguard/wg0.conf"
        self.assertTrue(wg0.exists())
        self.assertEqual(stat.S_IMODE(wg0.stat().st_mode), 0o600)

        duck = self.root / "etc/torwg/duckdns.env"
        self.assertTrue(duck.exists())
        self.assertIn("DUCKDNS_DOMAIN=meu-pi", duck.read_text(encoding="utf-8"))

        cfg_env = (self.root / "etc/torwg/config.env").read_text(encoding="utf-8")
        self.assertIn("ENDPOINT=meu-pi.duckdns.org", cfg_env)
        self.assertIn("PORT=51900", cfg_env)

        self.assertEqual((self.root / "etc/tor-gate/peers.json").read_text(encoding="utf-8"), "[]\n")
        self.assertTrue((self.root / "etc/tor-gate/.provisioned").exists())

        # Second invocation must refuse
        res2 = self.run_apply({
            "mode": "lan",
            "endpoint_mode": "duckdns",
            "duckdns_domain": "meu-pi",
            "duckdns_token": "12345678-abcd-ef01-234567",
            "wg_port": 51900,
            "admin_port": 51821,
            "admin_password": "SenhaSuperForte123!",
        })
        self.assertNotEqual(res2.returncode, 0)

    def test_hotspot_wifi_and_custom_ports(self) -> None:
        res = self.run_apply({
            "mode": "hotspot",
            "endpoint_mode": "custom",
            "custom_endpoint": "vpn.example.org",
            "wg_port": 51950,
            "admin_port": 51850,
            "admin_password": "SenhaSuperForte123!",
            "wifi_ssid": "CasaNet",
            "wifi_password": "wifi-password-123",
            "wifi_country": "BR",
        })
        self.assertEqual(res.returncode, 0, res.stderr)
        nm_file = self.root / "etc/NetworkManager/system-connections/torgate-wifi.nmconnection"
        self.assertTrue(nm_file.exists())
        self.assertEqual(stat.S_IMODE(nm_file.stat().st_mode), 0o600)
        nm_text = nm_file.read_text(encoding="utf-8")
        self.assertIn("ssid=CasaNet", nm_text)
        self.assertIn("psk=wifi-password-123", nm_text)
        self.assertFalse((self.root / "etc/torwg/duckdns.env").exists())

        regdom = (self.root / "etc/modprobe.d/torgate-regdom.conf").read_text(encoding="utf-8")
        self.assertIn("ieee80211_regdom=BR", regdom)

    def test_rejects_invalid_inputs(self) -> None:
        bad_cases = [
            {
                "mode": "lan",
                "endpoint_mode": "duckdns",
                "duckdns_domain": "bad;domain",
                "duckdns_token": "12345678-abcd-ef01-234567",
                "wg_port": 51900,
                "admin_port": 51821,
                "admin_password": "SenhaSuperForte123!",
            },
            {
                "mode": "hotspot",
                "endpoint_mode": "custom",
                "custom_endpoint": "203.0.113.10",
                "wg_port": 51900,
                "admin_port": 51900,
                "admin_password": "SenhaSuperForte123!",
                "wifi_ssid": "CasaNet",
            },
            {
                "mode": "hotspot",
                "endpoint_mode": "custom",
                "custom_endpoint": "203.0.113.10",
                "wg_port": 51900,
                "admin_port": 51821,
                "admin_password": "SenhaSuperForte123!",
                "wifi_ssid": "",
            },
        ]
        for payload in bad_cases:
            res = self.run_apply(payload)
            self.assertNotEqual(res.returncode, 0)
            self.assertFalse((self.root / "etc/tor-gate/.provisioned").exists())


if __name__ == "__main__":
    unittest.main()
