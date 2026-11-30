"""Read-only VPS audit of the retained 1 GiB Transmission lifecycle."""

import argparse
import json
from pathlib import Path
import re
import subprocess

from audit_native_one_owner_lifecycle import (
    BLOCK, BUDGET, FINAL_KEY, FINAL_SHA, HEX, SIZE, digest, integer, one, read,
    require, sha, source_map, verify_lifecycle_files,
)
from collect_native_one_owner_lifecycle import journal_bytes, props
from native_terminal_unit_proof import INVOCATION, STARTED


RUN = "retained-lifecycle-resume-01"
INITIAL_SOURCES = 591
MEMORY_MAX = 1536 << 20
FINISH = re.compile(
    r".*RETAINED_LARGE_ONE_OWNER_FINAL_GC_PURGE_COLD_PASS "
    r"bytes=(\d+) sources=(\d+) seed_bytes=(\d+)"
)
TEST = "TestRetainedLargeAutomaticLifecycle1GiBRealProvider"


def verify_terminal(state, raw, unit, invocation):
    require(state["ActiveState"] == "active" and state["SubState"] == "exited"
            and state["InvocationID"] == invocation and state["MainPID"] == "0"
            and state["Result"] == "success" and state["ExecMainStatus"] == "0"
            and state["ExecMainCode"] == "1" and state["NRestarts"] == "0"
            and re.fullmatch(r"[1-9][0-9]*", state["ExecMainPID"]),
            "retained test has no successful terminal exit")
    require(0 < len(raw) <= 16 << 20, "journal missing or oversized")
    rows = [json.loads(line) for line in raw.splitlines() if line.strip()]
    manager = [(i, row) for i, row in enumerate(rows) if row.get("UNIT") == unit]
    actor = [(i, row) for i, row in enumerate(rows) if row.get("_SYSTEMD_UNIT") == unit]
    require(len(manager) == 1 and manager[0][1].get("MESSAGE_ID") == STARTED
            and manager[0][1].get("_PID") == "1"
            and manager[0][1].get("_SYSTEMD_UNIT") == "init.scope"
            and manager[0][1].get("INVOCATION_ID") == invocation
            and manager[0][1].get("MESSAGE", "").startswith("Started "+unit+" - ")
            and actor and all(i > manager[0][0]
                and row.get("_SYSTEMD_INVOCATION_ID") == invocation for i, row in actor),
            "journal does not prove a single retained invocation")
    boots = {row.get("_BOOT_ID", "") for _, row in manager+actor}
    require(len(boots) == 1 and INVOCATION.fullmatch(next(iter(boots))),
            "journal crosses boot identity")
    messages = [row.get("MESSAGE", "") for _, row in actor
                if row.get("_PID") == state["ExecMainPID"]]
    starts = [i for i, msg in enumerate(messages) if msg == "=== RUN   "+TEST]
    ends = [i for i, msg in enumerate(messages) if msg.startswith("--- PASS: "+TEST+" (")]
    exits = [i for i, msg in enumerate(messages) if msg == "PASS"]
    markers = [(i, m) for i, msg in enumerate(messages) if (m := FINISH.fullmatch(msg))]
    require(len(starts) == len(ends) == len(exits) == len(markers) == 1
            and starts[0] < markers[0][0] < ends[0] < exits[0]
            and not any(msg.startswith(("--- FAIL", "FAIL")) for msg in messages),
            "Go test journal lacks a single ordered PASS")
    return tuple(int(value) for value in markers[0][1].groups())


