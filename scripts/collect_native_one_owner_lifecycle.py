"""One-use local collector for a finished native one-owner lifecycle.

No cloud API, no service changes, no token reads. It writes only three new
evidence files after terminal invocation, cgroup, mount and input checks.
Never run it as a new stock actor. The independent auditor decides acceptance.
"""
import argparse
import hashlib
import json
import os
from pathlib import Path
import re
import stat
import subprocess

from native_terminal_unit_proof import verify_terminal_unit

HEX = re.compile(r"[0-9a-f]{64}")
KEYS = ("LoadState", "ActiveState", "MainPID", "InvocationID", "Result",
        "ExecMainStatus", "NRestarts")
JOURNAL_FIELDS = ("MESSAGE,MESSAGE_ID,INVOCATION_ID,_SYSTEMD_INVOCATION_ID,UNIT,_SYSTEMD_UNIT,_PID,"
                  "EXIT_CODE,EXIT_STATUS,UNIT_RESULT")
OUTPUTS = ("terminal-journal.jsonl", "terminal-inventory.json", "terminal-review.json")


def require(ok, message):
    if not ok:
        raise ValueError(message)


def sha(path):
    with path.open("rb") as stream:
        return hashlib.file_digest(stream, "sha256").hexdigest()


def read(path):
    require(path.is_file() and not path.is_symlink(), "unsafe evidence path")
    return json.loads(path.read_bytes())


def props(unit, keys):
    args = ["systemctl", "show", unit]
    for key in keys:
        args += ["-p", key]
    return dict(line.split("=", 1) for line in subprocess.check_output(
        args, text=True, timeout=15).splitlines())


def verify_mount_absent(target, mountinfo):
    """Check the exact mount path and any mounts below it in this namespace."""
    require(target.is_absolute() and target.name and ".." not in target.parts,
            "invalid test mount path")
    root = os.fsencode(target.as_posix())
    for original, escaped in ((b"\\", br"\134"), (b" ", br"\040"),
                              (b"\t", br"\011"), (b"\n", br"\012")):
        root = root.replace(original, escaped)
    require(len(mountinfo) > 1 and mountinfo.endswith(b"\n"), "mount namespace evidence missing or incomplete")
    for line in mountinfo[:-1].split(b"\n"):
        fields = line.split(b" ")
        require(len(fields) >= 10 and fields[0].isdigit() and fields[1].isdigit()
                and fields[4].startswith(b"/") and b"-" in fields[6:],
                "invalid mount namespace evidence")
        mount = fields[4]
        require(mount != root and not mount.startswith(root + b"/"), "test mount remains")


def terminal_state(unit, base, invocation):
    state = props(unit, KEYS)
    require(state["MainPID"] == "0" and state["ActiveState"] in ("inactive", "failed")
            and state["NRestarts"] == "0"
            and state["InvocationID"] in ("", invocation), "unit is active or identity differs")
    require(not (Path("/sys/fs/cgroup/system.slice")/unit).exists(), "unit cgroup remains")
    target = base / "mnt"
    require(target.resolve() == target, "unsafe test mount path")
    with Path("/proc/self/mountinfo").open("rb") as stream:
        mounts = stream.read((16 << 20) + 1)
    require(len(mounts) <= 16 << 20, "mount namespace evidence oversized")
    verify_mount_absent(target, mounts)
    return state


def journal_bytes(unit, *, extra_fields=()):
    fields = ",".join((JOURNAL_FIELDS, *extra_fields))
    return subprocess.check_output(["journalctl", "-u", unit, "-o", "json", "--no-pager",
                                    "--output-fields="+fields], timeout=30)


def write_new(path, raw):
    fd = os.open(path, os.O_CREAT | os.O_EXCL | os.O_WRONLY, 0o600)
    with os.fdopen(fd, "wb") as stream:
        stream.write(raw)
        stream.flush()
        os.fsync(stream.fileno())


def json_bytes(value):
    return (json.dumps(value, sort_keys=True)+"\n").encode()


