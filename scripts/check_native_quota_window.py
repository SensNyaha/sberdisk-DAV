"""Verify that a native provider writer has released its quota window."""

import argparse
import json
from pathlib import Path
import re
import subprocess

from audit_completed_large_tiers import audit_native_three_gib
from audit_native_one_owner_lifecycle import (
    BLOCK, SIZE, audit as audit_one_owner, digest, integer, one, verify_inventory,
    verify_lifecycle_snapshot, verify_quota_snapshot,
)
from audit_native_shared_staging import (
    audit as audit_shared_staging, read_sealed_report, verify_inputs as verify_shared_inputs,
)
from collect_native_one_owner_lifecycle import (
    HEX, journal_bytes, read, require, sha, terminal_state, verify_sealed_inputs,
)
from native_terminal_unit_proof import INVOCATION, verify_terminal_unit
from review_native_three_gib_failure import review_failed_three_gib


WRITER_UNITS = ("sberdav-one-owner-live1g-*.service",
                "sberdav-shared-endurance-*.service",
                "sberdav-large-owned-????????????????.service",
                "sberdav-v1-stock3gib-????????????????-live.service")


def require_no_managed_writers():
    active = subprocess.check_output(
        ["systemctl", "list-units", "--type=service", "--plain", "--no-legend", "--no-pager",
         "--state=active,activating,reloading,deactivating", *WRITER_UNITS],
        text=True, timeout=15)
    require(not active.strip(), "a managed provider writer still holds the quota window")


def review_failed_quota(parent, plan, controller, proof, review_path, review_sha):
    observation = read_sealed_report(review_path, review_sha)
    if "pending_observation" in observation:
        return review_pending_block_quota(parent, plan, controller, proof, observation, review_path, review_sha)
    if "source_only_plan_sha256" in observation:
        return review_source_only_quota(parent, plan, controller, proof, observation, review_path, review_sha)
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
    inherited = plan.get("unresolved_predecessor_bytes", 0)
    require(integer(inherited, 0, 1 << 30), "invalid older unresolved quota reserve")
    return dict(review_sha256=review_sha, available_bytes=available, unresolved_bytes=inherited+limit)


