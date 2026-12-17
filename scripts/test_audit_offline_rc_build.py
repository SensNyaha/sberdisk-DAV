"""Offline RC artifact evidence mutation tests; synthetic files, no provider."""
import hashlib
import json
from pathlib import Path
import struct
import tempfile
import unittest

from audit_offline_rc_build import EXPECTED, audit


class OfflineRCBuildAuditTests(unittest.TestCase):
    def setUp(self):
        self.temp = tempfile.TemporaryDirectory()
        self.addCleanup(self.temp.cleanup)
        self.root = Path(self.temp.name)
        for directory in ("bin", "plugins-ro", "plugins-rw-test", "plugins-rw-account", "evidence"):
            (self.root / directory).mkdir()
        rows = []
        for name in sorted(EXPECTED):
            p = self.root / name
            header = bytearray(64)
            header[:6] = b"\x7fELF\x02\x01"
            struct.pack_into("<HH", header, 16, 3 if name.endswith(".so") else 2, 62)
            p.write_bytes(header)
            rows.append(hashlib.sha256(header).hexdigest() + "  " + name)
            info = p.name + ": go1.26.11\n"
            for setting in ("GOOS=linux", "GOARCH=amd64", "GOAMD64=v1",
                            "CGO_ENABLED=1", "-trimpath=true",
                            "-buildmode=" + ("plugin" if name.endswith(".so") else "exe")):
                info += "\tbuild\t" + setting + "\n"
            if p.name == "rclone" or name.endswith(".so"):
                info += "\tdep\tgithub.com/rclone/rclone\tv1.75.2\th1:0cqa6P3WmhGnu2NeOdZSetJnacpwCRtpsNbHOICqPk8=\n"
            self.put("evidence/" + p.name + ".buildinfo.txt", info)
            self.put("evidence/" + p.name + ".ldd.txt", "libc.so.6 => /lib/libc.so.6\n")
        self.put("SHA256SUMS", "\n".join(rows) + "\n")
        self.put("evidence/status.txt", "OFFLINE_RC_BUILD_PASS\n")
        self.put("evidence/rclone-version.txt", "rclone v1.75.2\n")
        self.put("evidence/memory-peak.txt", "12345678\n")
        self.put("evidence/memory-events.txt", "max 0\noom 0\noom_kill 0\noom_group_kill 0\n")
        self.providers("empty", ["local"])
        self.providers("ro", ["local", "sberdisk"])
        self.providers("rw-test", ["local", "sberdisk", "sberdisk_rw_test"])
        self.providers("rw-account", ["local", "sberdisk", "sberdisk_rw_test", "sberdisk_rw"])

    def put(self, path, text):
        (self.root / path).write_text(text, encoding="utf-8")

    def providers(self, group, names):
        self.put("evidence/providers-" + group + ".json",
                 json.dumps([{"Name": name} for name in names]))

    def test_valid(self):
        report = audit(self.root)
        self.assertTrue(report["passed"])
        self.assertFalse(report["production_accepted"])
        self.assertEqual(set(report["artifacts"]), EXPECTED)

    def test_changed_binary(self):
        with (self.root / "bin/rclone").open("ab") as f:
            f.write(b"corruption")
        with self.assertRaisesRegex(ValueError, "checksum mismatch"):
            audit(self.root)

    def test_unexpected_binary(self):
        self.put("plugins-ro/unknown.so", "unexpected")
        with self.assertRaisesRegex(ValueError, "unexpected binary directory"):
            audit(self.root)

    def test_manifest_traversal(self):
        with (self.root / "SHA256SUMS").open("a") as f:
            f.write("0" * 64 + "  ../token.json\n")
        with self.assertRaisesRegex(ValueError, "unexpected or duplicate"):
            audit(self.root)

    def test_missing_terminal_status(self):
        self.put("evidence/status.txt", "BUILD_IN_PROGRESS")
        with self.assertRaisesRegex(ValueError, "terminal build"):
            audit(self.root)

    def test_rw_in_ro(self):
        self.providers("ro", ["local", "sberdisk", "sberdisk_rw_test"])
        with self.assertRaisesRegex(ValueError, "backend isolation"):
            audit(self.root)

    def test_account_rw_is_only_in_its_own_plugin_dir(self):
        for group, other in (("empty", []), ("ro", ["sberdisk"]), ("rw-test", ["sberdisk", "sberdisk_rw_test"])):
            with self.subTest(group=group):
                self.providers(group, [*other, "sberdisk_rw"])
                with self.assertRaisesRegex(ValueError, "backend isolation"):
                    audit(self.root)
                self.providers(group, other)
        self.providers("rw-account", ["sberdisk", "sberdisk_rw_test"])
        with self.assertRaisesRegex(ValueError, "backend isolation"):
            audit(self.root)

    def test_rw_missing_ro_delegate(self):
        self.providers("rw-test", ["local", "sberdisk_rw_test"])
        with self.assertRaisesRegex(ValueError, "backend isolation"):
            audit(self.root)

    def test_host_embeds_backend(self):
        self.providers("empty", ["local", "sberdisk"])
        with self.assertRaisesRegex(ValueError, "backend isolation"):
            audit(self.root)

    def test_duplicate_registration(self):
        self.providers("ro", ["local", "sberdisk", "sberdisk"])
        with self.assertRaisesRegex(ValueError, "duplicate provider"):
            audit(self.root)

    def test_missing_oom_counter(self):
        self.put("evidence/memory-events.txt", "oom 0\noom_kill 0\n")
        with self.assertRaisesRegex(ValueError, "OOM or missing"):
            audit(self.root)

    def test_oom(self):
        self.put("evidence/memory-events.txt", "oom 1\noom_kill 0\noom_group_kill 0\n")
        with self.assertRaisesRegex(ValueError, "OOM or missing"):
            audit(self.root)

    def test_custom_host_dev_version(self):
        self.put("evidence/rclone-version.txt", "rclone v1.75.2-DEV\n")
        self.assertTrue(audit(self.root)["passed"])

    def test_wrong_rclone_dependency(self):
        name = "evidence/rclone.buildinfo.txt"
        self.put(name, (self.root / name).read_text().replace("v1.75.2", "v1.75.3"))
        with self.assertRaisesRegex(ValueError, "wrong rclone dependency"):
            audit(self.root)

    def test_wrong_toolchain(self):
        self.put("evidence/rclone.buildinfo.txt", "rclone: go1.26.9\n")
        with self.assertRaisesRegex(ValueError, "wrong Go toolchain"):
            audit(self.root)


if __name__ == "__main__":
    unittest.main()
