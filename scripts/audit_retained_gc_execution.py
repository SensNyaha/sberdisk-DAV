"""Audit terminal soft-delete receipts for a sealed, single-file native GC.

This reads local evidence. A separate GET-only review must prove current
provider Trash, final content and quota before selective purge.
"""

import argparse
import json
from pathlib import Path
import subprocess

from audit_native_one_owner_lifecycle import HEX, integer, read, require, sha, verify_upload
from audit_retained_gc_review import LEDGER, PLAN, inventory, verify_commit_marker, verify_plan
from collect_native_one_owner_lifecycle import KEYS, journal_bytes, props, terminal_state
from native_terminal_unit_proof import INVOCATION, UNIT_NAME


MARKER = "CHUNKFS_GC_EXECUTION_LOCAL_COMMIT"
BINDING = "queue/binding.json"


def verify_action(action, plan, plan_sha, snapshot):
    unit = action["native_unit"]
    require(UNIT_NAME.fullmatch(unit) and action["version"] == 1 and
            action["mode"] == "soft-delete-exact-owned-test-chunks" and action["get_plan_sha256"] == plan_sha and
            snapshot == Path(action["private_copy"]) and action["scope"] == plan["Scope"], "action binding differs")
    row, = plan["Files"]
    require(action["protected_final"] == row["Final"] and action["max_soft_delete_posts"] == plan["SourceObjects"] and
            action["exact_total_source_bytes"] == plan["SourceBytes"] and
            action["max_upload_posts"] == action["max_purge_posts"] == 0 and
            action["replay_unknown_posts"] is False, "exact action boundary differs")
    return unit


def verify_effects(snapshot, original, review, plan, plan_sha, writer):
    row, = plan["Files"]
    sources = row["Sources"]
    tx_path = f"queue/gc-tx-{plan_sha}.json"
    manifest_path = f'state/volumes/{row["ID"]}/manifest.json'
    before = review["inventory"]
    require(inventory(original) == before, "original evidence changed")
    after = inventory(snapshot)
    # The exclusive action rewrites the existing binding with the GC protocol
    # already enabled. Saving the same bytes can change UID and GID.
    binding = read(original / BINDING)
    require(binding["GCProtocol"] >= 1, "original binding did not enable GC")
    require(after[BINDING][3:] == before[BINDING][3:], "queue binding bytes changed")
    old_manifest = read(original / manifest_path)
    final = old_manifest["Final"]
    require(final == dict(Key=row["Final"]["Key"], SHA256=row["Final"]["SHA256"],
                          Size=plan["FinalBytes"], Verified=True, Pruning=False, GCDone=False, GCKey=""),
            "original manifest did not hold the protected final")
    expected_manifest = dict(old_manifest, Blocks={}, Retired=None, Final=dict(final, Pruning=True, GCDone=True))
    require(read(snapshot / manifest_path) == expected_manifest, "manifest changes exceed confirmed cleanup")
    expected_tx = dict(Version=1, PlanSHA256=plan_sha, ExecutionQueueSHA256=plan["QueueSHA256"], Phase="complete",
                       Plan=plan, Attempts={source["Key"]: "confirmed" for source in sources})
    require(read(snapshot / tx_path) == expected_tx, "transaction does not confirm the exact approved targets")

    added = {tx_path}
    for source in sources:
        _, digest = verify_upload(snapshot / "journal", plan["Scope"], source)
        added.add(f"journal/{digest}.trash-owned")
    require(after.keys() == before.keys() | added and not (before.keys() & added),
            "unexpected added or missing records")
    rewritten = {BINDING, LEDGER, manifest_path}
    require(all(after[key] == before[key] for key in before.keys() - rewritten), "unrelated copied evidence changed")
    require(all(after[key][:3] == [0o600, *writer] for key in added | rewritten),
            "cleanup record ownership or mode differs")
    return sha(snapshot / tx_path)


def verify_ledger(ledger, action, plan):
    prior_bytes, prior_ops = action["existing_ledger_reserved"], action["existing_ledger_ops"]
    require(ledger["Version"] == 1 and ledger["Scope"] == plan["Scope"] and
            ledger["MaximumBytes"] == action["max_transfer_bytes"], "ledger binding changed")
    require(integer(ledger["ReservedBytes"], prior_bytes + plan["SourceBytes"] + plan["FinalBytes"],
                    ledger["MaximumBytes"]) and integer(ledger["AttemptedOps"], prior_ops + plan["SourceObjects"], 50000),
            "cumulative ledger does not cover the approved review and effects")


def audit(snapshot, review_sha, action_path, action_sha, invocation):
    require(HEX.fullmatch(review_sha) and HEX.fullmatch(action_sha) and INVOCATION.fullmatch(invocation),
            "invalid evidence pin")
    require(action_path.is_file() and not action_path.is_symlink() and sha(action_path) == action_sha,
            "action seal differs")
    action = read(action_path)
    plan_path = snapshot / PLAN
    require(plan_path.parent.is_dir() and not plan_path.parent.is_symlink(), "unsafe plan directory")
    plan = read(plan_path)
    plan_sha = sha(plan_path)
    unit = verify_action(action, plan, plan_sha, snapshot)
    state = terminal_state(unit, Path(plan["State"]).parent, invocation)
    journal = journal_bytes(unit, extra_fields=("_UID", "_GID"))
    count = plan["SourceObjects"]
    marker = (f"{MARKER} action=execute-completion-gc phase=complete source_objects={count} "
              f"confirmed_objects={count} complete=true approval_sha256={plan_sha}")
    writer = verify_commit_marker(state, journal, unit, invocation, MARKER, marker)

    seal = snapshot / "copy-review.json"
    review = read(seal)
    require(sha(seal) == review_sha and snapshot == Path(review["copy"]) and review["version"] == 1 and
            review["authorization"] == "preparation-only", "retained copy seal differs")
    original = Path(review["original"])
    require(not snapshot.samefile(original), "original and copy alias one directory")
    proof = original / "retained-lifecycle-resume-01/source-proof.json"
    source_proof = read(proof)
    require(sha(proof) == review["source_proof_sha256"], "carried source proof changed")
    verify_plan(plan, review, source_proof, original)
    tx_sha = verify_effects(snapshot, original, review, plan, plan_sha, writer)
    ledger = read(snapshot / LEDGER)
    verify_ledger(ledger, action, plan)
    require(props(unit, KEYS) == state, "unit status changed during audit")
    return {"invocation": invocation, "gc_plan_sha256": plan_sha, "gc_transaction_sha256": tx_sha,
            "confirmed_source_objects": count, "source_bytes": plan["SourceBytes"], "final_bytes": plan["FinalBytes"],
            "ledger": ledger, "audit_provider_calls": 0, "purge_authorized": False,
            "fresh_trash_proof_required": True}


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--snapshot", type=Path, required=True)
    parser.add_argument("--review-sha256", required=True)
    parser.add_argument("--action-review", type=Path, required=True)
    parser.add_argument("--action-sha256", required=True)
    parser.add_argument("--invocation", required=True)
    args = parser.parse_args()
    try:
        report = audit(args.snapshot, args.review_sha256, args.action_review, args.action_sha256, args.invocation)
    except (OSError, ValueError, KeyError, TypeError, subprocess.SubprocessError) as exc:
        parser.exit(1, f"GC execution audit failed: {exc}\n")
    print(json.dumps(report, sort_keys=True))


if __name__ == "__main__":
    main()
