"""Seal the next native 1 GiB action from one completed stock quota preflight."""

import argparse
from pathlib import Path
import re

from audit_native_one_owner_lifecycle import (
    BLOCK, HEX, PENDING_PREDECESSOR_UNIT, PREOPS, PREPAY, SIZE, integer, read_sealed_report, require,
    verify_actor_profile, verify_stock_quota_admission,
)
from collect_native_one_owner_lifecycle import json_bytes, sha, write_new


def seal(review_path, attempt, *, review_sha, receipt_sha, predecessor_unit,
         predecessor_invocation, predecessor_action_sha):
    review = read_sealed_report(review_path, review_sha)
    hashes = review["hashes"]
    artifacts = {"source.tar", "owner", "lifecycle.test", "preflight", "live-run.py"}
    require(review["prepared_only"] is True and review["preflight_pending"] is True
            and review["dispatch_authorized"] is False and set(hashes) == artifacts
            and all(HEX.fullmatch(value) for value in hashes.values()),
            "expected the pinned prepared-only bundle")
    for name in artifacts:
        path = review_path.parent / name
        require(path.is_file() and not path.is_symlink() and sha(path) == hashes[name],
                "native build artifact differs: " + name)

    scope, source, limits = review["scope"], review["source_commit"], review["limits"]
    match = re.fullmatch(r"/_go_sberdisk_rwtest_v151lifecycle_([0-9a-f]{16})", scope)
    require(match and re.fullmatch(r"[a-f0-9]{40}", source), "native scope or source differs")
    quota_floor = limits["read_only_quota_minimum_bytes"]
    unresolved = limits["unresolved_predecessor_bytes"]
    reserve_maximum = SIZE + BLOCK if PENDING_PREDECESSOR_UNIT.fullmatch(predecessor_unit) else SIZE
    require(integer(quota_floor, SIZE + (4 << 30), SIZE + (4 << 30))
            and integer(unresolved, 0, reserve_maximum)
            and integer(limits["hard_runtime_seconds"], 44100, 44100)
            and integer(limits["total_stage_bytes"], 196 << 20, 196 << 20),
            "native runtime or quota bounds differ")
    binding = dict(receipt_sha256=receipt_sha, predecessor_unit=predecessor_unit,
                   predecessor_invocation=predecessor_invocation,
                   predecessor_action_sha256=predecessor_action_sha)
    _, preflight_sha = verify_stock_quota_admission(
        attempt, binding, scope, quota_floor+unresolved, unresolved_predecessor_bytes=unresolved)
    action = {
        **limits,
        "phase": "fresh-native-one-owner-stock-final-gc-purge-cold",
        "scope": scope,
        "parent": "/var/lib/sberdav-v1-lifecycle1g-" + match[1] + "-live",
        "source_commit": source[:7],
        "source_commit_full": source,
        "source_archive_sha256": hashes["source.tar"],
        "prepaid_external_observer_bytes": PREPAY,
        "prepaid_external_observer_ops": PREOPS,
        "max_live_file_bytes": 1 << 30,
        "final_retained": True,
        "seed_disk_bytes": 0,
        "unknown_post_replay": False,
        "preexisting_object_mutation": False,
        "quota_admission": binding,
        "preflight_sha256": preflight_sha,
        "preflight_binary_sha256": hashes["preflight"],
        "preflight_scope_absent": True,
        "preflight_cloud_mutations": 0,
        "runner_sha256": hashes["live-run.py"],
        "binary_hashes": {name: hashes[name] for name in ("owner", "lifecycle.test")},
        "credentials_path": "/run/sberdav-credentials/token.json",
        "credential_copy_into_test_parent": False,
    }
    verify_actor_profile(action)
    return action


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    for argument in ("review", "attempt", "output"):
        parser.add_argument("--" + argument, required=True, type=Path)
    for argument in ("review-sha", "receipt-sha", "predecessor-unit",
                     "predecessor-invocation", "predecessor-action-sha"):
        parser.add_argument("--" + argument, required=True)
    args = vars(parser.parse_args())
    output = args.pop("output")
    review, attempt = args.pop("review"), args.pop("attempt")
    try:
        action = seal(review, attempt, **args)
        write_new(output, json_bytes(action))
    except (OSError, KeyError, TypeError, ValueError) as error:
        parser.exit(1, f"NATIVE_ONE_OWNER_ACTION_REFUSED: {error}\n")
    print(sha(output))


if __name__ == "__main__":
    main()
