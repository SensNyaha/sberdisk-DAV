"""Offline-only acceptance of exact, bounded permanent-purge transactions.

Consumes retained JSON checkpoints and logs, never provider credentials or
cloud API. A receipt chain is not the same as independently reading quota;
quota evidence here is the SDK's saved before/after observation.
"""

import argparse
import hashlib
from itertools import accumulate
import json
from pathlib import Path
import re
import sys

from audit_512_gc_plan import BLOCK, FINAL_BYTES, OBJECTS, PASSES, SOURCE_BYTES, exact_object


class PurgeEvidenceMismatch(ValueError):
    pass


def require(value, reason):
    if not value:
        raise PurgeEvidenceMismatch(reason)


def read(path):
    return json.loads(path.read_bytes())


def expected_sdk_purge_records(scope, sources):
    """Return the exact native journal filenames and contents for these IDs."""
    domain = f"sberdisk-sandbox-upload-v1\0{scope}\0"
    records = {}
    for row in sources:
        full = scope + "/" + row["Key"]
        identity = row["Identity"]
        object_id = identity["ID"]
        original = hashlib.sha256((domain + full).encode()).hexdigest()
        intent = hashlib.sha256((domain + f"trash-permanent-v1:{full}:{object_id}").encode()).hexdigest()
        for phase in ("attempted", "absent"):
            name = f"{intent}.trash-purge-{phase}"
            require(name not in records, "duplicate SDK purge identity")
            records[name] = {"Version": 1, "Phase": phase, "OriginalDigest": original,
                             "IntentDigest": intent, "FileID": object_id, "FileBytes": identity["Size"]}
    return records


def verify_sdk_purge_journal(journal, scope, sources):
    require(journal.is_dir() and not journal.is_symlink(), "missing or unsafe SDK purge journal")
    expected = expected_sdk_purge_records(scope, sources)
    actual = {file.name: file for file in journal.glob("*.trash-purge-*")}
    require(expected.keys() == actual.keys(), "SDK purge journal entry set differs")
    require(not any(journal.glob("*.pending")), "unresolved SDK intent after completed purge")
    for name, record in expected.items():
        path = actual[name]
        require(path.is_file() and not path.is_symlink() and 0 < path.stat().st_size <= 2048,
                "missing or unsafe SDK purge record")
        saved = read(path)
        require(saved == record and all(type(saved[key]) is type(value) for key, value in record.items()),
                "SDK purge record identity differs")
    return len(expected)


