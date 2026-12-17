"""Package, verify and stage the internal Linux RC without network or credentials."""
import argparse
import hashlib
import json
import os
from pathlib import Path, PurePosixPath
import re
import shutil
import stat
import sys
import tarfile
import tempfile
import zipfile

from audit_offline_rc_build import ACCOUNT_ADDITIONS, EXPECTED, LEGACY_EXPECTED, audit, digest, regular, require


SOURCE = "source.tar"
BUILDER = "build_offline_rc.sh"
README = "README.txt"
MANIFEST = "manifest.json"
PAYLOAD = EXPECTED | {SOURCE, BUILDER, README}
RO_PAYLOAD = {"bin/rclone", "plugins-ro/librcloneplugin_backend_sberdisk.so"}
LEGACY_PAYLOAD = LEGACY_EXPECTED | {SOURCE, BUILDER, README}
RW_PAYLOAD = ACCOUNT_ADDITIONS | {"bin/rclone"}
LEGACY_READ_ME = b"""go-sberdisk-DAV internal Linux/amd64 release candidate

The source archive is a sealed Git snapshot. The separate build script
reproduces the audited Linux build with Go 1.26.11, CGO and warmed module
caches. See docs/OFFLINE_RC_BUILD.md in the repository for the build and
audit environment.

Use plugins-ro for normal rclone SberDisk reads. plugins-rw-test contains
a separate experimental backend for dedicated test scopes. The ChunkFUSE
binary provides the guarded torrent storage path.

Real provider and target-host acceptance are separate from the offline
binary build. This archive is for internal release testing.
"""
READ_ME = b"""go-sberdisk-DAV Linux/amd64 build

Use the paired bin/rclone and exactly one plugin directory:
  plugins-ro         read-only backend sberdisk (safe default)
  plugins-rw-account account read/write backend sberdisk_rw, account_rw=true
  plugins-rw-test    isolated legacy test backend for a dedicated cloud folder

See docs/ACCOUNT_RW_CANDIDATE.md in the sealed source for opt-in, persistent
cache and journal, and rollback. Replacements retain backups, are not atomic,
and do not have POSIX filesystem semantics. Do not mix plugin directories.
Offline reproducibility does not substitute for target-host acceptance.
"""
PRIVATE_CONTENT = re.compile(
    rb"-----BEGIN (?:RSA |EC |DSA |OPENSSH |ENCRYPTED )?PRIVATE KEY-----|"
    rb"\beyJ[A-Za-z0-9_-]{16,}\.[A-Za-z0-9_-]{24,}\.[A-Za-z0-9_-]{24,}\b"
)
PRIVATE_DIRS = {".git", ".codex", ".aws", ".ssh", "dist"}
PRIVATE_NAMES = {
    ".env", ".netrc", "token", "token.json", "credentials", "credentials.json",
    "id_rsa", "id_dsa", "id_ecdsa", "id_ed25519",
}
MAX_SOURCE_MEMBER_BYTES = 16 << 20
MAX_SOURCE_BYTES = 64 << 20
MAX_PACKAGE_BYTES = 512 << 20
MAX_ZIP_MEMBER_BYTES = 256 << 20
MAX_ZIP_UNCOMPRESSED_BYTES = 1 << 30


def is_hex(value, length):
    return isinstance(value, str) and len(value) == length and re.fullmatch(r"[a-f0-9]+", value)


def inspect_source(stream):
    seen = set()
    count = 0
    source_bytes = 0
    with tarfile.open(fileobj=stream, mode="r:") as archive:
        for member in archive:
            path = PurePosixPath(member.name)
            require(not path.is_absolute() and str(path) == member.name and ".." not in path.parts
                    and "\\" not in member.name and ":" not in member.name
                    and path.parts and not any(part.casefold() in PRIVATE_DIRS for part in path.parts)
                    and member.name.casefold() not in seen,
                    "unsafe or duplicate path in source archive")
            seen.add(member.name.casefold())
            require(member.isdir() or member.isfile(), "non-regular member in source archive")
            if member.isfile():
                require(0 <= member.size <= MAX_SOURCE_MEMBER_BYTES,
                        "source archive member exceeds size limit")
                source_bytes += member.size
                require(source_bytes <= MAX_SOURCE_BYTES,
                        "source archive exceeds uncompressed size limit")
                require(path.suffix.casefold() not in {".env", ".pem", ".key", ".pfx", ".p12", ".har"}
                        and path.name.casefold() not in PRIVATE_NAMES,
                        "private runtime filename in source archive")
                require(PRIVATE_CONTENT.search(archive.extractfile(member).read()) is None,
                        "credential signature in source archive")
                count += 1
        commit = archive.pax_headers.get("comment")
    require(is_hex(commit, 40) and count > 0, "missing Git source identity")
    return commit, count


