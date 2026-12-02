"""Verify that a native provider writer has released its quota window."""

import argparse
import json
from pathlib import Path
import re
import subprocess

from audit_native_one_owner_lifecycle import integer, verify_quota_snapshot
from audit_native_shared_staging import audit as audit_shared_staging, read_sealed_report
from collect_native_one_owner_lifecycle import (
    HEX, journal_bytes, read, require, sha, terminal_state, verify_sealed_inputs,
)
from native_terminal_unit_proof import INVOCATION, verify_terminal_unit


WRITER_UNITS = ("sberdav-one-owner-live1g-*.service",
                "sberdav-shared-endurance-*.service",
                "sberdav-large-owned-????????????????.service")


def require_no_managed_writers():
    active = subprocess.check_output(
        ["systemctl", "list-units", "--type=service", "--plain", "--no-legend", "--no-pager",
         "--state=active,activating,reloading,deactivating", *WRITER_UNITS],
        text=True, timeout=15)
    require(not active.strip(), "a managed provider writer still holds the quota window")


def review_failed_quota(parent, plan, controller, proof, review_path, review_sha):
    require(HEX.fullmatch(review_sha) and sha(review_path) == review_sha,
            "failed predecessor quota review seal differs")
    observation = read(review_path)
    terminal = read(parent / "terminal-review.json")
    before = read(parent / "preflight-v3.json")
    base = parent / "large-automatic-lifecycle"
    source_path = base / "prepublication-sources.json"
    sources = read(source_path)
    count = len(sources["sources"])
    source_bytes = count * plan["block_bytes"]
    require(terminal["journal_proof"] == proof and terminal["controller_result"] == controller
            and terminal["action_sha256"] == controller["action_sha256"]
            and terminal["scope"] == plan["scope"]
            and read(base / "state" / "transfer-budget.json") == terminal["ledger"] == controller["ledger"]
            and terminal["mount_absent"] is True and terminal["cgroup_absent"] is True
            and terminal["source_refs"] == terminal["source_receipts_proved_locally"] ==
            terminal["sdk_upload_receipts"] == count
            and terminal["sdk_pending"] == 1 and terminal["final_present"] is True
            and terminal["gc_transactions"] == terminal["purge_transactions"] == 0
            and 0 < count <= plan["max_source_objects"] and sources["source_bytes"] == source_bytes
            and sources["sha256"] == plan["expected_sha256"],
            "failed predecessor retained evidence differs")
    limit = plan["file_bytes"]
    first, last = observation["quota_before"], observation["quota_after"]
    verify_quota_snapshot(first)
    verify_quota_snapshot(last)
    available = last["AvailableBytes"]
    expected_gets = 6 + (count+99)//100
    require(observation["scope"] == plan["scope"] == before["scope"]
            and observation["terminal_source_proof_sha256"] == sha(source_path)
            and observation["sources_identity_size_matched"] == count
            and observation["retained_source_bytes"] == source_bytes
            and observation["whole_empty_final_listings"] == 2
            and integer(observation["final_folder_id"], 1, (1 << 63)-1)
            and observation["unresolved_final_bytes"] == limit
            and observation["unknown_post_replay"] is False
            and integer(observation["logical_metadata_gets"], expected_gets, expected_gets)
            and integer(observation["mutations"], 0, 0) and integer(observation["payload_bytes"], 0, 0)
            and first == last and observation["quota_stable"] is True
            and observation["source_bytes_explain_initial_drift"] is True
            and observation["prior_available_bytes"] == before["available_bytes"]
            and before["available_bytes"] - available == observation["prior_available_decrease"] == source_bytes
            and sha(review_path) == review_sha, "failed predecessor quota does not match retained sources")
    return dict(review_sha256=review_sha, available_bytes=available, unresolved_bytes=limit)


