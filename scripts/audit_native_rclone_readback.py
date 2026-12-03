"""Verify one post-lifecycle rclone read and the original actor's sealed evidence."""

import argparse
import json
import os
from pathlib import Path
import re
import subprocess

from audit_native_one_owner_lifecycle import audit as audit_lifecycle
from audit_native_one_owner_lifecycle import HEX, read_sealed_report, require, sha
from collect_native_one_owner_lifecycle import KEYS, journal_bytes, props, terminal_state, verify_mount_absent
from native_terminal_unit_proof import verify_terminal_unit


def audit(actor, tools, action_sha, invocation):
    for path in (actor, tools, tools / "attempt"):
        require(path.is_absolute() and path.resolve() == path and path.is_dir(),
                "unsafe readback or actor directory")
    attempt = tools / "attempt"
    action_path = tools / "readback-action.json"
    action = read_sealed_report(action_path, action_sha)
    scope = re.fullmatch(r"/_go_sberdisk_rwtest_v151lifecycle_([0-9a-f]{16})", action["scope"])
    require(scope and action["mode"] == "native-rclone-copyto-read-only"
            and HEX.fullmatch(action["archive_sha256"]), "unexpected readback action")

    acceptance = read_sealed_report(tools / "terminal-acceptance.json", action["terminal_acceptance_sha256"])
    original = audit_lifecycle(actor, action_sha=acceptance["action_sha256"], invocation=acceptance["invocation"],
                               review_sha=acceptance["terminal_review_sha256"],
                               inventory_sha=acceptance["terminal_inventory_sha256"])
    require(all(original.get(key) == value for key, value in acceptance.items())
            and original["quota_window_verified"] is True, "original acceptance or inventory differs")
    final_id, size, checksum = (original[key] for key in ("final_provider_id", "final_bytes", "final_sha256"))
    before = original["ledger"]
    after = dict(before, ReservedBytes=before["ReservedBytes"] + size + 1,
                 AttemptedOps=before["AttemptedOps"] + 3)
    require(before["Scope"] == scope[0] and after["ReservedBytes"] <= before["MaximumBytes"]
            and after["AttemptedOps"] <= 50_000, "readback exceeds the original transfer budget")
    require(action == dict(mode="native-rclone-copyto-read-only", scope=scope[0], final_id=final_id,
                           final_bytes=size, final_sha256=checksum, archive_sha256=action["archive_sha256"],
                           terminal_acceptance_sha256=action["terminal_acceptance_sha256"],
                           ledger_before=before, ledger_with_readback_reservation=after,
                           maximum_payload_bytes=size + 1, maximum_commands=3, cloud_mutations=0),
            "readback intent differs from the original final or budget")

    unit = f"sberdav-rclone-readback-{scope[1]}.service"
    state = terminal_state(unit, attempt, invocation)
    with Path("/proc/self/mountinfo").open("rb") as stream:
        mounts = stream.read((16 << 20) + 1)
    require(len(mounts) <= 16 << 20, "mount namespace evidence oversized")
    verify_mount_absent(attempt, mounts)
    require(set(os.listdir(attempt)) == {"start.json", "result.json"}, "readback scratch or evidence differs")
    start_path, result_path = attempt / "start.json", attempt / "result.json"
    require(all(path.is_file() and not path.is_symlink() for path in (start_path, result_path)),
            "unsafe readback receipt")
    start_sha, result_sha = sha(start_path), sha(result_path)
    start = read_sealed_report(start_path, start_sha)
    result = read_sealed_report(result_path, result_sha)
    require(start == dict(action_sha256=action_sha, ledger=after, cloud_mutations=0),
            "readback reservation differs")
    require(result == dict(passed=True, action_sha256=action_sha, provider_id=final_id, file_bytes=size,
                           file_sha256=checksum, listings=2, copies=1, cloud_mutations=0,
                           reserved_ledger=after), "rclone full-file result differs")
    journal = journal_bytes(unit)
    proof = verify_terminal_unit(state, journal, unit, invocation, result, controller_field="passed")
    require(proof["success"] and proof["controller_bound"], "reader terminal result is unproven")
    require(props(unit, KEYS) == state and sha(action_path) == action_sha
            and sha(start_path) == start_sha and sha(result_path) == result_sha
            and set(os.listdir(attempt)) == {"start.json", "result.json"}, "reader evidence changed during audit")
    return dict(passed=True, local_evidence_only=True, action_sha256=action_sha, invocation=invocation,
                result_sha256=result_sha, final_provider_id=final_id, final_bytes=size, final_sha256=checksum,
                original_inventory_sha256=original["terminal_inventory_sha256"], ledger=after)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    for name in ("actor", "tools"):
        parser.add_argument(f"--{name}", required=True, type=Path)
    for name in ("action-sha256", "invocation"):
        parser.add_argument(f"--{name}", required=True)
    args = parser.parse_args()
    try:
        result = audit(args.actor, args.tools, args.action_sha256, args.invocation)
    except (OSError, ValueError, KeyError, TypeError, subprocess.SubprocessError) as error:
        parser.exit(1, f"Native rclone readback audit failed: {error}\n")
    print(json.dumps(result, sort_keys=True))


if __name__ == "__main__":
    main()
