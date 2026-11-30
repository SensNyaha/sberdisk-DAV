"""Bind a native GET-only purge plan to its completed retained GC.

Reads sealed local evidence and systemd journal records. The command sends no
provider requests and grants no authority to execute the observed plan.
"""

import argparse
import hashlib
import json
from pathlib import Path
import subprocess

from audit_native_one_owner_lifecycle import HEX, integer, read, require, sha, source_map
from audit_retained_gc_execution import audit as audit_gc
from audit_retained_gc_review import LEDGER, PLAN, verify_commit_marker
from collect_native_one_owner_lifecycle import KEYS, journal_bytes, props, terminal_state
from native_terminal_unit_proof import INVOCATION, UNIT_NAME


PURGE_PLAN = "review/purge-plan.json"
MARKER = "CHUNKFS_PURGE_PLAN_READONLY_PASS"
BINDING_FIELDS = ("Version", "Backend", "Scope", "State", "Queue", "QueueID", "FinalBytes")


def verify_plan(purge, gc, gc_result, snapshot):
    require(all(purge[key] == gc[key] for key in BINDING_FIELDS) and
            purge["DryRun"] is True and purge["MutationAuthorized"] is False and
            purge["RequiresFreshReview"] is True, "purge plan scope or authority differs")
    row, = gc["Files"]
    count = gc_result["confirmed_source_objects"]
    sources = source_map(purge["Sources"], row["VolumeID"], gc["Scope"])
    require(sources == source_map(row["Sources"], row["VolumeID"], gc["Scope"]) and
            len(sources) == purge["SourceObjects"] == count == gc["SourceObjects"] and
            purge["SourceBytes"] == gc["SourceBytes"] == gc_result["source_bytes"],
            "purge targets differ from confirmed GC")

    tx_path = snapshot / "queue" / f'gc-tx-{gc_result["gc_plan_sha256"]}.json'
    tx_raw = tx_path.read_bytes()
    require(hashlib.sha256(tx_raw).hexdigest() == gc_result["gc_transaction_sha256"],
            "completed GC receipt bytes changed")
    require(tx_raw.endswith(b"\n") and
            purge["GCReceiptsSHA256"] == hashlib.sha256(b"[" + tx_raw[:-1] + b"]\n").hexdigest() and
            purge["PurgeHistorySHA256"] == hashlib.sha256(b"null\n").hexdigest(),
            "purge receipt or history digest differs")

    frame, = purge["Contexts"]
    require(all(frame[key] == gc[key] for key in BINDING_FIELDS) and
            frame["DryRun"] is True and frame["MutationAuthorized"] is False and
            frame["RequiresFreshReview"] is True and
            frame["InfoHash"] == gc["InfoHash"] and frame["PublicationProtocol"] == gc["PublicationProtocol"] and
            frame["PublicationPrefix"] == gc["PublicationPrefix"] and
            frame["SourceBytes"] == frame["SourceObjects"] == 0 and frame["Files"] == [dict(row, Sources=None)],
            "final-only frame differs from the protected final")
    manifest = snapshot / "state/volumes" / row["ID"] / "manifest.json"
    manifest_sha = hashlib.sha256(manifest.read_bytes() + b"\n").hexdigest()
    require(frame["NamespaceSHA256"] == gc["NamespaceSHA256"] and frame["QueueSHA256"] == gc["QueueSHA256"] and
            frame["Manifests"] == {row["ID"]: manifest_sha}, "final-only frame digests differ")

    quota = purge["Quota"]
    total = quota["TotalBytes"]
    require(integer(total, 1, (1 << 63) - 1) and integer(quota["UsedBytes"], 0, total) and
            integer(quota["AvailableBytes"], 0, total) and quota["UsedBytes"] + quota["AvailableBytes"] == total,
            "provider quota observation is invalid")


def verify_ledger(before, after, final_bytes):
    fixed = ("Version", "Scope", "MaximumBytes")
    require(before.keys() == after.keys() and all(before[key] == after[key] for key in fixed) and
            integer(after["ReservedBytes"], before["ReservedBytes"] + final_bytes, before["MaximumBytes"]) and
            integer(after["AttemptedOps"], before["AttemptedOps"] + 1, 50000),
            "purge planner did not carry the audited ledger forward")


def audit(snapshot, review_sha, action_review, action_sha, gc_result, gc_result_sha, unit, invocation):
    require(HEX.fullmatch(gc_result_sha) and UNIT_NAME.fullmatch(unit) and INVOCATION.fullmatch(invocation),
            "invalid purge proof pin")
    prior = read(gc_result)
    require(sha(gc_result) == gc_result_sha and prior["audit_provider_calls"] == 0 and
            prior["purge_authorized"] is False and prior["fresh_trash_proof_required"] is True and
            prior["invocation"] != invocation, "GC audit pin differs")
    gc = read(snapshot / PLAN)
    state = terminal_state(unit, Path(gc["State"]).parent, invocation)
    purge_path = snapshot / PURGE_PLAN
    purge = read(purge_path)
    purge_sha = sha(purge_path)
    marker = (f'{MARKER} source_objects={purge["SourceObjects"]} source_bytes={purge["SourceBytes"]} '
              f'final_bytes={purge["FinalBytes"]} plan_sha256={purge_sha} mutation_authorized=false')
    writer = verify_commit_marker(state, journal_bytes(unit, extra_fields=("_UID", "_GID")),
                                  unit, invocation, MARKER, marker)
    current = audit_gc(snapshot, review_sha, action_review, action_sha, prior["invocation"])
    require(dict(prior, ledger=current["ledger"]) == current, "completed GC audit changed after purge review")
    info = (snapshot / LEDGER).stat()
    require([info.st_uid, info.st_gid] == writer, "purge planner ledger ownership differs")
    verify_ledger(prior["ledger"], current["ledger"], prior["final_bytes"])
    verify_plan(purge, gc, prior, snapshot)
    require(props(unit, KEYS) == state, "purge planner status changed during audit")
    return {"invocation": invocation, "gc_plan_sha256": prior["gc_plan_sha256"], "purge_plan_sha256": purge_sha,
            "source_objects": purge["SourceObjects"], "source_bytes": purge["SourceBytes"],
            "final_bytes": purge["FinalBytes"], "quota_before_purge": purge["Quota"], "ledger": current["ledger"],
            "audit_provider_calls": 0, "mutation_authorized": False}


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    for name in ("snapshot", "action-review", "gc-result"):
        parser.add_argument(f"--{name}", type=Path, required=True)
    for name in ("review-sha256", "action-sha256", "gc-result-sha256", "unit", "invocation"):
        parser.add_argument(f"--{name}", required=True)
    args = parser.parse_args()
    try:
        report = audit(args.snapshot, args.review_sha256, args.action_review, args.action_sha256,
                       args.gc_result, args.gc_result_sha256, args.unit, args.invocation)
    except (OSError, ValueError, KeyError, TypeError, subprocess.SubprocessError) as exc:
        parser.exit(1, f"Purge review audit failed: {exc}\n")
    print(json.dumps(report, sort_keys=True))


if __name__ == "__main__":
    main()
