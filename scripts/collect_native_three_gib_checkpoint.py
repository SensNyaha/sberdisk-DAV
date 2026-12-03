"""Collect local evidence for the exact terminal retained-source 3 GiB actor."""

import argparse
import hashlib
import json
import os
from pathlib import Path
import re
import subprocess

from audit_completed_large_tiers import native_three_gib_paths, verify_native_three_gib_build
from audit_native_one_owner_lifecycle import (
    BUDGET, FINAL_KEY, HEX, digest, integer, one, owner_sha, read_sealed_report, require,
)
from collect_native_one_owner_lifecycle import (
    checkpoint_inventory, journal_bytes, json_bytes, sha, terminal_state, write_new,
)
from native_terminal_unit_proof import verify_terminal_unit


def verify_checkpoint(parent, base, action, inventory):
    def sealed(path):
        return read_sealed_report(path, inventory[path.relative_to(parent).as_posix()]["sha256"])

    block, logical = action["block_bytes"], action["file_bytes"]
    scope = action["scope"]
    ledger = sealed(base / "state/transfer-budget.json")
    require(ledger["Version"] == 1 and ledger["Scope"] == scope
            and ledger["MaximumBytes"] == action["maximum_payload_bytes"] == BUDGET
            and integer(ledger["ReservedBytes"], 0, BUDGET) and integer(ledger["AttemptedOps"], 0, 50_000),
            "checkpoint ledger differs from action")
    manifest_path = one((base / "state/volumes").glob("*/manifest.json"), "checkpoint manifest missing or ambiguous")
    manifest = sealed(manifest_path)
    volume = manifest["VolumeID"]
    require(re.fullmatch(r"[a-f0-9]{32}", volume) and integer(manifest["Version"], 1, 4)
            and integer(block, 4 << 20, 4 << 20) and manifest["BlockBytes"] == block
            and integer(manifest["Size"], 0, logical), "checkpoint manifest identity differs")

    records = manifest["Records"] or []
    require(isinstance(records, list) and len(records) <= 6144, "checkpoint record count exceeds profile")
    stage_bytes, sequences = 0, set()
    for rec in records:
        seq, offset, length = rec["Seq"], rec["Offset"], rec["Length"]
        require(integer(seq, 1, manifest["Seq"]) and seq not in sequences
                and integer(rec["Block"], 0, (logical-1)//block)
                and integer(offset, 0, block-1) and integer(length, 1, block-offset)
                and rec["Block"]*block+offset+length <= manifest["Size"]
                and HEX.fullmatch(rec["SHA256"]), "checkpoint staged record descriptor differs")
        sequences.add(seq)
        path = manifest_path.parent / "stage" / f"record-{seq:020}.bin"
        require(inventory.get(path.relative_to(parent).as_posix()) ==
                {"bytes": length, "sha256": rec["SHA256"]}, "checkpoint staged payload differs")
        stage_bytes += length
    require(stage_bytes <= action["stage_bytes"], "checkpoint staging exceeds its byte ceiling")

    journal, queue = base / "journal", base / "queue"
    uploads = {}
    for path in journal.glob("*.upload-owned"):
        receipt = sealed(path)
        pd, file_id = receipt["pathDigest"], receipt["fileId"]
        require(HEX.fullmatch(pd) and integer(file_id, 1, (1 << 63)-1)
                and path.name == f"{pd}-{file_id}.upload-owned" and pd not in uploads,
                "duplicate or invalid checkpoint receipt")
        uploads[pd] = receipt

    def verify_receipt(key, size, checksum, owner=""):
        pd = digest("sberdisk-sandbox-upload-v1\0" + scope + "\0" + scope + "/" + key)
        receipt = uploads.get(pd)
        require(receipt is not None and receipt["version"] == (2 if owner else 1)
                and receipt["fileBytes"] == size and receipt["sourceSha256"] == checksum
                and receipt.get("ownerSha256", "") == owner, "checkpoint upload receipt binding differs")
        return receipt["fileId"]

    refs = [*(manifest["Blocks"] or {}).values(), *(manifest["Retired"] or [])]
    keys, ids = set(), set()
    for ref in refs:
        key, checksum = ref["Key"], ref["SHA256"]
        require(re.fullmatch(r"chunkfs/" + volume + r"/block-[0-9]{12,19}-gen-[0-9]{20}", key)
                and key not in keys and HEX.fullmatch(checksum), "checkpoint has an invalid or duplicate source")
        keys.add(key)
        ids.add(verify_receipt(key, block, checksum))
    require(len(ids) == len(refs), "checkpoint source IDs are not unique")

    final = manifest["Final"]
    final_verified = final is not None and final["Verified"] is True
    if final_verified:
        key, checksum = final["Key"], final["SHA256"]
        require(key == FINAL_KEY and final["Size"] == logical and HEX.fullmatch(checksum)
                and checksum == action["expected_sha256"], "checkpoint final identity differs")
        final_id = verify_receipt(key, logical, checksum, owner_sha(volume, key=key, size=logical,
                                                                   checksum=checksum))
        require(final_id not in ids, "checkpoint final reused a source ID")
    require(not any(journal.glob("*.trash-*")) and not any(queue.glob("gc-tx-*.json"))
            and not any(queue.glob("purge-tx-*.json")), "retained-source checkpoint contains cleanup evidence")
    return dict(local_checkpoint_verified=True, ledger=ledger, staged_records=len(records),
                staged_payload_bytes=stage_bytes, source_receipts_verified=len(refs),
                volume_pending=manifest["Pending"] is not None, sdk_pending=len(list(journal.glob("*.pending"))),
                superseded_intents=len(manifest.get("Superseded") or []),
                final_present=final is not None, final_receipt_verified=final_verified)


def collect(parent, output, action_sha, invocation):
    action, base, tools = native_three_gib_paths(parent, action_sha)
    unit = action["unit"] + ".service"
    state = terminal_state(unit, base, invocation)
    require(output.is_dir() and output.resolve() == output and not output.is_relative_to(parent)
            and not parent.is_relative_to(output), "checkpoint output must be separate from actor")
    files = ("terminal-journal.jsonl", "inventory.json", "checkpoint.json")
    require(all(not os.path.lexists(output/name) for name in files), "checkpoint output already exists")
    verify_native_three_gib_build(tools, action)
    controller_path = parent / "controller-result.json"
    controller_sha = sha(controller_path)
    controller = read_sealed_report(controller_path, controller_sha)
    raw_journal = journal_bytes(unit)
    terminal = verify_terminal_unit(state, raw_journal, unit, invocation, controller)
    require(terminal["controller_bound"] and controller["action_sha256"] == action_sha
            and controller["source_commit"] == action["source_commit"]
            and controller["pass_result"] is terminal["success"],
            "checkpoint terminal controller binding differs")

    inventory = checkpoint_inventory(parent)
    try:
        checkpoint = verify_checkpoint(parent, base, action, inventory)
    except (OSError, ValueError, KeyError, TypeError) as error:
        # Preserve evidence even when a damaged or early checkpoint cannot
        # prove its local record set. This verdict never accepts the test.
        checkpoint = dict(local_checkpoint_verified=False, checkpoint_error=str(error))
    latest = terminal_state(unit, base, invocation)
    latest_journal = journal_bytes(unit)
    # journalctl can emit the same JSON record with a different field order.
    # Preserve record order and every value, including cursor and timestamp.
    require([json.loads(line) for line in latest_journal.splitlines() if line.strip()] ==
            [json.loads(line) for line in raw_journal.splitlines() if line.strip()],
            "terminal journal changed during checkpoint collection")
    require(verify_terminal_unit(latest, latest_journal, unit, invocation, controller) == terminal
            and sha(controller_path) == controller_sha and sha(parent/"action.json") == action_sha,
            "terminal actor changed during checkpoint collection")
    encoded = json_bytes(inventory)
    report = dict(**checkpoint, terminal=terminal, local_evidence_only=True, acceptance_proved=False,
                  mutation_authorized=False, action_sha256=action_sha, controller_sha256=controller_sha,
                  inventory_entries=len(inventory), inventory_sha256=hashlib.sha256(encoded).hexdigest(),
                  journal_sha256=hashlib.sha256(raw_journal).hexdigest())
    for name, data in zip(files, (raw_journal, encoded, json_bytes(report))):
        write_new(output/name, data)
    fd = os.open(output, os.O_RDONLY | os.O_DIRECTORY)
    try:
        os.fsync(fd)
    finally:
        os.close(fd)
    return dict(invocation=invocation, terminal_success=terminal["success"],
                local_checkpoint_verified=checkpoint["local_checkpoint_verified"],
                acceptance_proved=False, inventory_sha256=report["inventory_sha256"],
                checkpoint_sha256=sha(output/"checkpoint.json"))


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("parent", type=Path)
    parser.add_argument("output", type=Path)
    parser.add_argument("--action-sha", required=True)
    parser.add_argument("--invocation", required=True)
    args = parser.parse_args()
    try:
        print(json.dumps(collect(args.parent, args.output, args.action_sha, args.invocation), sort_keys=True))
    except (OSError, ValueError, KeyError, TypeError, subprocess.SubprocessError) as error:
        parser.exit(1, f"Native 3 GiB checkpoint refused: {error}\n")


if __name__ == "__main__":
    main()
