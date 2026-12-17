"""Independent local audit of an offline RC build; never contacts the provider."""
import argparse
import hashlib
import json
from pathlib import Path
import re
import stat
import struct
import sys

LEGACY_EXPECTED = {
    "bin/sberdisk-auth", "bin/sberdisk-chunkmerge",
    "bin/sberdisk-chunkfuse", "bin/rclone",
    "plugins-ro/librcloneplugin_backend_sberdisk.so",
    "plugins-rw-test/librcloneplugin_backend_sberdisk_rw_test.so",
}

ACCOUNT_ADDITIONS = {
    "bin/sberdisk-rwinspect",
    "plugins-rw-account/librcloneplugin_backend_sberdisk_rw.so",
}
EXPECTED = LEGACY_EXPECTED | ACCOUNT_ADDITIONS


def require(condition, message):
    if not condition:
        raise ValueError(message)


def regular(root, name):
    path = root
    for component in name.split("/"):
        path = path / component
        require(not path.is_symlink(), "symlink in artifact path: " + name)
    require(stat.S_ISREG(path.stat().st_mode), "not a regular file: " + name)
    return path


def digest(path):
    h = hashlib.sha256()
    with path.open("rb") as stream:
        for block in iter(lambda: stream.read(1024 * 1024), b""):
            h.update(block)
    return h.hexdigest()


def provider_names(root, group):
    data = json.loads(regular(root, "evidence/providers-" + group + ".json").read_bytes())
    require(isinstance(data, list), "provider list missing: " + group)
    require(all(isinstance(row, dict) and isinstance(row.get("Name"), str)
                for row in data), "malformed provider list: " + group)
    names = [row["Name"] for row in data]
    require(len(names) == len(set(names)), "duplicate provider registration")
    return set(names)


def audit(root):
    root = Path(root)
    require(root.is_dir() and not root.is_symlink(), "invalid artifact root")
    require(regular(root, "evidence/status.txt").read_text().strip()
            == "OFFLINE_RC_BUILD_PASS", "missing terminal build success")
    records = {}
    for line in regular(root, "SHA256SUMS").read_text().splitlines():
        m = re.fullmatch(r"([a-f0-9]{64})  ([a-zA-Z0-9_./-]+)", line)
        require(m is not None, "malformed checksum record")
        sha, name = m.groups()
        require(name in EXPECTED and name not in records, "unexpected or duplicate artifact")
        records[name] = sha
    require(set(records) == EXPECTED, "incomplete binary allowlist")
    for directory in ("bin", "plugins-ro", "plugins-rw-test", "plugins-rw-account"):
        folder = root / directory
        require(folder.is_dir() and not folder.is_symlink(), "invalid binary directory")
        require({directory + "/" + f.name for f in folder.iterdir()}
                == {x for x in EXPECTED if x.startswith(directory + "/")},
                "unexpected binary directory contents")
    for name, sha in records.items():
        path = regular(root, name)
        require(digest(path) == sha, "checksum mismatch: " + name)
        with path.open("rb") as stream:
            header = stream.read(64)
        require(len(header) == 64 and header[:6] == b"\x7fELF\x02\x01",
                "not a little-endian ELF64 binary: " + name)
        typ, machine = struct.unpack_from("<HH", header, 16)
        require(machine == 62 and typ in (2, 3)
                and (not name.endswith(".so") or typ == 3),
                "wrong ELF architecture/type: " + name)
        info = regular(root, "evidence/" + path.name + ".buildinfo.txt").read_text()
        require(info.splitlines()[0].endswith("go1.26.11"), "wrong Go toolchain: " + name)
        for setting in ("GOOS=linux", "GOARCH=amd64", "GOAMD64=v1",
                        "CGO_ENABLED=1", "-trimpath=true",
                        "-buildmode=" + ("plugin" if name.endswith(".so") else "exe")):
            require("\tbuild\t" + setting in info.splitlines(),
                    "missing build setting " + setting + ": " + name)
        if path.name == "rclone" or name.endswith(".so"):
            require("\tdep\tgithub.com/rclone/rclone\tv1.75.2\th1:0cqa6P3WmhGnu2NeOdZSetJnacpwCRtpsNbHOICqPk8=" in info.splitlines(),
                    "wrong rclone dependency: " + name)
        ldd = regular(root, "evidence/" + path.name + ".ldd.txt").read_text()
        require(ldd.strip() and "not found" not in ldd, "missing dependency evidence: " + name)
    ro, rw, account = "sberdisk", "sberdisk_rw_test", "sberdisk_rw"
    known = {ro, rw, account, "sberdisk_mockrw"}
    # The RW plugin imports the RO implementation to delegate reads.
    for group, expected in (("empty", set()), ("ro", {ro}), ("rw-test", {ro, rw}), ("rw-account", {ro, rw, account})):
        require(provider_names(root, group) & known == expected,
                "incorrect backend isolation: " + group)
    version = regular(root, "evidence/rclone-version.txt").read_text()
    # A custom host compiled without upstream release ldflags reports -DEV.
    # The exact dependency version and module checksum are verified above.
    require(version.splitlines()[0] in ("rclone v1.75.2", "rclone v1.75.2-DEV"),
            "wrong rclone version")
    events = {}
    for line in regular(root, "evidence/memory-events.txt").read_text().splitlines():
        key, value = line.split()
        require(key not in events and value.isdecimal(), "invalid cgroup counters")
        events[key] = int(value)
    require(all(events.get(k) == 0 for k in ("oom", "oom_kill", "oom_group_kill")),
            "OOM or missing counters")
    peak = int(regular(root, "evidence/memory-peak.txt").read_text().strip())
    require(peak > 0, "invalid memory peak")
    return {"passed": True, "artifacts": records, "memory_peak_bytes": peak,
            "memory_events": events, "production_accepted": False}


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("root", type=Path)
    args = parser.parse_args()
    try:
        result = audit(args.root)
    except (OSError, ValueError, IndexError, TypeError) as exc:
        print("OFFLINE_RC_AUDIT_FAIL: " + str(exc), file=sys.stderr)
        return 1
    print(json.dumps(result, indent=2, sort_keys=True))
    return 0


if __name__ == "__main__":
    sys.exit(main())
