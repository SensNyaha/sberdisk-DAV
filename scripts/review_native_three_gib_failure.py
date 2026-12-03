"""Account for the retained objects of a failed native 3 GiB upload."""

from pathlib import Path
import re

from audit_completed_large_tiers import native_three_gib_paths, verify_native_three_gib_build
from audit_native_one_owner_lifecycle import digest, integer, one, verify_quota_snapshot
from audit_native_shared_staging import read_sealed_report
from collect_native_one_owner_lifecycle import (
    HEX, checkpoint_inventory, journal_bytes, read, require, sha, terminal_state,
)
from native_terminal_unit_proof import verify_terminal_unit


METADATA_RESERVATION = 16


def retained_sources(scope, manifest, marker, original_receipts, recovered):
    """Return the complete expected listing with the acknowledged generation included."""
    volume, block = manifest["VolumeID"], manifest["BlockBytes"]
    pending = manifest["Pending"]
    require(re.fullmatch(r"[a-f0-9]{32}", volume) and block == 4 << 20
            and manifest["Final"] is None and not manifest.get("Superseded")
            and integer(pending["Block"], 0, (manifest["Size"]-1)//block)
            and pending["Key"] == f"chunkfs/{volume}/block-{pending['Block']:012d}-gen-{manifest['Seq']+1:020d}",
            "3 GiB failed generation differs")
    prefix = f"chunkfs/{volume}/"
    refs = [*(manifest["Blocks"] or {}).values(), *(manifest["Retired"] or []), pending]
    require(1 < len(refs) <= 1024 and len(original_receipts) == len(refs)-1, "3 GiB retained count differs")
    pattern = re.compile(re.escape(prefix)+r"block-[0-9]{12,19}-gen-[0-9]{20}")
    rows, seen = {}, set()
    for ref in refs:
        key, checksum = ref["Key"], ref["SHA256"]
        pd = digest("sberdisk-sandbox-upload-v1\0"+scope+"\0"+scope+"/"+key)
        require(pattern.fullmatch(key) and HEX.fullmatch(checksum) and key not in rows,
                "3 GiB retained generation invalid or duplicate")
        if ref is pending:
            require(pd not in original_receipts and marker["version"] == 4 and marker["pathDigest"] == pd
                    and marker["expectedSize"] == block and marker["sourceSha256"] == checksum
                    and marker["multipartAcknowledged"] is True and not marker.get("ownerSha256")
                    and recovered["createdAt"] == marker["createdAt"], "3 GiB acknowledgment binding differs")
            receipt = recovered
        else:
            receipt = original_receipts[pd]
        ident = receipt["fileId"]
        require(receipt["version"] == 1 and receipt["pathDigest"] == pd and not receipt.get("ownerSha256")
                and receipt["sourceSha256"] == checksum and receipt["fileBytes"] == block
                and integer(ident, 1, (1 << 63)-1) and ident not in seen,
                "3 GiB retained receipt differs")
        seen.add(ident)
        rows[key] = dict(name=key.removeprefix(prefix), id=ident, bytes=block)
    return [rows[key] for key in sorted(rows)]


def failure_plan(parent, action_sha, invocation, evidence):
    action, base, tools = native_three_gib_paths(parent, action_sha)
    verify_native_three_gib_build(tools, action)
    scope, unit = action["scope"], action["unit"]+".service"
    state = terminal_state(unit, base, invocation)
    controller_path = parent/"controller-result.json"
    controller_sha = sha(controller_path)
    controller = read_sealed_report(controller_path, controller_sha)
    proof = verify_terminal_unit(state, journal_bytes(unit), unit, invocation, controller)
    require(proof["success"] is False and proof["controller_bound"] is True
            and controller["action_sha256"] == action_sha and controller["pass_result"] is False
            and controller["source_commit"] == action["source_commit"] and controller["mount_absent"] is True
            and integer(controller["test_exit"], 1, 255), "3 GiB actor is not the exact terminal failure")

    checkpoint_path = Path(evidence["checkpoint"])
    require(checkpoint_path.is_absolute() and checkpoint_path.resolve() == checkpoint_path
            and not checkpoint_path.is_relative_to(parent), "3 GiB checkpoint must be separate from actor")
    checkpoint = read_sealed_report(checkpoint_path, evidence["checkpoint_sha256"])
    inventory = read_sealed_report(checkpoint_path.with_name("inventory.json"), checkpoint["inventory_sha256"])
    require(checkpoint["terminal"] == proof and checkpoint["controller_sha256"] == controller_sha
            and checkpoint["action_sha256"] == action_sha and checkpoint["acceptance_proved"] is False
            and checkpoint["mutation_authorized"] is False and checkpoint["local_checkpoint_verified"] is True
            and checkpoint["volume_pending"] is True and checkpoint["final_present"] is False
            and checkpoint["sdk_pending"] == 1 and checkpoint["superseded_intents"] == 0
            and checkpoint["inventory_entries"] == len(inventory) and checkpoint_inventory(parent) == inventory,
            "3 GiB terminal checkpoint differs")

    def sealed(path):
        return read_sealed_report(path, inventory[path.relative_to(parent).as_posix()]["sha256"])

    queue, journal = base/"queue", base/"journal"
    job = sealed(one(queue.glob("*.job"), "3 GiB registered job differs"))
    require(job["State"] == "registered" and job["Attempts"] == 0
            and not any(queue.glob("gc-tx-*.json")) and not any(queue.glob("purge-tx-*.json"))
            and not any(journal.glob("*.trash-*")), "3 GiB publication or cleanup started")
    manifest = sealed(one((base/"state/volumes").glob("*/manifest.json"), "3 GiB volume differs"))
    marker = sealed(one(journal.glob("*.pending"), "3 GiB pending marker differs"))
    receipts = {path.name[:64]: sealed(path) for path in journal.glob("*.upload-owned")}
    recovered_path = Path(evidence["recovered_receipt"])
    ledger_path = Path(evidence["recovered_ledger"])
    require(all(p.is_absolute() and p.resolve() == p and not p.is_relative_to(parent)
                for p in (recovered_path, ledger_path)), "3 GiB copied recovery evidence path differs")
    recovered = read_sealed_report(recovered_path, evidence["recovered_receipt_sha256"])
    sources = retained_sources(scope, manifest, marker, receipts, recovered)
    require(len(sources) == checkpoint["source_receipts_verified"]+1
            and manifest["Size"] == action["file_bytes"], "3 GiB checkpoint source count or size differs")

    baseline = sealed(base/"quota-before.json")
    verify_quota_snapshot(baseline)
    require(action["admitted_available_bytes"] == baseline["AvailableBytes"], "3 GiB quota admission differs")
    carried = read_sealed_report(ledger_path, evidence["recovered_ledger_sha256"])
    original = sealed(base/"state/transfer-budget.json")
    require(original == checkpoint["ledger"] and carried == dict(original,
                ReservedBytes=carried["ReservedBytes"], AttemptedOps=carried["AttemptedOps"])
            and integer(carried["ReservedBytes"], original["ReservedBytes"], original["MaximumBytes"])
            and integer(carried["AttemptedOps"], original["AttemptedOps"]+1, 50_000-METADATA_RESERVATION),
            "3 GiB recovery ledger does not carry original spend")
    require(sha(controller_path) == controller_sha and sha(parent/"action.json") == action_sha,
            "3 GiB terminal input changed")
    return dict(version=1, scope=scope, volume=manifest["VolumeID"], action_sha256=action_sha,
                invocation=invocation, controller_sha256=controller_sha, evidence=evidence,
                sources=sources, baseline_quota=baseline, before_ledger=carried,
                reserve_metadata_ops=METADATA_RESERVATION)


def observe_quota(plan, observation, plan_sha, ledger):
    baseline, first, last = plan["baseline_quota"], observation["quota_before"], observation["quota_after"]
    for snapshot in (baseline, first, last):
        verify_quota_snapshot(snapshot)
    retained = sum(row["bytes"] for row in plan["sources"])
    available = baseline["AvailableBytes"]
    require(observation["plan_sha256"] == plan_sha and observation["sources"] == plan["sources"]
            and observation["final_absent"] is True and integer(observation["mutations"], 0, 0)
            and integer(observation["listing_pages"], 4+(len(plan["sources"])+99)//100,
                        4+(len(plan["sources"])+99)//100)
            and integer(observation["https_connections"], 1, plan["reserve_metadata_ops"])
            and first == last and last["TotalBytes"] == baseline["TotalBytes"]
            and last["UsedBytes"] - baseline["UsedBytes"] == retained
            and last["AvailableBytes"] == available-retained,
            "3 GiB current provider listing or quota does not match retained objects")
    before = plan["before_ledger"]
    require(ledger == dict(before, AttemptedOps=before["AttemptedOps"]+plan["reserve_metadata_ops"]),
            "3 GiB metadata reservation differs from cumulative budget")
    return available, retained, last["AvailableBytes"]


def review_failed_three_gib(parent, action_sha, invocation, report_path, report_sha):
    attempt = report_path.parent
    exit_path = attempt/"exit"
    require(not exit_path.is_symlink() and exit_path.read_bytes() == b"0\n",
            "3 GiB provider observation did not finish successfully")
    observed = read_sealed_report(report_path, report_sha)
    plan = read_sealed_report(attempt/"plan.json", observed["plan_sha256"])
    require(plan == failure_plan(parent, action_sha, invocation, plan["evidence"]),
            "3 GiB retained observation plan changed")
    available, retained, remaining = observe_quota(plan, observed, observed["plan_sha256"],
                                                   read(attempt/"budget/transfer-budget.json"))
    return dict(local_quota_window_clear=True, unit=parent.name+".service", invocation=invocation,
                action_sha256=action_sha, controller_sha256=plan["controller_sha256"],
                preflight_available_bytes=available, retained_bytes=retained, expected_available_bytes=remaining,
                retained_quota_review_sha256=report_sha)