def verify_sealed_inputs(parent, tools, plan):
    runner = tools/"live-run.py"
    if not runner.exists() and not runner.is_symlink():
        runner = parent/"live-run.py"
    binaries = plan["binary_hashes"]
    require(set(binaries) == {"owner", "lifecycle.test"}, "sealed binary names differ")
    inputs = [(runner, plan["runner_sha256"]),
              (parent/"preflight-v3.json", plan["preflight_sha256"])]
    inputs.extend((tools/name, expected) for name, expected in binaries.items())
    require(all(path.is_file() and not path.is_symlink() and sha(path) == expected
                for path, expected in inputs), "sealed runtime input differs")
    if "quota_admission" in plan:
        from audit_native_one_owner_lifecycle import verify_one_owner_quota_admission
        verify_one_owner_quota_admission(parent, plan)


def checkpoint_inventory(parent, *, exclude=()):
    inventory = {}
    for folder, dirs, files in os.walk(parent, followlinks=False):
        for name in sorted(dirs+files):
            path = Path(folder)/name
            relative = path.relative_to(parent).as_posix()
            if relative in exclude:
                continue
            info = path.lstat()
            if stat.S_ISDIR(info.st_mode):
                inventory[relative] = {"directory":True}
            else:
                require(stat.S_ISREG(info.st_mode), "non-regular checkpoint file")
                digest = sha(path)
                after = path.lstat()
                require(os.path.samestat(info, after) and
                        (info.st_mode, info.st_size, info.st_mtime_ns, info.st_ctime_ns) ==
                        (after.st_mode, after.st_size, after.st_mtime_ns, after.st_ctime_ns),
                        "checkpoint file changed while hashing")
                inventory[relative] = {"bytes":info.st_size, "sha256":digest}
            require(len(inventory) < 99999, "inventory exceeds limit")
    return inventory


