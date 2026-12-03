"""Wait for one sealed native lifecycle, then collect and audit it locally."""

import argparse
import json
from pathlib import Path
import re
import subprocess
import time

from audit_native_one_owner_lifecycle import audit, read_sealed_report, require, verify_actor_profile
from collect_native_one_owner_lifecycle import collect, json_bytes, props, write_new
from native_terminal_unit_proof import INVOCATION


def wait_for_terminal(unit, invocation, timeout):
    deadline = time.monotonic()+timeout
    keys = ("ActiveState", "MainPID", "InvocationID", "NRestarts")
    cgroup = Path("/sys/fs/cgroup/system.slice")/unit
    while True:
        try:
            state = props(unit, keys)
        except subprocess.SubprocessError:
            state = None
        if state is not None:
            require(state["InvocationID"] in ("", invocation) and state["NRestarts"] == "0",
                    "native actor invocation changed while waiting")
            if state["ActiveState"] in ("inactive", "failed") and state["MainPID"] == "0" and not cgroup.exists():
                return
        remaining = deadline-time.monotonic()
        require(remaining > 0, "native actor has no verified terminal state by the observation deadline")
        time.sleep(min(15, remaining))


def observe(actor, evidence, action_sha, invocation, timeout):
    require(INVOCATION.fullmatch(invocation), "invalid native actor invocation")
    require(all(p.is_absolute() and p.resolve() == p and p.is_dir() for p in (actor, evidence))
            and not evidence.is_relative_to(actor) and not actor.is_relative_to(evidence),
            "native actor and observer need separate real directories")
    plan = read_sealed_report(actor/"action.json", action_sha)
    verify_actor_profile(plan)
    scope = re.fullmatch(r"/_go_sberdisk_rwtest_v151lifecycle_([0-9a-f]{16})", plan["scope"])
    require(scope and str(actor) == plan["parent"] == f"/var/lib/sberdav-v1-lifecycle1g-{scope[1]}-live",
            "wrong native actor directory")
    collection_path, acceptance_path = evidence/"collection.json", evidence/"acceptance.json"
    require(all(not p.exists() and not p.is_symlink() for p in (collection_path, acceptance_path)),
            "native observation already has results")
    unit = f"sberdav-one-owner-live1g-{scope[1]}.service"
    print(f"NATIVE_TERMINAL_OBSERVER_WAITING invocation={invocation}", flush=True)
    wait_for_terminal(unit, invocation, timeout)

    collected = collect(actor, action_sha, invocation)
    write_new(collection_path, json_bytes(collected))
    if not collected["terminal_success"]:
        return dict(terminal_success=False, collection_complete=True, acceptance_proved=False, invocation=invocation)
    acceptance = audit(actor, action_sha=action_sha, invocation=invocation,
                       review_sha=collected["review_sha256"], inventory_sha=collected["inventory_sha256"])
    write_new(acceptance_path, json_bytes(acceptance))
    return dict(terminal_success=True, collection_complete=True, acceptance_proved=True, invocation=invocation)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("actor", type=Path)
    parser.add_argument("evidence", type=Path)
    parser.add_argument("--action-sha", required=True)
    parser.add_argument("--invocation", required=True)
    parser.add_argument("--timeout", type=int, required=True, help="maximum seconds to observe the existing invocation")
    args = parser.parse_args()
    try:
        require(args.timeout > 0, "observation timeout must be positive")
        result = observe(args.actor, args.evidence, args.action_sha, args.invocation, args.timeout)
    except (OSError, ValueError, KeyError, TypeError, subprocess.SubprocessError) as error:
        parser.exit(1, f"NATIVE_TERMINAL_OBSERVER_FAILED: {type(error).__name__}: {error}\n")
    print(json.dumps(result, sort_keys=True), flush=True)


if __name__ == "__main__":
    main()
