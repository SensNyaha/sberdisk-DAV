"""Read-only audit of a retained, recovered large-file publication.

This checks local evidence consistency only: it does NOT independently GET
the published cloud object or certify an uninterrupted torrent run. It never
reads credentials, contacts SberDisk, or changes the evidence directories.
"""

import argparse
import hashlib
import json
from pathlib import Path

from mountpoint_observation import confirmed_unmounted


class EvidenceMismatch(ValueError):
    pass


def require(condition, message):
    if not condition:
        raise EvidenceMismatch(message)


def only_one(directory: Path, pattern: str):
    values = list(directory.glob(pattern))
    require(len(values) == 1, f"expected one {pattern} under {directory}, found {len(values)}")
    require(values[0].is_file() and not values[0].is_symlink(), f"invalid evidence file: {values[0]}")
    return values[0]


def document(file: Path):
    require(file.is_file() and not file.is_symlink(), f"missing evidence file: {file}")
    return json.loads(file.read_bytes())


def receipt_digests(directory: Path):
    require(directory.is_dir() and not directory.is_symlink(), f"missing journal: {directory}")
    entries = sorted(directory.glob("*.upload-owned"))
    result = {}
    for file in entries:
        require(file.is_file() and not file.is_symlink(), f"unsafe receipt: {file}")
        result[file.name] = hashlib.sha256(file.read_bytes()).hexdigest()
    return result


def verify_publication(original: Path, published: Path):
    """Validate queue, manifest, receipts, ledger and independent unmount evidence."""
    action = document(published / "action.json")
    status = document(published / "result.json")
    observer = document(published / "independent-unmount.json")
    original_manifest = document(only_one(original / "state" / "volumes", "*/manifest.json"))
    current_manifest = document(only_one(published / "state" / "volumes", "*/manifest.json"))
    old_job = document(only_one(original / "queue", "*.job"))
    history_job = document(only_one(published / "queue" / "history", "*.job"))

    require(old_job.get("State") == "blocked", "original queue must be blocked")
    require(history_job.get("State") == "complete", "final queue must be complete")
    require(old_job.get("InfoHash") == history_job.get("InfoHash"), "queue hash changed")
    require(old_job.get("Entries") == history_job.get("Entries"), "original completion seal changed")
    require(len(old_job.get("Entries", [])) == 1, "expected exactly one sealed final")
    require(original_manifest.get("Final") is None, "original already finalized")
    require(original_manifest.get("Pending") is None, "original manifest had pending intent")
    require(current_manifest.get("Pending") is None, "final manifest has pending intent")
    require(not current_manifest.get("Records"), "staged records remain")
    for field in ("Blocks", "Retired"):
        require(current_manifest.get(field) == original_manifest.get(field), f"source {field} changed")
    final = current_manifest.get("Final") or {}
    seal = old_job["Entries"][0]
    require(final.get("Verified") is True, "final not verified")
    require(final.get("Key") == action.get("current_final"), "published path differs")
    require(final.get("SHA256") == action.get("final_sha256") == seal.get("SHA256"), "final SHA/seal differs")
    require(final.get("Size") == action.get("final_bytes") == seal.get("Size"), "final size/seal differs")
    require(final.get("GCDone") is not True, "GC already marked complete unexpectedly")

    before = receipt_digests(original / "journal")
    after = receipt_digests(published / "journal")
    require(len(before) == action.get("original_receipts"), "source receipt count changed")
    require(all(after.get(name) == sha for name, sha in before.items()), "original receipt modified")
    require(len(after) == len(before) + 1, "expected precisely one new final receipt")
    require(not list((published / "journal").glob("*.pending")), "unresolved SDK pending marker")
    original_ledger = document(original / "state" / "transfer-budget.json")
    current_ledger = document(published / "state" / "transfer-budget.json")
    preceding = action["preceding_ledger"]
    require(original_ledger["MaximumBytes"] == preceding["MaximumBytes"] ==
            current_ledger["MaximumBytes"], "meter maximum changed")
    require(original_ledger["ReservedBytes"] <= preceding["ReservedBytes"] <=
            current_ledger["ReservedBytes"] <= current_ledger["MaximumBytes"],
            "invalid cumulative payload accounting")
    require(original_ledger["AttemptedOps"] <= preceding["AttemptedOps"] <=
            current_ledger["AttemptedOps"], "attempted-ops counter moved backward")
    require(all(status["ledger"][k] == current_ledger[k]
                for k in ("MaximumBytes", "ReservedBytes", "AttemptedOps")),
            "reported ledger differs from saved ledger")

    require(status.get("job_state") == "complete" and status.get("final_verified") is True,
            "owner did not report verified completion")
    require(status.get("source_references_exact") is True, "source reference proof missing")
    require(status.get("old_receipts_exact") is True and status.get("added_receipts") == 1,
            "receipt summary differs")
    require(status.get("staged_records") == 0 and status.get("sdk_pending") == 0,
            "owner reported outstanding work")
    require(status.get("owner_exit") == 0 and status.get("runtime") == "exited" and
            status.get("oom") is False and status.get("jwt_discarded") is True,
            "owner/runtime termination not accepted")
    require(observer.get("pre_exit_unmount_observed") is True and
            observer.get("previous_mount_observed") is True and
            confirmed_unmounted(observer.get("absence_code")),
            "independent unmount proof missing")

    # Retain the historical failure rather than silently declaring the run PASS.
    require(status.get("passed") is False, "historical result unexpectedly rewritten")
    return {
        "evidence_consistent": True,
        "final_bytes": final["Size"],
        "final_sha256": final["SHA256"],
        "receipt_sources_preserved": len(before),
        "new_final_receipts": len(after) - len(before),
        "queue_state": history_job["State"],
        "pending": False,
        "staged_records": 0,
        "independent_pre_exit_unmount_confirmed": True,
        "original_controller_passed": False,
        "original_controller_mount_absent": status.get("mount_absent"),
        "full_independent_provider_get_passed": False,
        "continuous_from_empty_scope_passed": False,
    }


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--original", type=Path, required=True)
    parser.add_argument("--published", type=Path, required=True)
    args = parser.parse_args()
    print(json.dumps(verify_publication(args.original, args.published), indent=2))


if __name__ == "__main__":
    main()