def collect(parent, action_sha, invocation):
    require(os.geteuid() == 0 and parent.is_dir() and not parent.is_symlink(),
            "private native root directory and root caller required")
    require(HEX.fullmatch(action_sha) and sha(parent/"action.json") == action_sha,
            "action seal differs")
    plan = read(parent/"action.json")
    match = re.fullmatch(r"/_go_sberdisk_rwtest_v151lifecycle_([0-9a-f]{16})", plan["scope"])
    require(match and re.fullmatch(r"[0-9a-f]{7,40}", plan["source_commit"]),
            "scope/build identity differs")
    suffix = match[1]
    require(str(parent) == plan["parent"] == "/var/lib/sberdav-v1-lifecycle1g-"+suffix+"-live",
            "wrong actor parent")
    unit = "sberdav-one-owner-live1g-"+suffix+".service"
    tools = Path("/var/lib/sberdav-one-owner-tools-"+plan["source_commit"]+"-"+suffix)
    base = parent/"large-automatic-lifecycle"
    state = terminal_state(unit, base, invocation)  # before inventory or writes
    require(all(not (parent/name).exists() and not (parent/name).is_symlink() for name in OUTPUTS),
            "terminal collection already exists or was interrupted")
    verify_sealed_inputs(parent, tools, plan)
    controller_path = parent/"controller-result.json"
    controller = read(controller_path) if controller_path.exists() else None
    raw = journal_bytes(unit)
    proof = verify_terminal_unit(state, raw, unit, invocation, controller)
    inventory = checkpoint_inventory(parent)
    ledger = read(base/"state"/"transfer-budget.json")
    require(ledger["Scope"] == plan["scope"] and ledger["MaximumBytes"] == plan["payload_ceiling"]
            and plan["prepaid_external_observer_bytes"] <= ledger["ReservedBytes"] <= plan["payload_ceiling"]
            and plan["prepaid_external_observer_ops"] <= ledger["AttemptedOps"] <= plan["maximum_transfer_operations"],
            "ledger outside sealed plan")
    manifests = list((base/"state"/"volumes").glob("*/manifest.json"))
    require(len(manifests) == 1, "unexpected manifest count")
    manifest = read(manifests[0])
    records = manifest.get("Records") or []
    require(len(records) <= 6144, "stage count exceeds profile")
    stage = manifests[0].parent/"stage"
    stage_bytes = 0
    for record in records:
        path = stage/("record-%020d.bin" % record["Seq"])
        require(path.stat().st_size == record["Length"] and sha(path) == record["SHA256"],
                "staged record differs")
        stage_bytes += record["Length"]
    refs = list((manifest.get("Blocks") or {}).values()) + list(manifest.get("Retired") or [])
    require(len(refs) <= plan["max_source_objects"] and len({r["Key"] for r in refs}) == len(refs),
            "duplicate or excessive source references")
    for ref in refs:
        full = plan["scope"]+"/"+ref["Key"]
        pd = hashlib.sha256(("sberdisk-sandbox-upload-v1\0"+plan["scope"]+"\0"+full).encode()).hexdigest()
        candidates = list((base/"journal").glob(pd+"-*.upload-owned"))
        require(len(candidates) == 1, "missing or ambiguous source receipt")
        receipt = read(candidates[0])
        require(receipt["version"] == 1 and receipt["pathDigest"] == pd
                and receipt["fileId"] > 0 and receipt["fileBytes"] == manifest["BlockBytes"]
                and receipt["sourceSha256"] == ref["SHA256"]
                and candidates[0].name == f'{pd}-{receipt["fileId"]}.upload-owned',
                "source receipt identity differs")
    # Repeat terminal identity and absence after potentially long local hashing.
    state = terminal_state(unit, base, invocation)
    raw = journal_bytes(unit)
    proof = verify_terminal_unit(state, raw, unit, invocation, controller)
    raw_sha = hashlib.sha256(raw).hexdigest()
    inventory[OUTPUTS[0]] = {"bytes":len(raw), "sha256":raw_sha}
    review = dict(unit=state, action_sha256=action_sha, scope=plan["scope"],
        terminal_journal_sha256=raw_sha, journal_proof=proof, cgroup_absent=True, mount_absent=True,
        ledger=ledger, files=len(inventory), staged_records=len(records), verified_staged_bytes=stage_bytes,
        source_refs=len(refs), source_receipts_proved_locally=len(refs),
        final_present=manifest.get("Final") is not None,
        sdk_upload_receipts=len(list((base/"journal").glob("*.upload-owned"))),
        sdk_pending=len(list((base/"journal").glob("*.pending"))),
        gc_transactions=len(list((base/"queue").glob("gc-tx-*.json"))),
        purge_transactions=len(list((base/"queue").glob("purge-tx-*.json"))),
        controller_result=controller,
        production=props("sberdav-mount.service", ("ActiveState","MainPID","NRestarts")))
    for name,data in zip(OUTPUTS,(raw,json_bytes(inventory),json_bytes(review))):
        write_new(parent/name,data)
    fd = os.open(parent, os.O_RDONLY | os.O_DIRECTORY)
    try:
        os.fsync(fd)
    finally:
        os.close(fd)
    return dict(collection_complete=True, terminal_success=proof["success"],
        acceptance_proved=False, mutation_authorized=False,
        review_sha256=sha(parent/OUTPUTS[2]), inventory_sha256=sha(parent/OUTPUTS[1]),
        journal_sha256=raw_sha, invocation=invocation)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("parent", type=Path)
    parser.add_argument("--action-sha", required=True)
    parser.add_argument("--invocation", required=True)
    args = parser.parse_args()
    try:
        result = collect(args.parent, args.action_sha, args.invocation)
    except (ValueError, KeyError, TypeError, OSError, subprocess.SubprocessError) as exc:
        parser.exit(1, f"COLLECTION_REFUSED: {type(exc).__name__}: {exc}\n")
    print(json.dumps(result,sort_keys=True))


if __name__ == "__main__":
    main()
