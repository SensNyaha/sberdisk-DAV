"""Exercise the RC archive boundary without building or loading binaries."""
import hashlib
import io
import json
from pathlib import Path
import stat
import sys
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
        self.tar_members([(name, data)])

    def tar_members(self, members):
        with tarfile.open(self.source, "w", format=tarfile.PAX_FORMAT,
                          pax_headers={"comment": COMMIT}) as archive:
            for name, data in members:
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

    def test_legacy_readonly_package_still_verifies(self):
        self.build()
        old_zip = self.root / "v1.0-format.zip"
        with zipfile.ZipFile(self.output) as source, zipfile.ZipFile(old_zip, "w") as legacy:
            manifest = json.loads(source.read(p.MANIFEST))
            manifest["version"] = 1
            for name in p.ACCOUNT_ADDITIONS:
                del manifest["files"][name]
            manifest["files"][p.README] = hashlib.sha256(p.LEGACY_READ_ME).hexdigest()
            for name in p.LEGACY_PAYLOAD:
                legacy.writestr(p.zip_entry(name), p.LEGACY_READ_ME if name == p.README else source.read(name))
            legacy.writestr(p.zip_entry(p.MANIFEST), json.dumps(manifest))
        self.assertEqual(p.verify(old_zip)["manifest"]["version"], 1)
        if sys.platform == "linux":
            target = self.root / "legacy-stage"
            target.mkdir()
            with self.assertRaisesRegex(ValueError, "does not contain selected mount mode"):
                p.stage_rw(old_zip, p.digest(old_zip), target)
            self.assertEqual(list(target.iterdir()), [])

    @unittest.skipUnless(sys.platform == "linux", "native Linux release staging")
    def test_stage_rw_keeps_exact_release_pair_and_inspector(self):
        report = self.build()
        releases = self.root / "rw-releases"
        releases.mkdir(mode=0o700)
        staged = p.stage_rw(self.output, report["archive_sha256"], releases)
        self.assertEqual(set(staged["files"]), p.RW_PAYLOAD)
        self.assertEqual(set(staged["files"].values()), {self.artifacts[name] for name in p.RW_PAYLOAD})
        self.assertFalse((releases / "current").exists())
        self.assertEqual({x.relative_to(releases / COMMIT).as_posix()
                          for x in (releases / COMMIT).rglob("*") if x.is_file()}, p.RW_PAYLOAD | {"release.json"})

    def test_unsealed_or_private_source_is_refused_before_output(self):
        with self.assertRaisesRegex(ValueError, "archive SHA-256 differs"):
            self.build(source_sha="b" * 64)
        for name, body, reason in (
            ("../private.txt", b"fixture", "unsafe"),
            ("examples/token.json", b"fixture", "private runtime filename"),
            ("examples/.ssh/config", b"fixture", "unsafe"),
            ("examples/id_ed25519", b"opaque private material", "private runtime filename"),
            ("examples/config.txt", b"-----BEGIN OPENSSH " + b"PRIVATE KEY-----", "credential signature"),
            ("examples/access.txt",
             b"eyJ" + b"abcdefghijklmnop." + b"abcdefghijklmnopqrstuvwx." + b"abcdefghijklmnopqrstuvwx",
             "credential signature"),
        ):
            with self.subTest(name=name):
                self.tar_member(name, body)
                with self.assertRaisesRegex(ValueError, reason):
                    self.build()
                self.assertFalse(self.output.exists())

    def test_source_archive_member_and_total_sizes_are_bounded(self):
        with patch.object(p, "MAX_SOURCE_MEMBER_BYTES", 8):
            self.tar_member("large.bin", b"x" * 9)
            with self.assertRaisesRegex(ValueError, "member exceeds size limit"):
                self.build()
        self.assertFalse(self.output.exists())

        with patch.object(p, "MAX_SOURCE_BYTES", 8):
            self.tar_members([("one.bin", b"12345"), ("two.bin", b"6789")])
            with self.assertRaisesRegex(ValueError, "uncompressed size limit"):
                self.build()
        self.assertFalse(self.output.exists())

    def test_zip_package_member_total_and_container_sizes_are_bounded(self):
        self.build()
        with patch.object(p, "MAX_ZIP_MEMBER_BYTES", 8):
            with self.assertRaisesRegex(ValueError, "member exceeds uncompressed size limit"):
                p.verify(self.output)
        with patch.object(p, "MAX_ZIP_UNCOMPRESSED_BYTES", 8):
            with self.assertRaisesRegex(ValueError, "ZIP exceeds uncompressed size limit"):
                p.verify(self.output)
        with patch.object(p, "MAX_PACKAGE_BYTES", self.output.stat().st_size - 1):
            with patch.object(p.zipfile, "ZipFile", side_effect=AssertionError("ZIP parsed before size check")):
                with self.assertRaisesRegex(ValueError, "package size limit"):
                    p.verify(self.output)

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

    @unittest.skipUnless(sys.platform == "linux", "native Linux release staging")
    def test_stage_ro_keeps_the_release_pair_and_existing_installation(self):
        report = self.build()
        releases = self.root / "releases"
        releases.mkdir(mode=0o700)
        previous = releases / ("b" * 40)
        previous.mkdir()
        current = releases / "current"
        current.symlink_to(previous)
        candidate = releases / COMMIT

        with self.assertRaisesRegex(ValueError, "ZIP checksum differs"):
            p.stage_ro(self.output, "b" * 64, releases)
        self.assertFalse(candidate.exists())
        staged = p.stage_ro(self.output, report["archive_sha256"], releases)
        self.assertEqual(staged["release"], str(candidate))
        self.assertEqual(set(staged["files"]), p.RO_PAYLOAD)
        self.assertEqual({item.relative_to(candidate).as_posix() for item in candidate.rglob("*")
                          if item.is_file()}, p.RO_PAYLOAD | {"release.json"})
        for name in p.RO_PAYLOAD:
            path = candidate / name
            self.assertEqual(p.digest(path), self.artifacts[name])
            self.assertEqual(stat.S_IMODE(path.stat().st_mode), p.mode(name) & 0o777)
        with self.assertRaisesRegex(ValueError, "already staged"):
            p.stage_ro(self.output, report["archive_sha256"], releases)
        self.assertEqual(current.resolve(), previous)
        self.assertEqual(set(releases.iterdir()), {previous, current, candidate})

    @unittest.skipUnless(sys.platform == "linux", "native Linux release staging")
    def test_stage_ro_does_not_publish_a_partial_pair(self):
        report = self.build()
        releases = self.root / "releases"
        releases.mkdir(mode=0o700)
        with patch.object(p.os, "fchmod", side_effect=OSError("injected staging failure")):
            with self.assertRaisesRegex(OSError, "injected staging failure"):
                p.stage_ro(self.output, report["archive_sha256"], releases)
        self.assertEqual(list(releases.iterdir()), [])


if __name__ == "__main__":
    unittest.main()
