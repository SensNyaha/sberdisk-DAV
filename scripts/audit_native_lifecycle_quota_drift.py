"""Verify completed effects when the sealed native actor failed its capacity check."""

import argparse
import json
import os
from pathlib import Path
import re

from audit_native_one_owner_lifecycle import (
    BASE, EVENTS, FINAL_SHA, SIZE, integer, one, read, require, sha, verify_lifecycle_receipts,
    verify_lifecycle_snapshot, verify_one_owner_quota_admission, verify_prepublication_manifest,
    verify_quota_snapshot,
)


def verify_failure_log(raw, ledger):
    test = rb"TestLargeOrdinaryAutomaticLifecycle1GiBRealProvider"
    expected_failures = [rb"--- FAIL: " + test]
    failures = re.findall(rb"^[ \t]*--- FAIL: [^ \r\n]+", raw, re.MULTILINE)
    require(failures == expected_failures, "original test failure differs")
    cold = list(re.finditer(rb"^[ \t]*large_automatic_lifecycle_test\.go:\d+: LARGE_LIFECYCLE_SPEND phase="
                            rb"cold_complete reserved=(\d+) attempts=(\d+)\r?$", raw, re.MULTILINE))
    quota = list(re.finditer(rb"^[ \t]*large_automatic_lifecycle_test\.go:\d+: "
                             rb"whole lifecycle quota must retain only final\r?$", raw, re.MULTILINE))
    require(len(cold) == len(quota) == 1 and cold[0].end() < quota[0].start()
            and raw.find(expected_failures[0]) > quota[0].end(), "cold checkpoint or quota failure missing")
    require(tuple(map(int, cold[0].groups())) == (ledger["ReservedBytes"], ledger["AttemptedOps"]),
            "terminal spend differs from the cold checkpoint")


def verify_drift_quota(initial, terminal, purge_after, expected_delta):
    for quota in (initial, terminal):
        verify_quota_snapshot(quota)
    require(type(expected_delta) is int and expected_delta != 0
            and terminal["TotalBytes"] - initial["TotalBytes"] == expected_delta
            and terminal == purge_after and terminal["UsedBytes"] - initial["UsedBytes"] == SIZE,
            "capacity drift or net-used quota differs")


def audit(root, *, action_sha, invocation, review_sha, inventory_sha, capacity_delta):
    action, review, controller, proof = verify_lifecycle_snapshot(
        root, action_sha=action_sha, invocation=invocation, review_sha=review_sha, inventory_sha=inventory_sha)
    require(proof["success"] is False and proof["controller_bound"] is True
            and controller["pass_result"] is False and integer(controller["test_exit"], 1, 1)
            and controller["action_sha256"] == action_sha and controller["source_commit"] == action["source_commit"]
            and controller["mount_absent"] is True and controller["unknown_post_replay"] is False
            and set(controller["memory_events"]) == EVENTS
            and all(integer(value, 0, 0) for value in controller["memory_events"].values())
            and integer(controller["memory_peak_bytes"], 1, 2 << 30), "original failure envelope differs")
    base = root / BASE
    ledger = read(base/"state"/"transfer-budget.json")
    require(ledger == review["ledger"] == controller["ledger"]
            and ledger["Version"] == 1 and ledger["Scope"] == action["scope"]
            and ledger["MaximumBytes"] == action["payload_ceiling"]
            and integer(ledger["ReservedBytes"], action["prepaid_external_observer_bytes"], action["payload_ceiling"])
            and integer(ledger["AttemptedOps"], action["prepaid_external_observer_ops"], action["maximum_transfer_operations"]),
            "original failure ledger differs")
    require(not os.path.lexists(base/"result.json"), "unexpected original success result")
    with (root/"live.log").open("rb") as stream:
        log = stream.read((16 << 20) + 1)
    require(len(log) <= 16 << 20, "original actor log oversized")
    verify_failure_log(log, ledger)

    pre = read(base/"prepublication-sources.json")
    effects, volume, sources, purge_after = verify_lifecycle_receipts(base, action["scope"], pre["sources"])
    queue = base/"queue"
    gc = read(one(queue.glob("gc-tx-*.json"), "GC transaction missing"))
    purge = read(one(queue.glob("purge-tx-*.json"), "purge transaction missing"))
    purge_policy_path = base/"purge-policy.json"
    purge_policy = read(purge_policy_path)
    require(gc["OwnedPolicySHA256"] == sha(base/"gc-policy.json") == purge_policy["GCPolicySHA256"]
            and purge["Scoped"] == dict(Version=1, GCPlanSHA256=gc["PlanSHA256"], PolicySHA256=sha(purge_policy_path)),
            "original owned cleanup policies differ")
    require(pre["sha256"] == FINAL_SHA and pre["source_bytes"] == effects["source_bytes"],
            "original source proof differs")
    verify_prepublication_manifest(base, volume, sources, dict(prepublication_manifest_recorded=True))
    initial, terminal = read(base/"quota-before.json"), read(base/"quota-after.json")
    require(verify_one_owner_quota_admission(root, action) == initial["AvailableBytes"],
            "initial quota differs from the sealed admission")
    verify_drift_quota(initial, terminal, purge_after, capacity_delta)
    require(review["sdk_upload_receipts"] == effects["source_objects"] + 1
            and review["sdk_pending"] == review["source_refs"] == review["staged_records"] == 0
            and review["final_present"] is True and review["gc_transactions"] == review["purge_transactions"] == 1,
            "terminal cleanup inventory differs")
    return dict(**effects, original_actor_passed=False, disposition_verified=True, mutation_authorized=False,
                invocation=invocation, action_sha256=action_sha, terminal_inventory_sha256=inventory_sha,
                terminal_review_sha256=review_sha, cold_checkpoint_recorded=True, ledger=ledger,
                quota_capacity_delta_bytes=capacity_delta, available_bytes=terminal["AvailableBytes"])


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("snapshot", type=Path)
    parser.add_argument("--capacity-delta", type=int, required=True)
    for name in ("action-sha", "invocation", "review-sha", "inventory-sha"):
        parser.add_argument("--" + name, required=True)
    args = parser.parse_args()
    try:
        result = audit(args.snapshot, action_sha=args.action_sha, invocation=args.invocation,
                       review_sha=args.review_sha, inventory_sha=args.inventory_sha, capacity_delta=args.capacity_delta)
    except (OSError, ValueError, KeyError, TypeError) as error:
        parser.exit(1, f"Native quota drift audit refused: {error}\n")
    print(json.dumps(result, sort_keys=True))


if __name__ == "__main__":
    main()