def check_quota_window(parent, action_sha, invocation, failed_review=None):
    require(HEX.fullmatch(action_sha) and INVOCATION.fullmatch(invocation),
            "invalid predecessor action or invocation seal")
    action_path = parent / "action.json"
    plan = read(action_path)
    require(sha(action_path) == action_sha, "predecessor action seal differs")
    scope = re.fullmatch(r"/_go_sberdisk_rwtest_v151lifecycle_([0-9a-f]{16})", plan["scope"])
    require(scope and re.fullmatch(r"[0-9a-f]{7,40}", plan["source_commit"]),
            "invalid predecessor scope or source revision")
    suffix = scope[1]
    require(parent.as_posix() == plan["parent"] == "/var/lib/sberdav-v1-lifecycle1g-" + suffix + "-live",
            "predecessor runtime directory differs")
    unit = "sberdav-one-owner-live1g-" + suffix + ".service"
    base = parent / "large-automatic-lifecycle"
    state = terminal_state(unit, base, invocation)
    require_no_managed_writers()

    tools = Path("/var/lib/sberdav-one-owner-tools-" + plan["source_commit"] + "-" + suffix)
    verify_sealed_inputs(parent, tools, plan)
    controller_path = parent / "controller-result.json"
    controller = read(controller_path)
    proof = verify_terminal_unit(state, journal_bytes(unit), unit, invocation, controller)
    require(proof["controller_bound"] is True
            and controller["action_sha256"] == action_sha
            and controller["source_commit"] == plan["source_commit"]
            and controller["mount_absent"] is True and type(controller["test_exit"]) is int,
            "predecessor needs a separate quota disposition")

    disposition = {}
    if proof["success"] is True:
        require(failed_review is None and controller["pass_result"] is True
                and controller["test_exit"] == 0, "predecessor needs a separate quota disposition")
    else:
        require(failed_review is not None and controller["pass_result"] is False
                and controller["test_exit"] != 0, "predecessor needs a separate quota disposition")
        disposition["accounted_failure"] = review_failed_quota(parent, plan, controller, proof, *failed_review)

    controller_sha = sha(controller_path)
    require(terminal_state(unit, base, invocation) == state
            and read(controller_path) == controller and sha(controller_path) == controller_sha
            and sha(action_path) == action_sha, "predecessor evidence changed during review")
    require_no_managed_writers()
    return dict(local_quota_window_clear=True, unit=unit, invocation=invocation,
                action_sha256=action_sha, controller_sha256=controller_sha, **disposition)


def check_shared_quota_window(parent, action_sha, invocation):
    require(HEX.fullmatch(action_sha) and INVOCATION.fullmatch(invocation),
            "invalid predecessor action or invocation seal")
    require_no_managed_writers()
    plan = read_sealed_report(parent / "action.json", action_sha)
    proof = audit_shared_staging(parent, action_sha, invocation)
    preflight = read_sealed_report(parent / "preflight.json", plan["preflight_sha256"])
    available, retained = preflight["available_bytes"], proof["quota_used_delta"]
    require(integer(available, 1, (1 << 63)-1) and integer(retained, 1, available),
            "retained data exceeds the shared predecessor quota baseline")
    require_no_managed_writers()
    return dict(local_quota_window_clear=True, unit=proof["unit"], invocation=invocation,
                action_sha256=action_sha, controller_sha256=proof["controller_result_sha256"],
                preflight_available_bytes=available, retained_bytes=retained,
                expected_available_bytes=available-retained)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("parent", type=Path)
    parser.add_argument("--action-sha", required=True)
    parser.add_argument("--invocation", required=True)
    parser.add_argument("--failed-quota-review", type=Path)
    parser.add_argument("--failed-quota-review-sha")
    parser.add_argument("--shared", action="store_true", help="verify a completed native two-client predecessor")
    args = parser.parse_args()
    try:
        require(bool(args.failed_quota_review) == bool(args.failed_quota_review_sha),
                "failed quota review path and seal must be provided together")
        failed_review = (args.failed_quota_review, args.failed_quota_review_sha) if args.failed_quota_review else None
        if args.shared:
            require(failed_review is None, "a failed shared predecessor needs a separate quota disposition")
            result = check_shared_quota_window(args.parent, args.action_sha, args.invocation)
        else:
            result = check_quota_window(args.parent, args.action_sha, args.invocation, failed_review)
    except (OSError, KeyError, TypeError, ValueError, subprocess.SubprocessError) as error:
        parser.exit(1, f"QUOTA_WINDOW_REFUSED: {error}\n")
    print(json.dumps(result, sort_keys=True))


if __name__ == "__main__":
    main()