def review_pending_block_quota(parent, actor, controller, proof, observed, report, report_sha):
    """Account for retained sources while reserving space for one unknown POST."""
    base = parent / "large-automatic-lifecycle"
    attempt = report.parent
    exit_path = attempt / "exit"
    require(report.is_absolute() and report.resolve() == report and not report.is_relative_to(parent)
            and not exit_path.is_symlink() and exit_path.read_bytes() == b"0\n",
            "pending block observation is not a separate successful run")
    _, terminal, snapshot_controller, snapshot_proof = verify_lifecycle_snapshot(
        parent, action_sha=controller["action_sha256"], invocation=proof["invocation"],
        review_sha=sha(parent / "terminal-review.json"), inventory_sha=observed["inventory_sha256"])
    scope = actor["scope"]
    require(proof["success"] is False and proof == snapshot_proof and controller == snapshot_controller
            and controller["unknown_post_replay"] is False and terminal["scope"] == scope
            and terminal["final_present"] is False and terminal["sdk_pending"] == 1
            and terminal["gc_transactions"] == terminal["purge_transactions"] == 0,
            "pending block terminal owner differs")

    job = read(one((base / "queue").glob("*.job"), "registered job differs"))
    manifest = read(one((base / "state/volumes").glob("*/manifest.json"), "pending volume differs"))
    require(job["State"] == "registered" and job["Attempts"] == 0
            and manifest["Size"] == actor["file_bytes"] == SIZE
            and manifest["BlockBytes"] == actor["block_bytes"] == BLOCK
            and manifest["Final"] is None and not manifest.get("Superseded")
            and re.fullmatch(r"[0-9a-f]{32}", manifest["VolumeID"]), "pending block manifest differs")
    pending = manifest["Pending"]
    index = pending["Block"]
    prefix = f"chunkfs/{manifest['VolumeID']}/block-"
    require(integer(index, 0, (SIZE-1)//BLOCK) and integer(manifest["Seq"], 0, (1 << 64)-2)
            and pending["Key"] == f"{prefix}{index:012d}-gen-{manifest['Seq']+1:020d}"
            and HEX.fullmatch(pending["SHA256"]), "unknown block generation differs")
    pd = digest("sberdisk-sandbox-upload-v1\0"+scope+"\0"+scope+"/"+pending["Key"])
    marker_path = one((base / "journal").glob("*.pending"), "pending SDK marker differs")
    marker = read(marker_path)
    require(marker_path.name == pd+".pending" and marker["version"] == 4 and marker["pathDigest"] == pd
            and marker["expectedSize"] == BLOCK and marker["sourceSha256"] == pending["SHA256"]
            and marker.get("multipartAcknowledged", False) is False and not marker.get("ownerSha256"),
            "pending SDK marker is not the original unacknowledged upload")

    refs = [*(manifest["Blocks"] or {}).values(), *(manifest["Retired"] or [])]
    count = len(refs)
    require(0 < count <= actor["max_source_objects"] <= 1024
            and terminal["source_refs"] == terminal["source_receipts_proved_locally"] ==
            terminal["sdk_upload_receipts"] == count == observed["retained_source_ids_matched_twice"]
            and len({r["Key"] for r in refs}) == count and all(r["Key"] != pending["Key"] for r in refs),
            "retained block count differs")
    predecessor = manifest["Blocks"][str(index)]
    predecessor_digest = digest("sberdisk-sandbox-upload-v1\0"+scope+"\0"+scope+"/"+predecessor["Key"])
    origin = read(one((base / "journal").glob(predecessor_digest+"-*.upload-owned"), "predecessor receipt differs"))
    records = [r for r in manifest["Records"] if r["Block"] == index]
    predecessor_file = attempt / "budget/predecessor.bin"
    require(observed["scope"] == scope and observed["pending_block"] == index
            and observed["multipart_acknowledged"] is False and observed["ordinary_final_absent"] is True
            and observed["complete_absence_listings"] == 2 and observed["pending_observation"] == dict(
                status="not_visible", expectedSize=BLOCK, sourceSha256=pending["SHA256"])
            and observed["reconstructed_sha256"] == pending["SHA256"]
            and observed["staged_records"] == len(records) > 0
            and observed["staged_bytes"] == sum(r["Length"] for r in records)
            and integer(observed["predecessor_id"], 1, (1 << 63)-1)
            and origin["fileId"] == observed["predecessor_id"] and origin["fileBytes"] == BLOCK
            and origin["sourceSha256"] == observed["predecessor_sha256"] == predecessor["SHA256"]
            and predecessor_file.is_file() and not predecessor_file.is_symlink()
            and predecessor_file.stat().st_size == BLOCK and sha(predecessor_file) == predecessor["SHA256"],
            "pending block observation does not match the retained proof")

    original = read(base / "state/transfer-budget.json")
    carried = read(attempt / "budget/transfer-budget.json")
    require(original == terminal["ledger"] == controller["ledger"]
            and carried == dict(original, ReservedBytes=original["ReservedBytes"]+2*(BLOCK+1),
                                AttemptedOps=original["AttemptedOps"]+32)
            and carried["ReservedBytes"] <= carried["MaximumBytes"]
            and carried["AttemptedOps"] <= actor["maximum_transfer_operations"]
            and observed["ledger"] == dict({k: v for k, v in carried.items() if k != "Version"},
                                          RemainingBytes=carried["MaximumBytes"]-carried["ReservedBytes"])
            and integer(observed["https_connections"], 1, 32) and integer(observed["mutations"], 0, 0),
            "pending block observation budget differs")

    before = read(base / "quota-before.json")
    admission = read_sealed_report(parent / "preflight-v3.json", actor["preflight_sha256"])
    after = observed["quota"]
    for row in (before, after):
        verify_quota_snapshot(row)
    retained = count * BLOCK
    inherited = actor["unresolved_predecessor_bytes"]
    require(integer(inherited, 0, SIZE) and before["AvailableBytes"] == admission["available_bytes"]
            and before["TotalBytes"] == after["TotalBytes"]
            and before["AvailableBytes"]-after["AvailableBytes"] == after["UsedBytes"]-before["UsedBytes"] == retained
            and observed["quota_stable"] is True and sha(report) == report_sha, "pending block quota differs")
    return dict(review_sha256=report_sha, preflight_available_bytes=before["AvailableBytes"],
                retained_bytes=retained, available_bytes=after["AvailableBytes"], pending_block_bytes=BLOCK,
                inherited_unresolved_bytes=inherited, unresolved_bytes=inherited+BLOCK)


def review_source_only_quota(parent, actor, controller, proof, observation, result_path, result_sha):
    base = parent / "large-automatic-lifecycle"
    attempt = result_path.parent
    plan_sha = observation["source_only_plan_sha256"]
    plan = read_sealed_report(attempt.parent / "metadata-only-plan.json", plan_sha)
    exit_path = attempt / "exit"
    require(not exit_path.is_symlink() and exit_path.read_bytes() == b"0\n",
            "source-only quota observer did not finish")
    terminal = read_sealed_report(parent / "terminal-review.json", plan["terminal_review_sha256"])
    inventory = read_sealed_report(parent / "terminal-inventory.json", plan["terminal_inventory_sha256"])
    verify_inventory(parent, inventory)
    scope = actor["scope"]
    require(plan["version"] == 1 and plan["scope"] == terminal["scope"] == scope
            and plan["action_sha256"] == terminal["action_sha256"] == controller["action_sha256"]
            and plan["invocation"] == proof["invocation"] and proof["success"] is False
            and terminal["journal_proof"] == proof and terminal["controller_result"] == controller
            and controller["unknown_post_replay"] is False
            and terminal["terminal_journal_sha256"] == inventory["terminal-journal.jsonl"]["sha256"]
            and terminal["files"] == len(inventory)
            and terminal["mount_absent"] is True and terminal["cgroup_absent"] is True
            and terminal["final_present"] is False and terminal["sdk_pending"] == 0
            and terminal["gc_transactions"] == terminal["purge_transactions"] == 0
            and read(base / "state/transfer-budget.json") == terminal["ledger"] == controller["ledger"],
            "source-only terminal evidence differs")

    queue = base / "queue"
    job = read(one(queue.glob("*.job"), "source-only registered job is missing or ambiguous"))
    require(job["State"] == "registered" and job["Attempts"] == 0
            and (base / "stock/hook.entered").is_file() and (base / "stock/hook.stopped").is_file()
            and (base / "stock/hook.abort").is_file() and not (base / "stock/hook.release").exists()
            and all(not read(queue / name)["Admissions"]
                    for name in ("cleanup-owned-policy.json", "owner-purge-policy.json")),
            "source-only callback, final or cleanup state differs")
    manifest_path = one((base / "state/volumes").glob("*/manifest.json"), "source-only volume is missing or ambiguous")
    manifest = read_sealed_report(manifest_path, plan["manifest_sha256"])
    volume, block = manifest["VolumeID"], manifest["BlockBytes"]
    require(volume == plan["volume"] and re.fullmatch(r"[a-f0-9]{32}", volume)
            and block == actor["block_bytes"] == 4 << 20 and manifest["Size"] == actor["file_bytes"]
            and manifest["Pending"] is None and manifest["Final"] is None
            and len(manifest["Records"] or []) == terminal["staged_records"],
            "source-only manifest differs")
    refs = [*(manifest["Blocks"] or {}).values(), *(manifest["Retired"] or [])]
    count = len(refs)
    require(0 < count <= actor["max_source_objects"] <= 1024
            and terminal["source_refs"] == terminal["source_receipts_proved_locally"] ==
            terminal["sdk_upload_receipts"] == count == len(plan["sources"]),
            "source-only count differs")
    keys, ids, expected = set(), set(), []
    journal = base / "journal"
    for ref, row in zip(sorted(refs, key=lambda ref: ref["Key"]), plan["sources"], strict=True):
        key, file_id = ref["Key"], row["id"]
        require(re.fullmatch(r"chunkfs/" + volume + r"/block-[0-9]{12,19}-gen-[0-9]{20}", key)
                and key == row["key"] and key not in keys
                and integer(file_id, 1, (1 << 63)-1) and file_id not in ids
                and row["bytes"] == block and ref["SHA256"] == row["sha256"] and HEX.fullmatch(row["sha256"]),
                "source-only identity differs")
        path_digest = digest("sberdisk-sandbox-upload-v1\0" + scope + "\0" + scope + "/" + key)
        receipt = read_sealed_report(journal / f"{path_digest}-{file_id}.upload-owned", row["receipt_sha256"])
        require(receipt["version"] == 1 and receipt["pathDigest"] == path_digest
                and receipt["fileId"] == file_id and receipt["fileBytes"] == block
                and receipt["sourceSha256"] == ref["SHA256"] and not receipt.get("ownerSha256"),
                "source-only receipt differs")
        keys.add(key)
        ids.add(file_id)
        expected.append(dict(name=key.rsplit("/", 1)[1], id=file_id, bytes=block))

    before = read_sealed_report(parent / "preflight-v3.json", actor["preflight_sha256"])
    original = read(base / "quota-before.json")
    first, last = observation["quota_before"], observation["quota_after"]
    for quota in (original, first, last):
        verify_quota_snapshot(quota)
    available = last["AvailableBytes"]
    reserve = actor.get("unresolved_predecessor_bytes", 0)
    prepaid = read(attempt / "prepaid.json")
    final_id = observation["final_folder_id"]
    gets = 5 + (count+99)//100 + (2 if final_id else 0)
    require(plan["original_quota"] == original and plan["source_bytes"] == count * block
            and integer(reserve, 0, 1 << 30) and reserve == plan["unresolved_predecessor_bytes"]
            and before["scope"] == scope and before["available_bytes"] == original["AvailableBytes"]
            and first == last and original["TotalBytes"] == last["TotalBytes"]
            and original["AvailableBytes"] - available == count * block
            and observation["scope"] == scope and observation["sources"] == expected
            and integer(final_id, 0, (1 << 63)-1)
            and integer(observation["chunkfs_folder_id"], 1, (1 << 63)-1)
            and integer(observation["source_parent_id"], 1, (1 << 63)-1)
            and integer(observation["root_observations"], 2, 2)
            and observation["final_listings_empty_or_absent"] is True
            and observation["unknown_post_replay"] is False
            and integer(observation["payload_bytes"], 0, 0) and integer(observation["mutations"], 0, 0)
            and integer(observation["logical_metadata_gets"], gets, gets) and gets <= 16
            and integer(observation["https_connections_attempted"], 1, 32)
            and plan["maximum_logical_metadata_gets"] == 16 and plan["maximum_https_connections"] == 32
            and plan["reserved_payload_bytes"] == plan["current_scope_mutations"] == 0
            and plan["new_mutations_allowed"] is False
            and prepaid == dict(scope=scope, reserved_payload_bytes=0, reserved_logical_operations=16,
                                maximum_https_connections=32, mutation_authorized=False, plan_sha256=plan_sha)
            and sha(result_path) == result_sha, "source-only provider quota or observed sources differ")
    return dict(review_sha256=result_sha, available_bytes=available, unresolved_bytes=reserve)


def review_completed_quota(parent, base, plan, action_sha, invocation, review_sha, inventory_sha):
    evidence = audit_one_owner(parent, action_sha=action_sha, invocation=invocation,
                               review_sha=review_sha, inventory_sha=inventory_sha)
    require(evidence["passed"] is True and evidence["quota_window_verified"] is True,
            "completed predecessor has no verified quota snapshot")
    inventory = read_sealed_report(parent / "terminal-inventory.json", inventory_sha)
    quota_path = base / "quota-after.json"
    quota = read_sealed_report(quota_path, inventory[quota_path.relative_to(parent).as_posix()]["sha256"])
    verify_quota_snapshot(quota)
    unresolved = plan.get("unresolved_predecessor_bytes", 0)
    # Keep the older final reservation and the additional pending block
    # admitted by the same audited lifecycle plan.
    require(integer(unresolved, 0, SIZE + BLOCK), "invalid older unresolved quota reserve")
    return dict(review_sha256=review_sha, inventory_sha256=inventory_sha,
                available_bytes=quota["AvailableBytes"], unresolved_bytes=unresolved)


def check_quota_window(parent, action_sha, invocation, failed_review=None, completed_review=None):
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
        if completed_review is not None:
            disposition["completed_quota"] = review_completed_quota(
                parent, base, plan, action_sha, invocation, *completed_review)
    else:
        require(completed_review is None and failed_review is not None and controller["pass_result"] is False
                and controller["test_exit"] != 0, "predecessor needs a separate quota disposition")
        disposition["accounted_failure"] = review_failed_quota(parent, plan, controller, proof, *failed_review)

    controller_sha = sha(controller_path)
    require(terminal_state(unit, base, invocation) == state
            and read(controller_path) == controller and sha(controller_path) == controller_sha
            and sha(action_path) == action_sha, "predecessor evidence changed during review")
    require_no_managed_writers()
    return dict(local_quota_window_clear=True, unit=unit, invocation=invocation,
                action_sha256=action_sha, controller_sha256=controller_sha, **disposition)


def review_failed_shared_quota(parent, plan, action_sha, invocation, available, review_path, review_sha):
    review = read_sealed_report(review_path, review_sha)
    directory = review_path.parent
    names = {"inventory.json", "local-audit.json", "objects.json", "provider-result.json",
             "request/prepaid.json"}
    exit_path = directory / "request/exit"
    require(set(review) == names and not exit_path.is_symlink() and exit_path.read_bytes() == b"0\n",
            "retained shared quota observation failed")
    documents = {name: read_sealed_report(directory / name, digest) for name, digest in review.items()}
    local, provider = documents["local-audit.json"], documents["provider-result.json"]
    objects, prepaid = documents["objects.json"], documents["request/prepaid.json"]
    scope = re.fullmatch(r"/_go_sberdisk_rwtest_shareden_([0-9a-f]{16})", plan["scope"])
    require(scope and parent == Path(f"/var/lib/sberdav-shared-endurance-{scope[1]}-live"),
            "wrong retained shared staging scope")
    unit = f"sberdav-shared-endurance-{scope[1]}.service"
    base = parent / "shared-staging-stock"
    state = terminal_state(unit, base, invocation)
    verify_shared_inputs(parent, Path(f"/var/lib/sberdav-shared-endurance-tools-{scope[1]}"), plan)
    controller_path = parent / "controller-result.json"
    controller = read(controller_path)
    proof = verify_terminal_unit(state, journal_bytes(unit), unit, invocation, controller)
    controller_sha = sha(controller_path)
    require(proof["controller_bound"] is True and proof["success"] is False
            and controller["pass_result"] is False and integer(controller["test_exit"], 1, 255)
            and controller["mount_absent"] is True and controller["action_sha256"] == action_sha
            and controller["source_commit"] == plan["source_commit"] and local["terminal"] == proof
            and local["invocation"] == invocation and local["action_sha256"] == action_sha
            and local["controller_sha256"] == controller_sha and local["controller"] == controller,
            "retained shared terminal proof differs")

    inventory = documents["inventory.json"]
    actual = {}
    for path in parent.rglob("*"):
        require(not path.is_symlink() and (path.is_dir() or path.is_file()),
                "unsafe retained shared evidence path")
        if path.is_file():
            require(len(actual) < len(inventory) < 100000, "retained shared inventory exceeds seal")
            actual[path.relative_to(parent).as_posix()] = [path.stat().st_size, sha(path)]
    require(inventory == actual and local["local_inventory_files"] == len(inventory)
            and local["inventory_sha256"] == objects["inventory_sha256"] == prepaid["retained_inventory_sha256"]
            == review["inventory.json"], "retained shared inventory changed")

    count = local["sdk_receipts"]
    block = plan["block_bytes"]
    require(integer(block, 2 << 20, 2 << 20) and integer(count, 1, 2048)
            and integer(local["sdk_pending"], 0, 0), "retained shared source bounds differ")
    retained = count * block
    object_dirs = objects["ids"]
    ids = [file_id for rows in object_dirs.values() for file_id in rows.values()]
    pages = 2 + sum((len(rows)+99)//100 for rows in object_dirs.values())
    ledger = read(base / "state/transfer-budget.json")
    require(ledger == local["ledger"] and ledger["Scope"] == plan["scope"]
            and integer(ledger["ReservedBytes"], 1, plan["payload_ceiling"])
            and integer(ledger["AttemptedOps"], 1, plan["maximum_transfer_operations"]-32)
            and prepaid["cumulative_reserved_payload_bytes"] == ledger["ReservedBytes"]
            and prepaid["cumulative_operations"] == ledger["AttemptedOps"]+32
            and len(object_dirs) == 2 and len(ids) == len(set(ids)) == count
            and all(integer(i, 1, (1 << 63)-1) for i in ids),
            "retained shared ledger or source inventory differs")
    require(local["scope"] == provider["scope"] == objects["scope"] == prepaid["scope"] == plan["scope"]
            and available == local["original_available_bytes"] == provider["original_available_bytes"]
            == objects["original_available_bytes"]
            and retained == local["retained_bytes"] == provider["retained_bytes"]
            == objects["retained_bytes"] == prepaid["retained_bytes"]
            and provider["retained_ids"] == prepaid["retained_ids"] == count
            and provider["recorded_available_bytes"] == local["expected_available_bytes"] == available-retained
            and provider["quota_stable"] is True and provider["no_final"] is True
            and prepaid["action_sha256"] == action_sha and prepaid["invocation"] == invocation
            and provider["plan_sha256"] == prepaid["objects_sha256"] == review["objects.json"]
            and integer(provider["payload_bytes"], 0, 0) and integer(provider["cloud_mutations"], 0, 0)
            and integer(prepaid["prepaid_payload_bytes"], 0, 0)
            and integer(prepaid["max_https_connections"], 32, 32)
            and integer(prepaid["prepaid_metadata_operations"], 32, 32)
            and integer(provider["listing_pages"], pages, pages+1)
            and integer(provider["verified_tls_connections"], 1, 32)
            and prepaid["unknown_post_replay"] is False and prepaid["cloud_mutations_authorized"] is False,
            "retained shared quota does not match the reviewed provider observation")
    require(terminal_state(unit, base, invocation) == state and sha(controller_path) == controller_sha
            and sha(parent / "action.json") == action_sha and sha(review_path) == review_sha,
            "retained shared terminal evidence changed")
    return dict(unit=unit, controller_result_sha256=controller_sha, quota_used_delta=retained)


def check_shared_quota_window(parent, action_sha, invocation, failed_review=None):
    require(HEX.fullmatch(action_sha) and INVOCATION.fullmatch(invocation),
            "invalid predecessor action or invocation seal")
    require_no_managed_writers()
    plan = read_sealed_report(parent / "action.json", action_sha)
    preflight = read_sealed_report(parent / "preflight.json", plan["preflight_sha256"])
    available = preflight["available_bytes"]
    if failed_review is None:
        proof = audit_shared_staging(parent, action_sha, invocation)
    else:
        proof = review_failed_shared_quota(parent, plan, action_sha, invocation, available, *failed_review)
    retained = proof["quota_used_delta"]
    require(integer(available, 1, (1 << 63)-1) and integer(retained, 1, available),
            "retained data exceeds the shared predecessor quota baseline")
    require_no_managed_writers()
    handoff = dict(local_quota_window_clear=True, unit=proof["unit"], invocation=invocation,
                   action_sha256=action_sha, controller_sha256=proof["controller_result_sha256"],
                   preflight_available_bytes=available, retained_bytes=retained,
                   expected_available_bytes=available-retained)
    if failed_review is not None:
        handoff["retained_quota_review_sha256"] = failed_review[1]
    return handoff


def check_three_gib_quota_window(parent, action_sha, invocation, failed_review=None):
    require(HEX.fullmatch(action_sha) and INVOCATION.fullmatch(invocation),
            "invalid predecessor action or invocation seal")
    require_no_managed_writers()
    if failed_review is not None:
        handoff = review_failed_three_gib(parent, action_sha, invocation, *failed_review)
        require_no_managed_writers()
        return handoff
    plan = read_sealed_report(parent / "action.json", action_sha)
    proof = audit_native_three_gib(parent, action_sha, invocation)
    available = plan["admitted_available_bytes"]
    retained = proof["quota_used_delta"]
    final_available = proof["final_available_bytes"]
    require(proof["success"] is True and proof["passed"] is True and proof["quota_window_verified"] is True
            and proof["unit"] == plan["unit"] + ".service" and proof["invocation"] == invocation
            and proof["action_sha256"] == action_sha
            and integer(available, 1, (1 << 63)-1) and integer(retained, 1, available)
            and integer(final_available, 0, available) and final_available == available-retained,
            "retained 3 GiB quota differs from its admission or terminal audit")
    require_no_managed_writers()
    return dict(local_quota_window_clear=True, unit=proof["unit"], invocation=invocation,
                action_sha256=action_sha, controller_sha256=proof["controller_sha256"],
                preflight_available_bytes=available, retained_bytes=retained,
                expected_available_bytes=final_available)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("parent", type=Path)
    parser.add_argument("--action-sha", required=True)
    parser.add_argument("--invocation", required=True)
    parser.add_argument("--failed-quota-review", type=Path)
    parser.add_argument("--failed-quota-review-sha")
    parser.add_argument("--completed-quota-review-sha")
    parser.add_argument("--completed-quota-inventory-sha")
    profile = parser.add_mutually_exclusive_group()
    profile.add_argument("--shared", action="store_true", help="verify a terminal native two-client predecessor")
    profile.add_argument("--three-gib", action="store_true", help="verify a terminal native retained-source 3 GiB predecessor")
    args = parser.parse_args()
    try:
        require(bool(args.failed_quota_review) == bool(args.failed_quota_review_sha),
                "failed quota review path and seal must be provided together")
        failed_review = (args.failed_quota_review, args.failed_quota_review_sha) if args.failed_quota_review else None
        require(bool(args.completed_quota_review_sha) == bool(args.completed_quota_inventory_sha),
                "completed quota review and inventory seals must be provided together")
        completed_review = ((args.completed_quota_review_sha, args.completed_quota_inventory_sha)
                            if args.completed_quota_review_sha else None)
        if args.three_gib:
            require(completed_review is None, "3 GiB success uses its own terminal quota audit")
            result = check_three_gib_quota_window(args.parent, args.action_sha, args.invocation, failed_review)
        elif args.shared:
            require(completed_review is None, "completed quota seals apply to one-owner predecessors")
            result = check_shared_quota_window(args.parent, args.action_sha, args.invocation, failed_review)
        else:
            result = check_quota_window(args.parent, args.action_sha, args.invocation, failed_review, completed_review)
    except (OSError, KeyError, TypeError, ValueError, subprocess.SubprocessError) as error:
        parser.exit(1, f"QUOTA_WINDOW_REFUSED: {error}\n")
    print(json.dumps(result, sort_keys=True))


if __name__ == "__main__":
    main()
