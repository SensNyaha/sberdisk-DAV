"""Audit the native full read of an exact retained final and teardown."""

import argparse
import hashlib
import json
from pathlib import Path
import stat
import subprocess

from audit_native_one_owner_lifecycle import HEX, integer, read, require, sha
from collect_native_one_owner_lifecycle import KEYS, journal_bytes, props, terminal_state
from native_terminal_unit_proof import INVOCATION, UNIT_NAME, verify_terminal_unit


LEDGER = "state/transfer-budget.json"
MEMORY_EVENTS = {"low", "high", "max", "oom", "oom_kill", "oom_group_kill"}
CACHE_FIELDS = {"hits", "misses", "evictions", "entries", "bytes", "capacity"}


def non_budget_inventory(base):
    require(base.is_dir() and not base.is_symlink(), "unsafe evidence base")
    inventory = {}
    for name in ("state", "queue", "journal"):
        directory = base / name
        require(directory.is_dir() and not directory.is_symlink(), "unsafe evidence directory")
        for path in directory.rglob("*"):
            info = path.lstat()
            relative = path.relative_to(base).as_posix()
            if stat.S_ISDIR(info.st_mode):
                continue
            require(stat.S_ISREG(info.st_mode) and info.st_size <= 8 << 20, "unexpected evidence file")
            if relative != LEDGER:
                inventory[relative] = [info.st_size, sha(path)]
    data = json.dumps(inventory, sort_keys=True, separators=(",", ":")).encode()
    return len(inventory), hashlib.sha256(data).hexdigest()


def verify_read_result(plan, result, action_sha, ledger, inventory):
    require(plan["mode"] == "full-readonly-postpurge-kernel" and plan["cloud_mutations"] == 0 and
            result["action_sha256"] == action_sha and result["owner_sha256"] == plan["owner_sha256"] and
            result["cloud_mutations"] == 0 and result["pass_result"] is True and result["owner_exit"] == 0 and
            result["mount_absent"] is True, "cold reader result or identity differs")
    require(result["final_id"] == plan["final_id"] and result["read_proof"] ==
            {"bytes": plan["size"], "sha256": plan["sha256"], "erofs": True}, "full kernel read proof differs")
    require(result["evidence_except_budget_exact"] is True and
            inventory == (plan["non_budget_files"], plan["non_budget_inventory_sha256"]),
            "non-budget evidence differs")
    before = plan["ledger_before"]
    require(ledger == result["ledger"] and before.keys() == ledger.keys() and
            all(before[key] == ledger[key] for key in ("Version", "Scope", "MaximumBytes")), "ledger identity differs")
    reserved = ledger["ReservedBytes"] - before["ReservedBytes"]
    operations = ledger["AttemptedOps"] - before["AttemptedOps"]
    require(integer(reserved, plan["size"], plan["max_new_payload"]) and integer(operations, 1, plan["max_new_ops"]) and
            reserved == result["payload_reserved_bytes"] and operations == result["operations_reserved"],
            "cold read ledger delta differs")
    require(set(result["memory_events"]) == MEMORY_EVENTS and all(value == 0 for value in result["memory_events"].values()) and
            integer(result["memory_peak_bytes"], 1, plan["memory_max"]), "native memory or runtime evidence differs")
    cache = result["cache"]
    require(set(cache) == CACHE_FIELDS and cache["capacity"] == 16 << 20 and integer(cache["bytes"], 0, cache["capacity"]) and
            all(integer(cache[key], 0, 50000) for key in CACHE_FIELDS - {"bytes", "capacity"}), "cache counters differ")


def audit(base, tools, action_sha, unit, invocation):
    require(HEX.fullmatch(action_sha) and UNIT_NAME.fullmatch(unit) and INVOCATION.fullmatch(invocation),
            "invalid evidence pin")
    state = terminal_state(unit, base, invocation)
    action = tools / "action.json"
    plan = read(action)
    require(sha(action) == action_sha and sha(tools / "run.py") == plan["controller_sha256"] and
            sha(tools / "owner") == plan["owner_sha256"], "sealed runtime changed")
    result = read(tools / "result.json")
    journal = journal_bytes(unit)
    proof = verify_terminal_unit(state, journal, unit, invocation, controller=result)
    require(proof["success"] and proof["controller_bound"], "terminal result is not successful")
    verify_read_result(plan, result, action_sha, read(base / LEDGER), non_budget_inventory(base))
    require(props(unit, KEYS) == state, "reader status changed during audit")
    return {"action_sha256": action_sha, "invocation": invocation, "owner_sha256": plan["owner_sha256"],
            "journal_sha256": hashlib.sha256(journal).hexdigest(), "final_id": plan["final_id"],
            "full_kernel_read": result["read_proof"], "ledger": result["ledger"], "cache": result["cache"],
            "elapsed_seconds": result["elapsed_seconds"], "memory_peak_bytes": result["memory_peak_bytes"],
            "audit_provider_calls": 0}


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--base", required=True, type=Path)
    parser.add_argument("--tools", required=True, type=Path)
    for name in ("action-sha256", "unit", "invocation"):
        parser.add_argument(f"--{name}", required=True)
    args = parser.parse_args()
    try:
        report = audit(args.base, args.tools, args.action_sha256, args.unit, args.invocation)
    except (OSError, ValueError, KeyError, TypeError, subprocess.SubprocessError) as exc:
        parser.exit(1, f"Retained final read audit failed: {exc}\n")
    print(json.dumps(report, sort_keys=True))


if __name__ == "__main__":
    main()