def deterministic_range_sha256(off: int, length: int, salt: int = 0) -> str:
    """Public stock webseed's reproducible bytes, not a downloaded copy."""
    mask = (1 << 64) - 1
    data = bytearray(length)
    for i in range(length):
        pos = off + i
        word = ((pos // 8 + 1 + salt) * 0x9e3779b97f4a7c15) & mask
        word ^= word >> 29
        word = (word * 0xbf58476d1ce4e5b9) & mask
        data[i] = (word >> (8 * (pos % 8))) & 255
    return hashlib.sha256(data).hexdigest()


def verify_cold_followup(cold_dir: Path, purge_dir: Path, action: dict,
                         digest: str, protected: dict, size: int) -> None:
    proof = read(cold_dir / "action.json")
    final = read(cold_dir / "result.json")
    require(proof["original_volume_readonly"] == action["volume"] and
            proof["scope"] == action["scope"] and
            proof["purge_plan_sha256"] == digest and
            proof["protected_final"] == protected and
            proof["pinned_owner_sha256"] == action["immutable_cli_sha256"],
            "separate cold proof uses other volume, owner, plan or final")
    require(proof["read_only"] is True and
            proof["provider_mutations_allowed"] == 0 and
            proof["cloud_session_uploads_allowed"] == 0,
            "separate cold proof permits cloud writes")
    offsets = [0, size // 2, size - 32768]
    require(proof["expected_size"] == size == 268435419 and
            proof["read_offsets"] == offsets and
            proof["per_range_timeout_seconds"] == 180,
            "unexpected separate cold size/range/timeout")
    require(final["passed"] is True and final["phase"] == "read-only-check" and
            final["read_only"] is True and
            final["purge_was_not_replayed"] is True and
            final["erofs"] is True and final["mount_absent"] is True and
            final["original_manifest_exact"] is True and
            final["runtime"] == "exited" and final["oom"] is False and
            final["jwt_discarded"] is True and final["snapshot_copied"] is True and
            "error_type" not in final,
            "separate cold terminal safety gates failed")
    ranges = final["range_proofs"]
    require(type(ranges) is list and len(ranges) == 3,
            "incomplete separate cold ranges")
    for row, off in zip(ranges, offsets):
        elapsed = row["elapsed_seconds"]
        require(row["offset"] == off and row["bytes"] == 32768 and
                row["sha256"] == deterministic_range_sha256(off, 32768) and
                type(elapsed) in (float, int) and 0 < elapsed < 180,
                "separate cold range identity, data or timing mismatch")
    require((cold_dir / "snapshot").is_dir() and
            (purge_dir / "snapshot").is_dir(),
            "durable post-purge evidence snapshots missing")


MULTIFILE_FINALS = {
    "files/large-bundle/alpha.bin": (167772123, 0),
    "files/large-bundle/nested/beta.bin": (234881077, 29),
}
LARGE_512_FINALS = {"files/large-ordinary.bin": (FINAL_BYTES, 0)}
INTERRUPTED_512_PASSES = 2


def verify_multifile_gc(gc_dir, plan, gc_action, action, original_plan, original_sha):
    raw = original_plan.read_bytes()
    original = json.loads(raw)
    require(hashlib.sha256(raw).hexdigest() == original_sha == gc_action["gc_plan_sha256"],
            "original multifile GC plan seal changed")
    require(original["Scope"] == plan["Scope"] and original["SourceObjects"] == 106 and
            original["SourceBytes"] == 222298112 and original["FinalBytes"] == 402653200,
            "original multifile inventory changed")
    files = original["Files"]
    require(sorted(len(f["Sources"]) for f in files) == [34, 72],
            "wrong original source distribution")
    sources = {s["Key"]: s for f in files for s in f["Sources"]}
    require(sources == {s["Key"]: s for s in plan["Sources"]} and len(sources) == 106 and
            all(s["Identity"]["Size"] == 2097152 for s in sources.values()),
            "source identities changed from multifile GC")
    confirms = read(gc_dir / "pass-5-tx.json")
    require(confirms["Plan"] == original and confirms["PlanSHA256"] == original_sha and
            confirms["MaxSourcesPerPass"] == 24 and confirms["Phase"] == "complete" and
            confirms["Attempts"] == dict.fromkeys(sources, "confirmed"),
            "completed multifile GC receipt differs")
    finals = {f["Final"]["Key"]: f["Final"] for f in files}
    require(finals == gc_action["protected_finals"] == action["protected_finals"] and
            {k: v["Identity"]["Size"] for k, v in finals.items()} ==
            {k: size for k, (size, _) in MULTIFILE_FINALS.items()}, "protected finals changed")
    return finals


def verify_interrupted_512_gc(gc_dir, stopped_dir, review_dir, action, result, original, original_sha):
    stopped_action = read(stopped_dir / "action.json")
    stopped = read(stopped_dir / "result.json")
    file, = original["Files"]
    scope = original["Scope"]
    require(stopped["passed"] is False and stopped["phase"] == "soft-delete-pass-3" and
            stopped["runtime"] == "exited" and stopped["snapshot_copied"] is True and
            stopped["jwt_discarded"] is True and stopped["oom"] is False and
            stopped_action["scope"] == scope and stopped_action["gc_plan_sha256"] == original_sha and
            stopped_action["protected_final"] == file["Final"] and
            stopped_action["exact_soft_delete_targets"] == file["Sources"] and
            stopped_action["per_pass_limits"] == PASSES and stopped_action["max_sources_per_pass"] == 24 and
            stopped_action["max_soft_delete_posts"] == OBJECTS and
            stopped_action["max_upload_posts"] == stopped_action["max_purge_posts"] == 0 and
            stopped_action["no_replay_after_unknown"] is True,
            "interrupted 512 MiB historical actor changed")
    snapshot = stopped_dir / "snapshot"
    receipt = (stopped_dir / f"pass-{INTERRUPTED_512_PASSES}-tx.json").read_bytes()
    require(receipt == (snapshot / "queue" / f"gc-tx-{original_sha}.json").read_bytes() ==
            (gc_dir / "paused-tx.json").read_bytes() and
            hashlib.sha256(receipt).hexdigest() == action["original_paused_tx_sha256"],
            "interrupted 512 MiB receipt changed after the last confirmed pass")
    queue_seal = json.loads(receipt)["ExecutionQueueSHA256"]
    require(re.fullmatch(r"[0-9a-f]{64}", queue_seal), "invalid 512 MiB execution queue seal")
    require(result["original_actor_passed"] is False and
            result["historical_confirmed"] == sum(PASSES[:INTERRUPTED_512_PASSES]),
            "interrupted 512 MiB historical result changed")
    verify_512_resume_review(review_dir, action, stopped_action["volume"],
                             read(snapshot / "state" / "transfer-budget.json"),
                             original, original_sha, INTERRUPTED_512_PASSES)
    return stopped, queue_seal


def verify_512_resume_review(review_dir, action, stopped_volume, old_budget, original, original_sha, completed,
                             *, failed_writer=None):
    review_action = read(review_dir / "action.json")
    review_raw = (review_dir / "result.json").read_bytes()
    review = json.loads(review_raw)
    file, = original["Files"]
    sources = sorted(file["Sources"], key=lambda s: s["Key"])
    confirmed = sum(PASSES[:completed])
    remaining = sources[confirmed:]
    scope = original["Scope"]
    minimum_payload = FINAL_BYTES + len(remaining) * BLOCK
    checked_budget = review["ledger"]
    require(review_action["scope"] == scope and review_action["plan_sha256"] == original_sha and
            review_action["original_volume_readonly"] == stopped_volume and
            action["original_failed_volume"] == (failed_writer or stopped_volume) and
            review_action["volume"] == action["prior_snapshot_read_only"] and
            len({stopped_volume, review_action["volume"], action["volume"]}) == 3 and
            review_action["max_cloud_posts"] == 0 and review_action["normal_tls"] is True and
            review_action["original_ledger"] == old_budget and
            review_action["minimum_payload"] == minimum_payload and
            hashlib.sha256(review_raw).hexdigest() == action["latest_get_proof_sha256"],
            "512 MiB resume uses different GET-only review inputs")
    require(review["passed"] is True and review["cli_exit"] == review["cloud_posts"] == 0 and
            review["verified_final_objects"] == 1 and review["verified_active_sources"] == len(remaining) and
            review["verified_trash_sources"] == confirmed and review["helpers_terminal"] is True and
            review["non_budget_bytes_exact"] is True and review["original_ledger_exact"] is True and
            review["runtime"] == "exited" and review["oom"] is False and review["jwt_discarded"] is True,
            "512 MiB GET-only review is incomplete")
    checked = (f"CHUNKFS_GC_INTERRUPTED_GET_ONLY_PASS phase=paused finals=1 active_sources={len(remaining)} "
               f"trashed_sources={confirmed} active_source_bytes={len(remaining) * BLOCK} "
               f"trash_source_bytes={confirmed * BLOCK} cloud_mutations=0 resume_authorized=false")
    require(checked in (review_dir / "review.log").read_text(encoding="utf-8").splitlines() and
            checked_budget == action["initial_transfer_budget"] and
            old_budget["Scope"] == scope and old_budget["MaximumBytes"] == 24000000000 and
            checked_budget == dict(old_budget, ReservedBytes=checked_budget["ReservedBytes"],
                                   AttemptedOps=checked_budget["AttemptedOps"]) and
            0 <= old_budget["ReservedBytes"] < checked_budget["ReservedBytes"] <= old_budget["MaximumBytes"] and
            checked_budget["ReservedBytes"] - old_budget["ReservedBytes"] == review["added_payload"] >= minimum_payload and
            checked_budget["AttemptedOps"] > old_budget["AttemptedOps"],
            "512 MiB GET-only proof or cumulative ledger changed")
    remaining_keys = [source["Key"] for source in remaining]
    require(action["scope"] == scope and action["gc_plan_sha256"] == original_sha and
            action["protected_final"] == file["Final"] and action["max_sources_per_pass"] == 24 and
            action["max_upload_posts"] == action["max_purge_posts"] == 0 and action["no_replay_after_unknown"] is True and
            action["already_confirmed"] == confirmed and action["per_pass_limits"] == PASSES[completed:] and
            action["max_soft_delete_posts"] == len(remaining) and
            action["exact_soft_delete_targets"] == remaining and
            action["expected_delete_keys_per_pass"] ==
            [remaining_keys[i:i+24] for i in range(0, len(remaining_keys), 24)] and
            action["normal_tls"] is True, "512 MiB resume changes the untouched target set")


def verify_512_readonly_hops(review, snapshot, volume, budget, original_sha, volumes):
    # Interrupted or partial reads can spend payload between the stopped
    # writer and its successful full review, without advancing the receipt.
    root = review / "prior-reads"
    if not root.exists():
        return volume, budget
    tx_file = f"gc-tx-{original_sha}.json"
    paused = (snapshot / "queue" / tx_file).read_bytes()
    fence = (snapshot / "queue" / "gc-active.json").read_bytes()
    for i, folder in enumerate(sorted(root.iterdir()), 1):
        require(folder.is_dir() and folder.name == f"{i:03d}", "512 MiB read-only history is not contiguous")
        action, evidence = (read(folder / name) for name in ("action.json", "result.json"))
        updated = read(folder / "state" / "transfer-budget.json")
        require(action["scope"] == budget["Scope"] and action["gc_plan_sha256"] == original_sha and
                action["original_volume_readonly"] == volume and action["volume"] not in volumes and
                action["normal_tls"] is True and action["max_cloud_posts"] == 0 and
                action["original_ledger"] == budget and evidence["cloud_posts"] == 0 and
                evidence["runtime"] == "exited" and evidence["oom"] is False and
                evidence["non_budget_bytes_exact"] is True, "512 MiB read-only hop authority or origin differs")
        require((folder / "queue" / tx_file).read_bytes() == paused and
                (folder / "queue" / "gc-active.json").read_bytes() == fence and
                (folder / "sdk-pending.sha256").read_bytes() == b"",
                "512 MiB read-only hop changed the paused receipt, fence or SDK pending inventory")
        require(updated == evidence["ledger"] and
                updated == dict(budget, ReservedBytes=updated["ReservedBytes"], AttemptedOps=updated["AttemptedOps"]) and
                budget["ReservedBytes"] <= updated["ReservedBytes"] <= budget["MaximumBytes"] and
                budget["AttemptedOps"] <= updated["AttemptedOps"],
                "512 MiB read-only hop lost charged reads")
        volume, budget = action["volume"], updated
        volumes.add(volume)
    return volume, budget


def verify_512_daemon_stops(gc_dir, gc_action, original, original_sha, ordered, queue_seal, daemon_stops):
    """Validate each stopped actor's effects and its fresh independent review."""
    completed = INTERRUPTED_512_PASSES
    interrupted_passes = {}
    first = read(daemon_stops[0][0] / "action.json")
    volumes = {first["original_failed_volume"], first["prior_snapshot_read_only"]}
    for i, (actor, review) in enumerate(daemon_stops):
        action = read(actor / "action.json")
        stop = read(actor / "stop.json")
        after_dir = daemon_stops[i+1][0] if i+1 < len(daemon_stops) else gc_dir
        after_action = read(after_dir / "action.json") if after_dir != gc_dir else gc_action
        end = stop["completed_passes"]
        require(type(end) is int and completed <= end < len(PASSES) and
                stop["container"] == action["container"] and stop["volume"] == action["volume"] and
                stop["interrupted_pass"] == end+1 and stop["runtime"] == "exited" and stop["exit_code"] == 255 and
                stop["oom"] is False and stop["sdk_pending"] == 0 and stop["local_audit_only"] is True,
                "512 MiB daemon-stop evidence differs")
        prefix = sum(PASSES[:end])
        snapshot = actor / "stopped-snapshot"
        raw = (snapshot / "queue" / f"gc-tx-{original_sha}.json").read_bytes()
        tx = json.loads(raw)
        exact = actor / f"pass-{end}-tx.json" if completed < end else actor / "paused-tx.json"
        require(raw == exact.read_bytes() == (after_dir / "paused-tx.json").read_bytes() and
                hashlib.sha256(raw).hexdigest() == stop["tx_sha256"] == after_action["original_paused_tx_sha256"] and
                tx["Version"] == 1 and tx["Plan"] == original and tx["PlanSHA256"] == original_sha and
                tx["ExecutionQueueSHA256"] == queue_seal and tx["MaxSourcesPerPass"] == 24 and
                tx["Phase"] == "paused" and tx["Attempts"] == dict.fromkeys(ordered[:prefix], "confirmed") and
                read(snapshot / "queue" / "gc-active.json") == {"Version": 1, "PlanSHA256": original_sha} and
                (snapshot / "sdk-pending.sha256").read_bytes() == b"",
                "512 MiB daemon-stop receipt or fence differs")
        require(not (actor / f"pass-{end+1}-tx.json").exists(),
                "512 MiB interrupted pass also claims a completed receipt")
        for n in range(completed+1, end+1):
            count = sum(PASSES[:n])
            log = (actor / f"pass-{n}.log").read_text(encoding="utf-8").splitlines()
            expected = (f"CHUNKFS_GC_EXECUTION_LOCAL_COMMIT action=resume-completion-gc phase=paused "
                        f"source_objects={OBJECTS} confirmed_objects={count} complete=false approval_sha256={original_sha}")
            require(expected in log, "512 MiB interrupted actor's commit log differs")
            interrupted_passes[n] = actor
        before = action["initial_transfer_budget"]
        budget = read(snapshot / "state" / "transfer-budget.json")
        require(budget == stop["ledger"] and
                budget == dict(before, ReservedBytes=budget["ReservedBytes"], AttemptedOps=budget["AttemptedOps"]) and
                before["ReservedBytes"] <= budget["ReservedBytes"] <= budget["MaximumBytes"] and
                before["AttemptedOps"] <= budget["AttemptedOps"], "512 MiB interrupted actor's ledger regressed")
        require(action["volume"] not in volumes, "512 MiB history reuses an earlier volume")
        volumes.add(action["volume"])
        donor, checked_start = verify_512_readonly_hops(review, snapshot, action["volume"], budget,
                                                        original_sha, volumes)
        verify_512_resume_review(review, after_action, donor, checked_start, original, original_sha, end,
                                  failed_writer=action["volume"])
        require(after_action["prior_snapshot_read_only"] not in volumes,
                "512 MiB history reuses an earlier volume")
        volumes.add(after_action["prior_snapshot_read_only"])
        completed = end
    require(gc_action["volume"] not in volumes, "512 MiB terminal actor reuses a prior volume")
    return interrupted_passes, completed


def verify_512_gc(gc_dir, plan, gc_action, gc_result, original_plan, original_sha, *,
                  stopped_dir=None, review_dir=None, daemon_stops=()):
    require((stopped_dir is None) == (review_dir is None) and (not daemon_stops or stopped_dir is not None),
            "incomplete 512 MiB GC history")
    raw = original_plan.read_bytes()
    original = json.loads(raw)
    scope = plan["Scope"]
    require(hashlib.sha256(raw).hexdigest() == original_sha == gc_action["gc_plan_sha256"],
            "original 512 MiB GC plan seal changed")
    require(gc_result["passed"] is True and gc_result["trash_proofs"] == OBJECTS and
            gc_result["final_only_verified"] is True and gc_result["runtime"] == "exited" and
            gc_result["oom"] is False and gc_result["jwt_discarded"] is True,
            "512 MiB provider Trash and final review is incomplete")
    require(plan["Version"] == 1 and plan["Backend"] == "sberdisk" and
            plan["DryRun"] is True and plan["MutationAuthorized"] is False and
            plan["RequiresFreshReview"] is True, "unexpected 512 MiB purge plan authority")
    require(original["Scope"] == scope == gc_action["scope"] and
            original["SourceObjects"] == plan["SourceObjects"] == OBJECTS and
            original["SourceBytes"] == plan["SourceBytes"] == SOURCE_BYTES and
            original["FinalBytes"] == plan["FinalBytes"] == FINAL_BYTES,
            "original 512 MiB inventory changed")
    require(gc_action["max_sources_per_pass"] == 24 and
            gc_action["max_upload_posts"] == gc_action["max_purge_posts"] == 0 and
            gc_action["no_replay_after_unknown"] is True,
            "512 MiB GC dispatch bounds changed")
    file, = original["Files"]
    protected = file["Final"]
    require(re.fullmatch(r"[0-9a-f]{32}", file["VolumeID"]) and re.fullmatch(r"[0-9a-f]{32}", file["ID"]),
            "invalid 512 MiB manifest binding")
    keys, ids = set(), set()
    require(protected == gc_action["protected_final"] and protected["Key"] in LARGE_512_FINALS and
            exact_object(protected, scope, "files/", ids, keys) == FINAL_BYTES,
            "512 MiB protected final changed")
    require(len(file["Sources"]) == OBJECTS and
            all(exact_object(s, scope, "chunkfs/" + file["VolumeID"] + "/", ids, keys) == BLOCK
                for s in file["Sources"]), "512 MiB source identity changed")
    require(plan["Sources"] == sorted(file["Sources"], key=lambda s: s["Key"]),
            "512 MiB Trash target identity or order changed")
    context, = plan["Contexts"]
    context_file, = context["Files"]
    require(context["SourceObjects"] == 0 and context_file["Sources"] in (None, []) and
            context_file["ID"] == file["ID"] and context_file["VolumeID"] == file["VolumeID"] and
            context_file["Final"] == protected, "512 MiB final-only plan binding changed")

    historical = queue_seal = None
    interrupted_passes = {}
    ordered = sorted(s["Key"] for s in file["Sources"])
    if stopped_dir is None:
        require(gc_action["per_pass_limits"] == PASSES and gc_action["max_soft_delete_posts"] == OBJECTS and
                gc_action["exact_soft_delete_targets"] == file["Sources"], "512 MiB GC dispatch bounds changed")
    elif not daemon_stops:
        historical, queue_seal = verify_interrupted_512_gc(
            gc_dir, stopped_dir, review_dir, gc_action, gc_result, original, original_sha)
    else:
        first = daemon_stops[0][0]
        first_action = read(first / "action.json")
        historical, queue_seal = verify_interrupted_512_gc(
            first, stopped_dir, review_dir, first_action,
            {"original_actor_passed": False, "historical_confirmed": first_action["already_confirmed"]},
            original, original_sha)
        interrupted_passes, completed = verify_512_daemon_stops(
            gc_dir, gc_action, original, original_sha, ordered, queue_seal, daemon_stops)
        require(gc_result["original_actor_passed"] is False and
                gc_result["historical_confirmed"] == sum(PASSES[:completed]),
                "512 MiB terminal actor changed historical confirmations")
    for number, count in enumerate(accumulate(PASSES), 1):
        from_stopped = stopped_dir is not None and number <= INTERRUPTED_512_PASSES
        tx_path = (stopped_dir if from_stopped else interrupted_passes.get(number, gc_dir)) / f"pass-{number}-tx.json"
        pass_result = historical if from_stopped else gc_result
        tx = read(tx_path)
        phase = "complete" if count == OBJECTS else "paused"
        require(tx["Plan"] == original and tx["PlanSHA256"] == original_sha and
                tx["MaxSourcesPerPass"] == 24 and tx["Phase"] == phase and
                tx["Attempts"] == dict.fromkeys(ordered[:count], "confirmed") and
                (number in interrupted_passes or pass_result[f"pass_{number}"] == {"phase": phase, "confirmed_total": count}) and
                (queue_seal is None or tx["ExecutionQueueSHA256"] == queue_seal),
                "512 MiB GC pass receipt differs")

    snapshot = gc_dir / "snapshot"
    purge_raw = (gc_dir / "purge-plan.json").read_bytes()
    require(json.loads(purge_raw) == plan and hashlib.sha256(purge_raw).hexdigest() == gc_result["purge_plan_sha256"] and
            (snapshot / "post-gc-review" / "trash.json").read_bytes() == purge_raw,
            "512 MiB Trash review differs from the terminal snapshot")
    require(gc_result["snapshot_copied"] is True and gc_result["helpers_terminal"] is True and
            gc_result["original_evidence_retained"] is True and
            (snapshot / "queue" / f"gc-tx-{original_sha}.json").read_bytes() == tx_path.read_bytes(),
            "512 MiB GC snapshot does not retain the completed receipt")
    start, ledger = gc_action["initial_transfer_budget"], gc_result["ledger"]
    require(read(snapshot / "state" / "transfer-budget.json") == ledger and
            start["Scope"] == ledger["Scope"] == scope and
            start["MaximumBytes"] == ledger["MaximumBytes"] == 24000000000 and
            start["ReservedBytes"] < ledger["ReservedBytes"] <= ledger["MaximumBytes"] and
            start["AttemptedOps"] < ledger["AttemptedOps"], "512 MiB GC ledger changed")
    manifest = read(snapshot / "state" / "volumes" / file["ID"] / "manifest.json")
    final = manifest["Final"]
    require(manifest["VolumeID"] == file["VolumeID"] and
            all(not manifest.get(k) for k in ("Blocks", "Retired", "Superseded", "Records", "Pending")) and
            final["GCDone"] is True and final["Pruning"] is True and final["Verified"] is True and
            final["Key"] == protected["Key"] and final["Size"] == FINAL_BYTES and
            final["SHA256"] == protected["SHA256"], "512 MiB final manifest is not final-only")
    return {protected["Key"]: protected}


def verify_cold_ranges(run, fixtures):
    ranges = run["range_proofs"]
    require(type(ranges) is list and len(ranges) == 3 * len(fixtures), "incomplete cold ranges")
    expected = {
        (key, offset): deterministic_range_sha256(offset, 32768, salt)
        for key, (size, salt) in fixtures.items()
        for offset in (0, size // 2, size - 32768)
    }
    observed = {(r["key"], r["offset"]): r["sha256"] for r in ranges}
    require(observed == expected and all(r["bytes"] == 32768 for r in ranges),
            "cold range content differs")


def verify_stopped_512_cold(cold_dir, purge_dir, action, digest, final, sources):
    stop = read(purge_dir / "stop.json")
    proof, result = (read(cold_dir / name) for name in ("action.json", "result.json"))
    require(not (purge_dir / "result.json").exists() and stop["no_controller_result"] is True
            and stop["phase"] == "post-purge-pre-cold" and stop["exit"] == 255 and stop["oom"] is False
            and stop["container"] == action["container"] and stop["volume"] == action["volume"],
            "unexpected stopped purge runtime evidence")
    require(proof["original_volume_readonly"] == action["volume"] and proof["volume"] != action["volume"]
            and proof["scope"] == action["scope"] and proof["purge_plan_sha256"] == digest
            and proof["protected_final"] == final and re.fullmatch(r"[a-f0-9]{64}", proof["owner_sha256"])
            and proof["read_only"] is True and proof["provider_mutations_allowed"] == 0
            and proof["read_offsets"] == [0, FINAL_BYTES // 2, FINAL_BYTES - 32768],
            "separate 512 MiB cold authority differs")
    require(all(result.get(key) is True for key in ("passed", "completed_get_only", "erofs", "mount_absent",
                    "helpers_terminal", "same_terminal_receipt", "original_local_evidence_exact",
                    "snapshot_copied", "jwt_discarded"))
            and result["provider_mutations_allowed"] == 0 and result["cold_ranges"] == 3
            and result["runtime"] == "exited" and result["oom"] is False,
            "separate 512 MiB cold acceptance failed")
    verify_cold_ranges(result, LARGE_512_FINALS)
    stopped, current = purge_dir / "snapshot", cold_dir / "snapshot"
    receipt_path = "queue/purge-tx-" + digest + ".json"
    receipt = (purge_dir / "pass-8-tx.json").read_bytes()
    require((stopped / receipt_path).read_bytes() == (current / receipt_path).read_bytes() == receipt
            and hashlib.sha256(receipt).hexdigest() == stop["terminal_receipt_sha256"] == proof["terminal_receipt_sha256"],
            "separate cold changed the terminal purge receipt")
    completed_log = (cold_dir / "completed.log").read_text(encoding="utf-8")
    require("CHUNKFS_PURGE_LOCAL_COMMIT phase=complete source_objects=172 confirmed_objects=172 "
            "complete=true quota_observed=true observed_available_delta=360710144" in completed_log,
            "completed purge GET-only marker is missing")
    ledger_path = "state/transfer-budget.json"
    before, after = read(stopped / ledger_path), read(current / ledger_path)
    cost = after["ReservedBytes"] - before["ReservedBytes"]
    require(before == stop["prior_ledger"] == proof["prior_ledger"] and after == result["ledger"]
            and after["Scope"] == before["Scope"] == proof["scope"]
            and after["MaximumBytes"] == before["MaximumBytes"] == action["prior_ledger"]["MaximumBytes"]
            and FINAL_BYTES + 3*32768 <= cost <= 2*FINAL_BYTES + 6*32768
            and after["ReservedBytes"] <= after["MaximumBytes"]
            and before["ReservedBytes"] >= action["prior_ledger"]["ReservedBytes"]
            and after["AttemptedOps"] > before["AttemptedOps"] >= action["prior_ledger"]["AttemptedOps"],
            "separate 512 MiB cold ledger differs")
    snapshots = []
    for folder in (stopped, current):
        require(not (folder / "queue/purge-active.json").exists(), "purge fence still present")
        records = verify_sdk_purge_journal(folder / "journal", proof["scope"], sources)
        entries = list(folder.rglob("*"))
        require(all(not entry.is_symlink() for entry in entries), "symlink in purge snapshot")
        snapshots.append({path.relative_to(folder).as_posix(): path for path in entries if path.is_file()
                          and path.relative_to(folder).as_posix() != ledger_path})
    previous, reviewed = snapshots
    require(previous.keys() == reviewed.keys()
            and all(path.read_bytes() == reviewed[name].read_bytes() for name, path in previous.items()),
            "separate cold changed non-budget purge evidence")
    return records


def verify_purge_chain(gc_dir: Path, purge_dir: Path, cold_dir: Path | None = None,
                       *, original_plan: Path | None = None, original_sha: str | None = None,
                       rotation_dir: Path | None = None, large_512: bool = False,
                       stopped_gc_dir: Path | None = None, gc_review_dir: Path | None = None,
                       daemon_stops=()):
    sealed = original_plan is not None
    multifile = sealed and not large_512
    require(sealed == (original_sha is not None) and (not large_512 or sealed) and
            (multifile or rotation_dir is None) and not (multifile and cold_dir is not None) and
            (stopped_gc_dir is None) == (gc_review_dir is None) and (large_512 or stopped_gc_dir is None) and
            (not daemon_stops or stopped_gc_dir is not None),
            "inconsistent audit arguments")
    source_count = OBJECTS if large_512 else 106 if multifile else 69
    gc_result = read(gc_dir / "result.json")
    gc_action = read(gc_dir / "action.json")
    plan_bytes = (gc_dir / "purge-plan.json").read_bytes()
    plan = json.loads(plan_bytes)
    digest = hashlib.sha256(plan_bytes).hexdigest()
    action = read(purge_dir / "action.json")
    require(gc_result["passed"] is True and gc_result["trash_proofs"] == source_count and
            gc_result["final_only_verified"] is True and
            gc_result["runtime"] == "exited" and gc_result["oom"] is False and
            gc_result["jwt_discarded"] is True, "previous GC not safely accepted")
    require(digest == gc_result["purge_plan_sha256"] == action["purge_plan_sha256"],
            "canonical purge plan digest changed")
    require(plan["Version"] == 1 and plan["Backend"] == "sberdisk" and
            plan["DryRun"] is True and plan["MutationAuthorized"] is False and
            plan["RequiresFreshReview"] is True, "unexpected purge plan authority")
    require(gc_action["scope"] == plan["Scope"] == action["scope"], "scope changed")
    gc_volume = gc_action["volume"]
    if rotation_dir is not None:
        rotation = read(rotation_dir / "result.json")
        prior = gc_result["ledger"]
        require(rotation["passed"] is True and rotation["provider_calls"] == 0 and
                rotation["runtime"] == "exited" and rotation["oom"] is False and
                rotation["original_evidence_exact"] is True and rotation["old_volume"] == gc_volume and
                rotation["old_ledger"] == prior and prior["MaximumBytes"] == 12000000000 and
                rotation["new_ledger"] == action["prior_ledger"] == dict(prior, MaximumBytes=16000000000),
                "rotated cumulative ledger differs from GC")
        gc_volume = rotation["rotated_volume"]
        require(gc_volume != gc_action["volume"], "rotation source was reused")
    elif sealed:
        require(action["prior_ledger"] == gc_result["ledger"], "original cumulative ledger differs from GC")
    require(action["original_volume_readonly"] == gc_volume,
            "GC volume was not retained read-only")
    require(action["max_upload_posts"] == action["max_soft_delete_posts"] == 0 and
            action["no_uncertain_post_replay"] is True, "unapproved mutation/retry")
    src = plan["Sources"]
    keys = {x["Key"] for x in src}
    ids = {x["Identity"]["ID"] for x in src}
    require(len(keys) == len(ids) == len(src) == plan["SourceObjects"] == source_count, "source ID set mismatch")
    require(plan["SourceBytes"] == sum(x["Identity"]["Size"] for x in src),
            "source byte sum mismatch")
    require(src == action["exact_targets"], "action target identities changed")
    if multifile:
        protected_finals = verify_multifile_gc(gc_dir, plan, gc_action, action, original_plan, original_sha)
    elif large_512:
        protected_finals = verify_512_gc(gc_dir, plan, gc_action, gc_result, original_plan, original_sha,
                                         stopped_dir=stopped_gc_dir, review_dir=gc_review_dir, daemon_stops=daemon_stops)
        protected, = protected_finals.values()
        require(action["protected_final"] == protected, "512 MiB protected final changed in action")
    else:
        require({x["Key"]: x for x in src} == {x["Key"]: x for x in gc_action["exact_soft_delete_targets"]},
                "source identities changed from GC")
        protected = action["protected_final"]
        require(protected == gc_action["protected_final"], "protected final changed")
        protected_finals = {protected["Key"]: protected}
    require(keys.isdisjoint(protected_finals) and ids.isdisjoint(f["Identity"]["ID"] for f in protected_finals.values()),
            "final overlaps purge candidates")
    context, = plan["Contexts"]
    files = context["Files"]
    require(context["SourceObjects"] == 0 and len(files) == len(protected_finals) and
            all(f["Sources"] is None or f["Sources"] == [] for f in files) and
            {f["Final"]["Key"]: f["Final"] for f in files} == protected_finals and
            plan["FinalBytes"] == sum(f["Identity"]["Size"] for f in protected_finals.values()),
            "final-only provider review not retained")
    limit = action["per_pass"]
    require(type(limit) is int and 0 < limit <= 24 and
            (not sealed or limit == 24) and
            action["max_permanent_posts"] == len(keys), "purge cap changed")
    pass_counts = list(accumulate([min(limit, len(keys)-n)
                                   for n in range(0, len(keys), limit)]))
    prior_attempts = {}
    queue_digest = None
    quota_before = None
    last_tx = None
    for number, count in enumerate(pass_counts, 1):
        tx = read(purge_dir / f"pass-{number}-tx.json")
        require(tx["Version"] == 1 and tx["Plan"] == plan and
                tx["PlanSHA256"] == digest and tx["MaxSourcesPerPass"] == limit,
                "transaction receipt plan mismatch")
        sha = tx["ExecutionQueueSHA256"]
        require(type(sha) is str and len(sha) == 64, "queue seal unavailable")
        if queue_digest is None:
            queue_digest = sha
        require(queue_digest == sha, "purge queue identity changed")
        phase = "complete" if number == len(pass_counts) else "paused"
        require(tx["Phase"] == phase, "unexpected purge phase")
        attempts = tx["Attempts"]
        require(type(attempts) is dict and len(attempts) == count and
                set(attempts).issubset(keys) and set(attempts.values()) == {"confirmed"},
                "unconfirmed, missing or unknown purge target")
        if sealed:
            require(set(attempts) == {s["Key"] for s in src[:count]}, "purge target order changed")
        require(all(attempts.get(key) == status for key, status in prior_attempts.items()),
                "purge confirmation history regressed")
        if quota_before is None:
            quota_before = tx["QuotaBefore"]
        require(tx["QuotaBefore"] == quota_before, "quota baseline changed")
        log = (purge_dir / f"pass-{number}.log").read_text(encoding="utf-8")
        require("CHUNKFS_PURGE_LOCAL_COMMIT" in log and
                f"phase={phase}" in log and
                f"confirmed_objects={count}" in log and
                f"source_objects={len(keys)}" in log, "purge log/receipt mismatch")
        prior_attempts = attempts
        last_tx = tx
    require(set(prior_attempts) == keys and last_tx["QuotaObserved"] is True,
            "incomplete purge or missing quota proof")
    before = last_tx["QuotaBefore"]["AvailableBytes"]
    after = last_tx["QuotaAfter"]["AvailableBytes"]
    require(type(before) is int and type(after) is int and
            after-before == plan["SourceBytes"] ==
            action["expected_quota_delta_bytes"],
            "measured released quota does not match exact source bytes")
    final_result_file = purge_dir / "result.json"
    sdk_records = 0
    if cold_dir is None:
        if final_result_file.exists():
            run = read(final_result_file)
            require(run["passed"] is True and
                    run["available_delta"] == plan["SourceBytes"] and
                    run["cold_ranges"] == 3 * len(protected_finals) and run["erofs"] is True and
                    run["mount_absent"] is True and run["runtime"] == "exited" and
                    run["oom"] is False and run["jwt_discarded"] is True and
                    run["original_local_evidence_exact"] is True and
                    run["same_terminal_receipt"] is True and
                    run["snapshot_copied"] is True and
                    run["helpers_terminal"] is True,
                    "terminal controller/cold FUSE not accepted")
            if sealed:
                verify_cold_ranges(run, LARGE_512_FINALS if large_512 else MULTIFILE_FINALS)
                snapshot = purge_dir / "snapshot"
                copy = snapshot / "queue" / ("purge-tx-" + digest + ".json")
                require(copy.read_bytes() == (purge_dir / f"pass-{len(pass_counts)}-tx.json").read_bytes(),
                        "terminal receipt bytes changed")
                initial = action["prior_ledger"]
                ledger = run["ledger"]
                require(read(snapshot / "state" / "transfer-budget.json") == ledger and
                        initial["Scope"] == ledger["Scope"] == plan["Scope"] and
                        initial["MaximumBytes"] == ledger["MaximumBytes"] and
                        initial["ReservedBytes"] < ledger["ReservedBytes"] <= ledger["MaximumBytes"] and
                        initial["AttemptedOps"] < ledger["AttemptedOps"],
                        "terminal cumulative ledger differs")
                if large_512:
                    sdk_records = verify_sdk_purge_journal(snapshot / "journal", plan["Scope"], src)
        cold_accepted = final_result_file.exists()
    elif large_512:
        sdk_records = verify_stopped_512_cold(cold_dir, purge_dir, action, digest, protected, src)
        cold_accepted = True
    else:
        require(final_result_file.is_file(), "original purge result is absent")
        run = read(final_result_file)
        # Retain the exact historical FAIL rather than rewriting test evidence.
        require(run["passed"] is False and
                run["phase"] == "cold-kernel-final" and
                run["error_type"] == "TimeoutExpired" and
                run["available_delta"] == plan["SourceBytes"] and
                run["same_terminal_receipt"] is True and
                run["runtime"] == "exited" and run["oom"] is False and
                run["jwt_discarded"] is True and run["snapshot_copied"] is True and
                [run[f"pass_{i}"]["confirmed_total"] for i in (1, 2, 3)] == pass_counts and
                run["pass_3"]["phase"] == "complete",
                "original failed controller has unexpected outcome")
        verify_cold_followup(cold_dir, purge_dir, action,
                             digest, protected, plan["FinalBytes"])
        cold_accepted = True
    return {
        "purge_receipt_chain_consistent": True,
        "count": len(keys),
        "pass_confirmations": pass_counts,
        "released_quota_bytes": after-before,
        "plan_sha256": digest,
        "terminal_cold_fuse_verified": cold_accepted,
        "separate_cold_followup_verified": cold_dir is not None and cold_accepted,
        "historical_purge_controller_passed": None if not final_result_file.exists()
                                             else read(final_result_file)["passed"],
        "combined_acceptance_passed": bool(cold_accepted and (final_result_file.exists() or large_512 and cold_dir is not None)),
        "exact_native_sdk_purge_records": sdk_records,
        "no_provider_calls_by_this_auditor": True,
    }


def main():
    a = argparse.ArgumentParser(description=__doc__)
    a.add_argument("--gc", type=Path, required=True)
    a.add_argument("--purge", type=Path, required=True)
    a.add_argument("--cold", type=Path, default=None,
                   help="optional separate cold-FUSE proof after the original controller stopped")
    a.add_argument("--original-plan", type=Path, help="canonical GC plan for the 106- or 172-source case")
    a.add_argument("--original-plan-sha256", help="independently reviewed SHA-256 of that plan")
    a.add_argument("--large-512", action="store_true", help="require the 172-source 512 MiB proof")
    a.add_argument("--rotation", type=Path, help="optional offline ledger rotation evidence directory")
    a.add_argument("--stopped-gc", type=Path, help="original stopped 512 MiB GC evidence")
    a.add_argument("--gc-review", type=Path, help="independent GET-only evidence before 512 MiB GC resume")
    a.add_argument("--daemon-stop", nargs=2, type=Path, action="append", default=[],
                   metavar=("STOPPED_ACTOR", "GET_REVIEW"),
                   help="repeat in execution order for a later interrupted 512 MiB pass")
    args = a.parse_args()
    try:
        data = verify_purge_chain(args.gc, args.purge, args.cold, original_plan=args.original_plan,
                                  original_sha=args.original_plan_sha256, rotation_dir=args.rotation,
                                  large_512=args.large_512,
                                  stopped_gc_dir=args.stopped_gc, gc_review_dir=args.gc_review,
                                  daemon_stops=args.daemon_stop)
    except (OSError, TypeError, KeyError, ValueError, json.JSONDecodeError) as exc:
        print("PURGE_CHAIN_AUDIT_STOP: " + type(exc).__name__, file=sys.stderr)
        return 1
    print(json.dumps(data, indent=2))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