def mode(name):
    return stat.S_IFREG | (0o755 if name.startswith("bin/") or name == BUILDER else 0o644)


def zip_entry(name):
    entry = zipfile.ZipInfo(name)
    entry.create_system = 3
    entry.external_attr = mode(name) << 16
    entry.compress_type = zipfile.ZIP_DEFLATED
    return entry


def hash_stream(stream):
    sha = hashlib.sha256()
    for block in iter(lambda: stream.read(1 << 20), b""):
        sha.update(block)
    return sha.hexdigest()


def verify_members(archive):
    entries = archive.infolist()
    names = {e.filename for e in entries}
    require(len(entries) == len(names) and names in (LEGACY_PAYLOAD | {MANIFEST}, PAYLOAD | {MANIFEST}),
            "unexpected, duplicate or missing ZIP member")
    uncompressed = 0
    for info in entries:
        require(info.create_system == 3 and info.external_attr >> 16 == mode(info.filename),
                "unexpected ZIP file type or permissions")
        require(0 <= info.file_size <= MAX_ZIP_MEMBER_BYTES,
                "ZIP member exceeds uncompressed size limit")
        uncompressed += info.file_size
        require(uncompressed <= MAX_ZIP_UNCOMPRESSED_BYTES,
                "ZIP exceeds uncompressed size limit")
    require(archive.getinfo(MANIFEST).file_size <= 16384, "oversized ZIP manifest")
    manifest = json.loads(archive.read(MANIFEST))
    version = manifest["version"]
    expected, instructions = ((LEGACY_PAYLOAD, LEGACY_READ_ME) if version == 1 else (PAYLOAD, READ_ME))
    require(type(version) is int and version in (1, 2) and names == expected | {MANIFEST}
            and manifest["target"] == "linux/amd64" and manifest["production_accepted"] is False
            and set(manifest["files"]) == expected,
            "unexpected ZIP manifest contract")
    for name, sha in manifest["files"].items():
        require(is_hex(sha, 64), "malformed ZIP checksum")
        with archive.open(name) as stream:
            require(hash_stream(stream) == sha, "ZIP checksum mismatch: " + name)
    with archive.open(SOURCE) as stream:
        commit, source_files = inspect_source(stream)
    require(commit == manifest["source_commit"] and source_files == manifest["source_files"],
            "ZIP source identity differs from manifest")
    require(archive.read(README) == instructions, "unexpected package instructions")
    return manifest


def verify(package):
    with package.open("rb") as source:
        check_package_file(source)
        with zipfile.ZipFile(source) as archive:
            manifest = verify_members(archive)
            source.seek(0)
            return {"passed": True, "archive_sha256": hash_stream(source), "manifest": manifest}


def check_package_file(source):
    info = os.fstat(source.fileno())
    require(stat.S_ISREG(info.st_mode) and info.st_size <= MAX_PACKAGE_BYTES,
            "ZIP is not a regular file or exceeds package size limit")


def sync_directory(path):
    fd = os.open(path, os.O_DIRECTORY | os.O_RDONLY)
    try:
        os.fsync(fd)
    finally:
        os.close(fd)


def stage_ro(package, archive_sha, releases):
    return stage_release(package, archive_sha, releases, RO_PAYLOAD)


def stage_rw(package, archive_sha, releases):
    return stage_release(package, archive_sha, releases, RW_PAYLOAD)


