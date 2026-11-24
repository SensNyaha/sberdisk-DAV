"""Exercise the RC archive boundary without building or loading binaries."""
import io
from pathlib import Path
import tarfile
import tempfile
import unittest
from unittest.mock import patch
import zipfile

import package_offline_rc as p


COMMIT = "a" * 40


class OfflineRCPackageTests(unittest.TestCase):
    def setUp(self):
        directory = tempfile.TemporaryDirectory()
        self.addCleanup(directory.cleanup)
        self.root = Path(directory.name)
        self.source = self.root / "source.tar"
        self.tar_member("source.go", b"package example\n")
        self.builder = self.root / "builder.sh"
        self.builder.write_bytes(b"#!/bin/sh\n")
        self.output = self.root / "candidate.zip"
        self.artifacts = {}
        for name in p.EXPECTED:
            path = self.root / name
            path.parent.mkdir(exist_ok=True)
            path.write_bytes(name.encode())
            self.artifacts[name] = p.digest(path)

    def tar_member(self, name, data):
        with tarfile.open(self.source, "w", format=tarfile.PAX_FORMAT,
                          pax_headers={"comment": COMMIT}) as archive:
            member = tarfile.TarInfo(name)
            member.size = len(data)
            archive.addfile(member, io.BytesIO(data))

    def build(self, output=None, source_sha=None):
        with patch.object(p, "audit", return_value={"artifacts": self.artifacts}):
            return p.build(self.root, self.source, source_sha or p.digest(self.source),
                           self.builder, p.digest(self.builder), COMMIT, output or self.output)

    def test_exact_contents_preserve_permissions_and_rebuild_byte_for_byte(self):
        home = self.root / "home"
        home.mkdir()
        (home / "token.json").write_text("synthetic runtime file", encoding="utf-8")
        first = self.build()
        second = self.build(self.root / "repeat.zip")
        self.assertEqual(first, p.verify(self.output))
        self.assertEqual(first, second)
        with zipfile.ZipFile(self.output) as archive:
            self.assertEqual(set(archive.namelist()), p.PAYLOAD | {p.MANIFEST})
            self.assertEqual(archive.getinfo("bin/rclone").external_attr >> 16 & 0o777, 0o755)
        with self.assertRaisesRegex(ValueError, "new ZIP"):
            self.build()
        self.assertEqual(p.digest(self.output), first["archive_sha256"])

    def test_unsealed_or_private_source_is_refused_before_output(self):
        with self.assertRaisesRegex(ValueError, "archive SHA-256 differs"):
            self.build(source_sha="b" * 64)
        for name, body, reason in (
            ("../private.txt", b"fixture", "unsafe"),
            ("examples/token.json", b"fixture", "private runtime filename"),
            ("examples/config.txt", b"-----BEGIN OPENSSH " + b"PRIVATE KEY-----", "credential signature"),
        ):
            with self.subTest(name=name):
                self.tar_member(name, body)
                with self.assertRaisesRegex(ValueError, reason):
                    self.build()
                self.assertFalse(self.output.exists())

    def test_changed_or_extra_member_is_rejected_by_the_standalone_verifier(self):
        self.build()
        changed = self.root / "changed.zip"
        with zipfile.ZipFile(self.output) as src, zipfile.ZipFile(changed, "w") as dst:
            for entry in src.infolist():
                body = src.read(entry)
                dst.writestr(entry, body + b"changed" if entry.filename == "bin/rclone" else body)
        with self.assertRaisesRegex(ValueError, "checksum mismatch"):
            p.verify(changed)
        with zipfile.ZipFile(self.output, "a") as archive:
            archive.writestr("home/token.json", "synthetic runtime file")
        with self.assertRaisesRegex(ValueError, "unexpected, duplicate or missing ZIP member"):
            p.verify(self.output)


if __name__ == "__main__":
    unittest.main()