def verify_retained_files(copy, original, plan, original_manifest_sha, original_ledger_sha, marker):
    scope = plan["Scope"]
    original_path = one((original/"state/volumes").glob("*/manifest.json"), "original manifest count")
    original_ledger = original/"state/transfer-budget.json"
    require(sha(original_path) == original_manifest_sha and sha(original_ledger) == original_ledger_sha,
            "frozen original checkpoint changed")
    old = read(original_path)
    before = read(original_ledger)
    require(before["Scope"] == scope and before["MaximumBytes"] == BUDGET
            and 0 < before["ReservedBytes"] <= plan["ReservedBytes"] < BUDGET
            and 0 < before["AttemptedOps"] <= plan["AttemptedOps"] < 50000,
            "retained plan lost original accounting")
    work = copy/RUN
    result = read(work/"result.json")
    proof = read(work/"source-proof.json")
    budget = read(copy/"state/transfer-budget.json")
    require(budget == result["ledger"] and budget["Version"] == 1 and budget["Scope"] == scope
            and budget["MaximumBytes"] == BUDGET
            and integer(budget["ReservedBytes"], plan["ReservedBytes"], BUDGET)
            and integer(budget["AttemptedOps"], plan["AttemptedOps"], 50000),
            "retained ledger differs or was reset")
    require(all(result[k] is True for k in ("retained_checkpoint", "real_provider",
                "normal_sdk_full_sha", "cold_full_kernel_sha", "cold_erofs", "old_fd"))
            and (result["file_bytes"], result["source_objects"], result["seed_bytes"]) == marker
            and result["file_bytes"] == SIZE and result["sha256"] == FINAL_SHA
            and integer(result["seed_bytes"], 1, plan["MaximumSeedBytes"])
            and integer(int(result["memory_peak_bytes"]), 1, MEMORY_MAX)
            and result["initial_source_bytes"] == INITIAL_SOURCES*BLOCK
            and result["quota_delta_used_bytes"] == SIZE-INITIAL_SOURCES*BLOCK
            and proof["scope"] == scope and proof["info_hash"] == plan["InfoHash"]
            and proof["final_key"] == FINAL_KEY and proof["final_sha256"] == FINAL_SHA
            and HEX.fullmatch(proof["manifest_sha256"])
            and proof["manifest_sha256"] == result["prepublication_manifest_sha256"],
            "retained final, quota or source proof differs")
    refs = list((old.get("Blocks") or {}).values()) + (old.get("Retired") or []) + [old["Pending"]]
    frozen = {ref["Key"]: ref["SHA256"] for ref in refs}
    require(len(frozen) == len(refs) == INITIAL_SOURCES and old["Final"] is None,
            "frozen source inventory differs")
    sources = source_map(proof["sources"], old["VolumeID"], scope)
    for key, source_sha in frozen.items():
        require(key in sources and sources[key]["SHA256"] == source_sha,
                "retained result lost an original source")
        path_digest = digest("sberdisk-sandbox-upload-v1\0" + scope + "\0" + scope + "/" + key)
        file_id = sources[key]["Identity"]["ID"]
        receipt = Path("journal") / f"{path_digest}-{file_id}.upload-owned"
        require(read(original/receipt) == read(copy/receipt), "original source receipt changed")
    for rel, plan_key in (("claim-audit-result.json", "ClaimAuditSHA256"),
                          ("kernel-read-v2-result.json", "KernelReadSHA256")):
        require(sha(copy/rel) == plan[plan_key], "original read-only proof changed")
    return {**verify_lifecycle_files(copy, scope, proof["sources"], result),
            "ledger": budget, "seed_bytes": result["seed_bytes"],
            "memory_peak_bytes": int(result["memory_peak_bytes"])}


def audit(plan_path, *, plan_sha, binary_sha, owner, invocation, original_manifest_sha, original_ledger_sha):
    require(all(HEX.fullmatch(value) for value in
                (plan_sha, binary_sha, original_manifest_sha, original_ledger_sha))
            and INVOCATION.fullmatch(invocation) and sha(plan_path) == plan_sha, "launch seals differ")
    plan = read(plan_path)
    match = re.fullmatch(r"/_go_sberdisk_rwtest_v151lifecycle_([0-9a-f]{8})[0-9a-f]{8}", plan["Scope"])
    require(match is not None and plan["Version"] == 1
            and integer(plan["MaximumSeedBytes"], 64 << 20, 1 << 30),
            "unexpected retained profile")
    unit = "sberdav-retained-live1g-"+match[1]+".service"
    keys = ("ActiveState", "SubState", "InvocationID", "MainPID", "Result", "ExecMainStatus",
            "ExecMainCode", "ExecMainPID", "NRestarts", "ControlGroup", "MemoryMax", "MemorySwapMax",
            "CPUQuotaPerSecUSec")
    state = props(unit, keys)
    marker = verify_terminal(state, journal_bytes(unit), unit, invocation)
    require(state["MemoryMax"] == str(MEMORY_MAX) and state["MemorySwapMax"] == "0"
            and state["CPUQuotaPerSecUSec"] == "1s"
            and sha(plan_path.parent/"retained-lifecycle.test") == binary_sha
            and sha(owner) == plan["OwnerSHA256"], "retained runtime seals differ")
    copy, original = Path(plan["WorkingCopy"]), Path(plan["Base"])
    require(not copy.samefile(original), "checkpoint paths are still bound")
    for path in (copy, original):
        require(subprocess.run(["mountpoint", "-q", str(path/"mnt")], timeout=10).returncode == 32,
                "test mount remains or cannot be checked")
    group = Path("/sys/fs/cgroup/system.slice")/unit
    if group.exists():
        require("populated 0" in (group/"cgroup.events").read_text().splitlines(),
                "retained service still has processes")
    details = verify_retained_files(copy, original, plan, original_manifest_sha, original_ledger_sha, marker)
    require(props(unit, keys) == state, "unit changed during audit")
    return {"passed": True, "invocation": invocation, "plan_sha256": plan_sha, **details}


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("plan", type=Path)
    parser.add_argument("--owner", required=True, type=Path)
    for flag in ("plan-sha", "binary-sha", "invocation", "original-manifest-sha", "original-ledger-sha"):
        parser.add_argument("--"+flag, required=True)
    args = vars(parser.parse_args())
    plan = args.pop("plan")
    try:
        result = audit(plan, **args)
    except (ValueError, KeyError, TypeError, OSError, subprocess.SubprocessError) as exc:
        parser.exit(1, f"RETAINED_AUDIT_REFUSED: {type(exc).__name__}: {exc}\n")
    print(json.dumps(result, sort_keys=True))


if __name__ == "__main__":
    main()