def stage_release(package, archive_sha, releases, payload):
    require(sys.platform == "linux", "release staging requires Linux")
    import fcntl

    require(is_hex(archive_sha, 64), "malformed expected ZIP checksum")
    require(releases.is_absolute() and releases == releases.resolve(), "releases directory must be an absolute real path")
    fd = os.open(releases, os.O_DIRECTORY | os.O_NOFOLLOW | os.O_RDONLY)
    try:
        info = os.fstat(fd)
        require(info.st_uid == os.geteuid() and not info.st_mode & 0o022,
                "releases directory must be owned by the installer and private to writes")
        fcntl.flock(fd, fcntl.LOCK_EX)
        with package.open("rb") as source:
            check_package_file(source)
            require(hash_stream(source) == archive_sha, "ZIP checksum differs")
            with zipfile.ZipFile(source) as archive:
                manifest = verify_members(archive)
                commit = manifest["source_commit"]
                target = releases / commit
                require(not os.path.lexists(target), "release already staged")
                require(payload <= set(manifest["files"]), "archive does not contain selected mount mode")
                files = {name: manifest["files"][name] for name in sorted(payload)}
                proof = {"source_commit": commit, "archive_sha256": archive_sha, "files": files}
                with tempfile.TemporaryDirectory(prefix=".stage-mount-", dir=releases) as work:
                    staged = Path(work)
                    for name, expected in files.items():
                        path = staged / name
                        path.parent.mkdir(mode=0o755, exist_ok=True)
                        path.parent.chmod(0o755)
                        with archive.open(name) as src, path.open("xb") as dst:
                            shutil.copyfileobj(src, dst, length=1 << 20)
                            os.fchmod(dst.fileno(), mode(name) & 0o777)
                            dst.flush()
                            os.fsync(dst.fileno())
                        require(digest(path) == expected, "staged file checksum differs: " + name)
                        sync_directory(path.parent)
                    with (staged / "release.json").open("x", encoding="utf-8") as dst:
                        json.dump(proof, dst, indent=2, sort_keys=True)
                        dst.write("\n")
                        os.fchmod(dst.fileno(), 0o644)
                        dst.flush()
                        os.fsync(dst.fileno())
                    staged.chmod(0o755)
                    sync_directory(staged)
                    os.rename(staged, target)
                    os.fsync(fd)
                return {"passed": True, "release": str(target), **proof}
    finally:
        os.close(fd)


def build(root, source, source_sha, builder, builder_sha, commit, output):
    require(output.suffix.lower() == ".zip" and not output.exists(), "output must be a new ZIP")
    require(is_hex(source_sha, 64) and digest(source) == source_sha, "source archive SHA-256 differs")
    require(is_hex(builder_sha, 64) and digest(builder) == builder_sha, "build script SHA-256 differs")
    with source.open("rb") as stream:
        actual_commit, count = inspect_source(stream)
    require(actual_commit == commit, "source archive Git commit differs")
    records = audit(root)["artifacts"]
    payload = {name: regular(root, name) for name in records}
    payload.update({SOURCE: source, BUILDER: builder})
    manifest = {"version": 2, "target": "linux/amd64", "source_commit": commit, "source_files": count,
                "production_accepted": False,
                "files": dict(records, **{SOURCE: source_sha, BUILDER: builder_sha,
                                          README: hashlib.sha256(READ_ME).hexdigest()})}
    fd, temporary = tempfile.mkstemp(prefix=".sberdisk-rc-", suffix=".zip", dir=output.parent)
    os.close(fd)
    tmp = Path(temporary)
    try:
        with zipfile.ZipFile(tmp, "w") as archive:
            for name, path in sorted(payload.items()):
                with path.open("rb") as src, archive.open(zip_entry(name), "w") as dst:
                    shutil.copyfileobj(src, dst, length=1 << 20)
            archive.writestr(zip_entry(README), READ_ME)
            archive.writestr(zip_entry(MANIFEST), json.dumps(manifest, indent=2, sort_keys=True) + "\n")
        with tmp.open("r+b") as durable:
            os.fsync(durable.fileno())
        report = verify(tmp)
        os.link(tmp, output)
    finally:
        tmp.unlink()
    return report


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    commands = parser.add_subparsers(dest="command", required=True)
    create = commands.add_parser("build")
    for option in ("root", "source", "builder", "output"):
        create.add_argument("--" + option, required=True, type=Path)
    for option in ("source-sha256", "builder-sha256", "commit"):
        create.add_argument("--" + option, required=True)
    commands.add_parser("verify").add_argument("archive", type=Path)
    for mount_mode in ("stage-ro", "stage-rw"):
        stage = commands.add_parser(mount_mode, help="stage the verified host and selected plugin; do not activate it")
        stage.add_argument("archive", type=Path)
        stage.add_argument("--archive-sha256", required=True)
        stage.add_argument("--releases-dir", required=True, type=Path)
    args = parser.parse_args()
    try:
        if args.command == "build":
            report = build(args.root, args.source, args.source_sha256, args.builder,
                           args.builder_sha256, args.commit, args.output)
        elif args.command == "verify":
            report = verify(args.archive)
        else:
            stage_fn = stage_rw if args.command == "stage-rw" else stage_ro
            report = stage_fn(args.archive, args.archive_sha256, args.releases_dir)
    except (OSError, ValueError, KeyError, TypeError, IndexError, tarfile.TarError, zipfile.BadZipFile) as exc:
        print("OFFLINE_RC_PACKAGE_FAILED " + str(exc), file=sys.stderr)
        return 1
    print(json.dumps(report, indent=2, sort_keys=True))
    return 0


if __name__ == "__main__":
    sys.exit(main())
