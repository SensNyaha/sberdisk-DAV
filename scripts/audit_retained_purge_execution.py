"""Verify terminal effects of one exact native retained manual purge."""

import argparse
import json
from pathlib import Path
import subprocess

from audit_native_one_owner_lifecycle import HEX, integer, read, require, sha, source_map
from audit_purge_receipt_chain import expected_sdk_purge_records, verify_sdk_purge_journal
from audit_retained_gc_review import LEDGER, inventory, verify_commit_marker
from collect_native_one_owner_lifecycle import KEYS, journal_bytes, props, terminal_state
from native_terminal_unit_proof import INVOCATION, UNIT_NAME


PLAN = "review/purge-plan.json"
BINDING = "queue/binding.json"
MARKER = "CHUNKFS_PURGE_LOCAL_COMMIT"


def verify_action(action, plan, plan_sha):
    context, = plan["Contexts"]
    file, = context["Files"]
    sources = source_map(plan["Sources"], file["VolumeID"], plan["Scope"])
    require(action["version"] == 1 and action["plan_sha256"] == plan_sha and
            action["max_soft_delete_posts"] == action["max_upload_posts"] == 0 and
            action["replay_unknown_posts"] is False and
            plan["DryRun"] is True and plan["MutationAuthorized"] is False and
            plan["RequiresFreshReview"] is True, "action or plan authority differs")
    require(action["scope"] == plan["Scope"] and action["state"] == plan["State"] and
            action["queue"] == plan["Queue"] and action["final"] == file["Final"] and
            action["quota_observed"] == plan["Quota"] and
            plan["FinalBytes"] == file["Final"]["Identity"]["Size"] and
            file["Final"]["Identity"]["ID"] not in {row["Identity"]["ID"] for row in sources.values()} and
            len(sources) == plan["SourceObjects"] == action["source_objects"] == action["max_purge_posts"] and
            sum(row["Identity"]["Size"] for row in sources.values()) ==
            plan["SourceBytes"] == action["source_bytes"], "approved targets or protected final differ")
    require(action["ledger_before"]["Scope"] == action["scope"] and
            action["ledger_before"]["Version"] == 1, "ledger binding differs")


def verify_transaction(tx, plan, plan_sha):
    before, after = tx["QuotaBefore"], tx["QuotaAfter"]
    require(tx == {
        "Version": 1, "PlanSHA256": plan_sha, "ExecutionQueueSHA256": plan["Contexts"][0]["QueueSHA256"],
        "Phase": "complete", "Plan": plan, "Attempts": {row["Key"]: "confirmed" for row in plan["Sources"]},
        "QuotaBefore": plan["Quota"], "QuotaAfter": after, "QuotaObserved": True,
    } and tx["QuotaObserved"] is True, "transaction does not match the reviewed completed purge")
    total = before["TotalBytes"]
    require(integer(total, 1, (1 << 63) - 1) and after["TotalBytes"] == total and
            all(integer(q["AvailableBytes"], 0, total) and integer(q["UsedBytes"], 0, total) and
                q["AvailableBytes"] + q["UsedBytes"] == total for q in (before, after)),
            "invalid quota proof")
    released = plan["SourceBytes"]
    require(after["AvailableBytes"] - before["AvailableBytes"] == before["UsedBytes"] - after["UsedBytes"] ==
            released, "quota delta differs from the purged source sizes")
    return released


def verify_effects(snapshot, seal, plan, plan_sha, writer):
    journal = snapshot / "journal"
    count = verify_sdk_purge_journal(journal, plan["Scope"], plan["Sources"])
    sdk_records = expected_sdk_purge_records(plan["Scope"], plan["Sources"])
    tx_path = f"queue/purge-tx-{plan_sha}.json"
    added = {tx_path} | {"journal/" + name for name in sdk_records}
    before, after = seal["inventory"], inventory(snapshot)
    require(LEDGER not in before and not (before.keys() & added) and
            after.keys() == before.keys() | added | {LEDGER}, "unexpected state, journal or fence changes")
    require(all(value == after[key] for key, value in before.items() if key != BINDING) and
            after[BINDING][3:] == before[BINDING][3:] and
            read(snapshot / BINDING) == seal["binding"] and seal["binding"]["PurgeProtocol"] in (1, 2),
            "protected evidence or existing queue binding changed")
    require(all(after[key][:3] == [0o600, *writer] for key in added | {LEDGER, BINDING}),
            "purge evidence ownership or mode differs")
    return count, after[tx_path][3]


def verify_ledger(before, after, final_bytes):
    require(before.keys() == after.keys() and
            all(before[key] == after[key] for key in ("Version", "Scope", "MaximumBytes")) and
            integer(after["ReservedBytes"], before["ReservedBytes"] + 2 * final_bytes, before["MaximumBytes"]) and
            integer(after["AttemptedOps"], before["AttemptedOps"] + 1, 50000),
            "cumulative ledger differs or misses the two final proofs")


def audit(snapshot, action_path, action_sha, inventory_path, inventory_sha, invocation):
    require(HEX.fullmatch(action_sha) and HEX.fullmatch(inventory_sha) and INVOCATION.fullmatch(invocation) and
            sha(action_path) == action_sha and sha(inventory_path) == inventory_sha, "invalid or changed evidence seal")
    action, seal = read(action_path), read(inventory_path)
    unit = action["unit"]
    require(UNIT_NAME.fullmatch(unit) and seal["native_purge_invocation"] == invocation,
            "execution identity differs")
    plan_path = snapshot / PLAN
    plan, plan_sha = read(plan_path), sha(plan_path)
    require(seal["plan_sha256"] == plan_sha, "purge plan seal differs")
    verify_action(action, plan, plan_sha)
    state = terminal_state(unit, Path(plan["State"]).parent, invocation)
    tx = read(snapshot / "queue" / f"purge-tx-{plan_sha}.json")
    released = verify_transaction(tx, plan, plan_sha)
    marker = (f'{MARKER} phase=complete source_objects={plan["SourceObjects"]} '
              f'confirmed_objects={plan["SourceObjects"]} complete=true quota_observed=true '
              f'observed_available_delta={released}')
    writer = verify_commit_marker(state, journal_bytes(unit, extra_fields=("_UID", "_GID")),
                                  unit, invocation, MARKER, marker)
    count, tx_sha = verify_effects(snapshot, seal, plan, plan_sha, writer)
    ledger = read(snapshot / LEDGER)
    verify_ledger(action["ledger_before"], ledger, plan["FinalBytes"])
    require(props(unit, KEYS) == state, "unit changed during audit")
    return {"invocation": invocation, "plan_sha256": plan_sha, "transaction_sha256": tx_sha,
            "confirmed_source_objects": plan["SourceObjects"], "sdk_purge_records": count,
            "quota_available_delta_bytes": released, "protected_final": action["final"], "ledger": ledger,
            "audit_provider_calls": 0}


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    for name in ("snapshot", "action", "inventory"):
        parser.add_argument(f"--{name}", required=True, type=Path)
    for name in ("action-sha256", "inventory-sha256", "invocation"):
        parser.add_argument(f"--{name}", required=True)
    args = parser.parse_args()
    try:
        report = audit(args.snapshot, args.action, args.action_sha256, args.inventory, args.inventory_sha256,
                       args.invocation)
    except (OSError, ValueError, KeyError, TypeError, subprocess.SubprocessError) as exc:
        parser.exit(1, f"Retained purge execution audit failed: {exc}\n")
    print(json.dumps(report, sort_keys=True))


if __name__ == "__main__":
    main()
