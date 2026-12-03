"""Read-only local audit of a terminal native 1 GiB one-owner lifecycle.

Run on the collected, immutable snapshot (not a running actor). The four
expected seals come from the reviewed launch and terminal collector. This
checks local evidence, not current provider state, and authorizes no replay.
"""
import argparse
import hashlib
import json
import os
from pathlib import Path
import re

from audit_purge_receipt_chain import verify_sdk_purge_journal
from collect_native_one_owner_lifecycle import checkpoint_inventory
from native_terminal_unit_proof import INVOCATION, verify_terminal_unit

HEX = re.compile(r"[0-9a-f]{64}")
SIZE = 1073741787
BLOCK = 4 << 20
BUDGET = 64_000_000_000
PREPAY = 9663676379
PREOPS = 4099
FINAL_SHA = "94c2618b851e5dcfff2d64641675373f75fbcf263f1201cac85e948957488432"
FINAL_KEY = "files/large-ordinary.bin"
BASE = "large-automatic-lifecycle"
EVENTS = {"low", "high", "max", "oom", "oom_kill", "oom_group_kill"}
PENDING_PREDECESSOR_UNIT = re.compile(r"sberdav-one-owner-live1g-[0-9a-f]{16}\.service")


def require(ok, message):
    if not ok:
        raise ValueError(message)


def sha(path):
    with path.open("rb") as stream:
        return hashlib.file_digest(stream, "sha256").hexdigest()


def digest(text):
    return hashlib.sha256(text.encode()).hexdigest()


def plan_sha(plan):
    # Go MarshalIndent preserves struct field order and sorts map keys.
    # The sealed native transaction already contains that order.
    return digest(json.dumps(plan, ensure_ascii=False, indent=2)
                  .replace("&", "\\u0026").replace("<", "\\u003c").replace(">", "\\u003e")
                  .replace("\u2028", "\\u2028").replace("\u2029", "\\u2029") + "\n")


def owner_sha(volume, *, key=FINAL_KEY, size=SIZE, checksum=FINAL_SHA):
    body = json.dumps(dict(VolumeID=volume, Key=key, Size=size, SHA256=checksum),
                      separators=(",", ":"))
    return digest("chunkfs-publication-owner-v1\0" + body)

def unique_object(pairs):
    out = {}
    for key, value in pairs:
        require(key not in out, "duplicate JSON field")
        out[key] = value
    return out


def read(path):
    require(path.is_file() and not path.is_symlink(), "missing or unsafe evidence file")
    return json.loads(path.read_bytes(), object_pairs_hook=unique_object)


def integer(value, low, high):
    return type(value) is int and low <= value <= high


def read_sealed_report(path, expected_sha):
    require(HEX.fullmatch(expected_sha) and path.is_file() and not path.is_symlink(),
            "missing or unsafe admission report")
    raw = path.read_bytes()
    require(hashlib.sha256(raw).hexdigest() == expected_sha, "admission report SHA-256 differs")
    return json.loads(raw, object_pairs_hook=unique_object)


def verify_quota_preflight_reservation(path, scope, expected_sha):
    prepaid = read_sealed_report(path, expected_sha)
    require(prepaid["scope"] == scope and integer(prepaid["maximum_https_connections"], 32, 32)
            and integer(prepaid["reserved_payload_bytes"], 0, 0)
            and integer(prepaid["reserved_logical_operations"], 32, 32)
            and prepaid["cloud_mutations_authorized"] is False, "native preflight reservation differs")


def verify_stock_quota_admission(attempt, binding, scope, minimum_available_bytes, *, unresolved_predecessor_bytes=None):
    require(attempt.is_dir() and not attempt.is_symlink(), "unsafe native preflight attempt")
    exit_path = attempt / "exit"
    require(exit_path.is_file() and not exit_path.is_symlink() and exit_path.read_bytes() == b"0\n",
            "native quota preflight did not finish successfully")
    require(set(binding) == {"receipt_sha256", "predecessor_unit", "predecessor_invocation",
                             "predecessor_action_sha256"}, "invalid stock predecessor binding")
    predecessor_unit = binding["predecessor_unit"]
    pending_predecessor = PENDING_PREDECESSOR_UNIT.fullmatch(predecessor_unit)
    require((pending_predecessor or re.fullmatch(
                r"sberdav-(?:shared-endurance-[0-9a-f]{16}|v1-stock3gib-[0-9a-f]{16}-live)\.service",
                predecessor_unit))
            and INVOCATION.fullmatch(binding["predecessor_invocation"])
            and HEX.fullmatch(binding["predecessor_action_sha256"]),
            "invalid stock predecessor binding")
    receipt = read_sealed_report(attempt / "receipt.json", binding["receipt_sha256"])
    require(set(receipt) == {"handoff_sha256", "preflight_sha256", "prepaid_sha256"},
            "invalid native quota receipt")
    handoff = read_sealed_report(attempt / "handoff.json", receipt["handoff_sha256"])
    require(handoff["local_quota_window_clear"] is True
            and handoff["unit"] == binding["predecessor_unit"]
            and handoff["invocation"] == binding["predecessor_invocation"]
            and handoff["action_sha256"] == binding["predecessor_action_sha256"]
            and HEX.fullmatch(handoff["controller_sha256"]),
            "quota receipt is bound to another predecessor")
    if pending_predecessor:
        failure = handoff.get("accounted_failure", {})
        inherited = failure.get("inherited_unresolved_bytes")
        require(HEX.fullmatch(failure.get("review_sha256", ""))
                and integer(inherited, 0, SIZE) and integer(failure.get("pending_block_bytes"), BLOCK, BLOCK)
                and integer(unresolved_predecessor_bytes, BLOCK, SIZE+BLOCK)
                and failure.get("unresolved_bytes") == unresolved_predecessor_bytes == inherited+BLOCK,
                "unacknowledged block reserve is missing or differs")
        available, retained = failure["preflight_available_bytes"], failure["retained_bytes"]
        expected = failure["available_bytes"]
        require(integer(retained, BLOCK, 1024*BLOCK) and retained % BLOCK == 0,
                "retained block quota is invalid")
    else:
        available, retained = handoff["preflight_available_bytes"], handoff["retained_bytes"]
        expected = handoff["expected_available_bytes"]
    require(integer(minimum_available_bytes, 1, (1 << 63)-1)
            and integer(available, 1, (1 << 63)-1) and integer(retained, 1, available)
            and integer(expected, minimum_available_bytes, available)
            and expected == available-retained, "stock predecessor quota arithmetic differs")
    verify_quota_preflight_reservation(attempt / "prepaid.json", scope, receipt["prepaid_sha256"])
    confirmed = read_sealed_report(attempt / "preflight.json", receipt["preflight_sha256"])
    require(confirmed["scope"] == scope and confirmed["scope_absent"] is True
            and confirmed["profile_reachable"] is True and integer(confirmed["cloud_mutations"], 0, 0)
            and integer(confirmed["available_bytes"], expected, expected), "fresh quota preflight differs")
    return expected, receipt["preflight_sha256"]


def verify_one_owner_quota_admission(root, action):
    if "quota_admission" not in action:
        return None  # Preserve older terminal evidence.
    minimum = action["read_only_quota_minimum_bytes"] + action["unresolved_predecessor_bytes"]
    expected, preflight_sha = verify_stock_quota_admission(
        root / "preflight-attempt", action["quota_admission"], action["scope"], minimum,
        unresolved_predecessor_bytes=action["unresolved_predecessor_bytes"])
    require(action["preflight_sha256"] == preflight_sha,
            "live action preflight differs from its admission receipt")
    read_sealed_report(root / "preflight-v3.json", preflight_sha)
    return expected


def one(paths, message):
    paths = list(paths)
    require(len(paths) == 1, message)
    return paths[0]


def verify_inventory(root, expected):
    require(root.is_dir() and not root.is_symlink(), "unsafe snapshot root")
    actual = checkpoint_inventory(root, exclude=("terminal-inventory.json", "terminal-review.json"))
    require(actual == expected, "snapshot inventory differs from collector")


def source_map(rows, volume, scope, *, max_sources=1024):
    require(isinstance(rows, list) and 0 < len(rows) <= max_sources, "source count invalid")
    result, ids = {}, set()
    for row in rows:
        key, identity = row["Key"], row["Identity"]
        require(re.fullmatch(r"chunkfs/" + volume + r"/block-[0-9]{12,19}-gen-[0-9]{20}", key)
                and key not in result and HEX.fullmatch(row["SHA256"])
                and row["PathDigest"] == digest(scope + "\0" + key)
                and integer(identity["ID"], 1, (1 << 63)-1)
                and identity["ID"] not in ids and identity["Size"] == BLOCK,
                "invalid, duplicate or foreign source")
        result[key] = row
        ids.add(identity["ID"])
    return result


def verify_upload(journal, scope, row, final_owner=None, *, require_trash=True):
    key, identity = row["Key"], row["Identity"]
    path_digest = digest("sberdisk-sandbox-upload-v1\0" + scope + "\0" + scope + "/" + key)
    filename = f'{path_digest}-{identity["ID"]}.upload-owned'
    receipt = read(journal / filename)
    require(receipt["version"] == (2 if final_owner else 1)
            and receipt["pathDigest"] == path_digest
            and receipt["fileId"] == identity["ID"]
            and receipt["fileBytes"] == identity["Size"]
            and receipt["sourceSha256"] == row["SHA256"], "upload receipt identity differs")
    require(receipt.get("ownerSha256", "") == (final_owner or ""), "upload owner binding differs")
    if not final_owner and require_trash:
        require(read(journal / (path_digest + ".trash-owned")) ==
                {"version": 1, "pathDigest": path_digest, "fileId": identity["ID"],
                 "fileBytes": BLOCK}, "soft-delete receipt differs")
    return filename, path_digest


def verify_actor_profile(action):
    scope = action["scope"]
    require(re.fullmatch(r"/_go_sberdisk_rwtest_v151lifecycle_[0-9a-f]{16}", scope)
            and action["phase"] == "fresh-native-one-owner-stock-final-gc-purge-cold"
            and action["file_bytes"] == SIZE and action["expected_sha256"] == FINAL_SHA
            and action["block_bytes"] == BLOCK and action["stage_bytes"] == 192 << 20
            and action["max_source_objects"] == action["max_soft_delete_posts"] ==
                action["max_selective_purge_posts"] == 1024
            and action["max_source_bytes"] == 4 << 30 and action["max_lifetime_jobs"] == 1
            and action["payload_ceiling"] == BUDGET and action["maximum_transfer_operations"] == 50000
            and action["prepaid_external_observer_bytes"] == PREPAY
            and action["prepaid_external_observer_ops"] == PREOPS
            and action["cpu"] == 1 and action["memory_max"] == 2 << 30
            and action["memory_swap_max"] == 0 and action["final_retained"] is True
            and action["unknown_post_replay"] is False
            and action["preexisting_object_mutation"] is False,
            "launch profile differs")


def verify_lifecycle_snapshot(root, *, action_sha, invocation, review_sha, inventory_sha):
    for path, expected in (("action.json", action_sha), ("terminal-review.json", review_sha),
                           ("terminal-inventory.json", inventory_sha)):
        require(HEX.fullmatch(expected) and not (root/path).is_symlink()
                and sha(root/path) == expected, "external evidence seal differs")
    action, review = read(root/"action.json"), read(root/"terminal-review.json")
    verify_actor_profile(action)
    scope = action["scope"]
    state = review["unit"]
    require(review["action_sha256"] == action_sha and review["scope"] == scope,
            "collector action binding differs")
    inventory = read(root/"terminal-inventory.json")
    verify_inventory(root, inventory)
    require(review["files"] == len(inventory), "inventory count differs")
    controller = read(root/"controller-result.json")
    unit = "sberdav-one-owner-live1g-"+scope.rsplit("_",1)[1]+".service"
    journal = root/"terminal-journal.jsonl"
    require(sha(journal) == review["terminal_journal_sha256"]
            and review["cgroup_absent"] is True and review["mount_absent"] is True,
            "terminal journal/absence evidence differs")
    proof = verify_terminal_unit(state, journal.read_bytes(), unit, invocation, controller)
    require(proof == review["journal_proof"] and controller == review["controller_result"],
            "terminal invocation or controller differs")
    return action, review, controller, proof


def audit(root, *, action_sha, invocation, review_sha, inventory_sha):
    action, review, controller, proof = verify_lifecycle_snapshot(
        root, action_sha=action_sha, invocation=invocation, review_sha=review_sha, inventory_sha=inventory_sha)
    require(proof["success"] is True, "not a successful terminal invocation")
    scope, base = action["scope"], root/BASE
    result = read(base/"result.json")
    budget = read(base/"state"/"transfer-budget.json")
    require(controller["result"] == result
            and controller["pass_result"] is True and controller["test_exit"] == 0
            and controller["action_sha256"] == action_sha
            and controller["source_commit"] == action["source_commit"]
            and controller["unknown_post_replay"] is False
            and controller["mount_absent"] is True
            and set(controller["memory_events"]) == EVENTS
            and all(type(v) is int and v == 0 for v in controller["memory_events"].values())
            and integer(controller["memory_peak_bytes"], 1, 2 << 30),
            "terminal controller/resource evidence differs")
    require(budget == review["ledger"] == controller["ledger"] == result["ledger"]
            and budget["Version"] == 1 and budget["Scope"] == scope
            and budget["MaximumBytes"] == BUDGET
            and integer(budget["ReservedBytes"], PREPAY, BUDGET)
            and integer(budget["AttemptedOps"], PREOPS, 50000), "ledger differs")
    require(all(result[k] is True for k in ("real_provider", "stock", "normal_sdk_full_sha",
            "cold_full_kernel_sha", "cold_erofs", "old_fd"))
            and result["uninterrupted_rw_owners"] == 1 and result["seed_disk_bytes"] == 0
            and result["file_bytes"] == result["quota_net_used_bytes"] == SIZE
            and result["sha256"] == FINAL_SHA and result["prepaid_observer_bytes"] == PREPAY
            and result["prepaid_observer_ops"] == PREOPS
            and integer(result["sampled_state_peak"], 0, 384 << 20),
            "end-to-end proof incomplete")
    pre = read(base/"prepublication-sources.json")
    require(pre["sha256"] == FINAL_SHA and HEX.fullmatch(pre["source_manifest_sha256"])
            and pre["source_bytes"] == result["source_bytes"],
            "original source inventory differs")
    native = verify_lifecycle_files(base, scope, pre["sources"], result)
    admitted = verify_one_owner_quota_admission(root, action)
    if admitted is not None:
        require(native["quota_window_verified"]
                and read(base / "quota-before.json")["AvailableBytes"] == admitted,
                "first lifecycle quota differs from its admission")
    require(review["sdk_upload_receipts"] == native["source_objects"]+1
            and review["sdk_pending"] == 0
            and review["source_refs"] == review["source_receipts_proved_locally"] ==
                review["staged_records"] == review["verified_staged_bytes"] == 0
            and review["final_present"] is True and review["gc_transactions"] ==
                review["purge_transactions"] == 1, "terminal inventory summary differs")
    return {"passed": True, "local_evidence_only": True, "production_accepted": False,
            "mutation_authorized": False, **native, "ledger": budget,
            "invocation": invocation, "action_sha256": action_sha,
            "terminal_review_sha256": review_sha, "terminal_inventory_sha256": inventory_sha}


def verify_quota_snapshot(quota):
    require(integer(quota["TotalBytes"], SIZE, (1 << 63)-1)
            and integer(quota["UsedBytes"], 0, quota["TotalBytes"])
            and integer(quota["AvailableBytes"], 0, quota["TotalBytes"])
            and quota["AvailableBytes"] == quota["TotalBytes"] - quota["UsedBytes"],
            "quota observation invalid")


def verify_quota_window(base, result, after_purge):
    first, last = base/"quota-before.json", base/"quota-after.json"
    if "quota_window_recorded" not in result and not any(
            path.exists() or path.is_symlink() for path in (first, last)):
        return False  # Historical reports retained only the final net delta.
    require(result.get("quota_window_recorded") is True,
            "quota window is not bound to the controller report")
    before, after = read(first), read(last)
    for quota in (before, after):
        verify_quota_snapshot(quota)
    capacity_delta = result.get("quota_capacity_delta_bytes", 0)
    require(after == after_purge and type(capacity_delta) is int
            and capacity_delta == after["TotalBytes"] - before["TotalBytes"]
            and after["UsedBytes"] - before["UsedBytes"] == SIZE == result["quota_net_used_bytes"],
            "whole lifecycle quota differs")
    return True


def verify_prepublication_manifest(base, volume, sources, result):
    path = base / "prepublication-manifest.json"
    if "prepublication_manifest_recorded" not in result and not (path.exists() or path.is_symlink()):
        return False  # Historical runs retained the source proof only.
    require(result.get("prepublication_manifest_recorded") is True,
            "source manifest is not bound to the controller report")
    proof = read(base / "prepublication-sources.json")
    require(proof["sha256"] == FINAL_SHA and proof["source_bytes"] == len(sources) * BLOCK,
            "source manifest proof describes another file")
    manifest = read_sealed_report(path, proof["source_manifest_sha256"])
    require(manifest["VolumeID"] == volume and manifest["Size"] == SIZE and manifest["BlockBytes"] == BLOCK
            and manifest["Final"] is None and manifest["Pending"] is None
            and integer(proof["staged_records"], 0, 6144)
            and len(manifest["Records"] or []) == proof["staged_records"],
            "prepublication manifest identity or staging differs")
    refs = [*(manifest["Blocks"] or {}).values(), *(manifest["Retired"] or [])]
    original = {ref["Key"]: ref["SHA256"] for ref in refs}
    require(len(original) == len(refs) and original == {key: obj["SHA256"] for key, obj in sources.items()},
            "prepublication manifest sources differ from cleanup")
    return True


def verify_lifecycle_receipts(base, scope, observed_sources):
    """Prove the final-only manifest, source effects and paired purge quota."""
    manifest = read(one((base/"state"/"volumes").glob("*/manifest.json"), "manifest count differs"))
    volume = manifest["VolumeID"]
    final = manifest["Final"]
    require(re.fullmatch(r"[0-9a-f]{32}", volume) and manifest["BlockBytes"] == BLOCK
            and not any(manifest.get(k) for k in ("Blocks", "Retired", "Records", "Pending", "Superseded"))
            and final["Key"] == FINAL_KEY and final["SHA256"] == FINAL_SHA
            and final["Size"] == SIZE and final["Verified"] is True and final["GCDone"] is True
            and manifest["Version"] == 4 and manifest["PublicationKey"] == FINAL_KEY
            and manifest["Size"] == SIZE and final["Pruning"] is True
            and final["GCKey"] == "", "manifest not final-only")
    sources = source_map(observed_sources, volume, scope)
    n = len(sources)
    queue, journal = base/"queue", base/"journal"
    gc_path = one(queue.glob("gc-tx-*.json"), "GC transaction count differs")
    purge_path = one(queue.glob("purge-tx-*.json"), "purge transaction count differs")
    gc, purge = read(gc_path), read(purge_path)
    for tx, path, prefix in ((gc, gc_path, "gc"), (purge, purge_path, "purge")):
        require(tx["Phase"] == "complete" and tx["Attempts"] == dict.fromkeys(sources, "confirmed")
                and HEX.fullmatch(tx["PlanSHA256"]) and HEX.fullmatch(tx["ExecutionQueueSHA256"])
                and plan_sha(tx["Plan"]) == tx["PlanSHA256"]
                and path.name == prefix+"-tx-"+tx["PlanSHA256"]+".json"
                and tx["Plan"]["Scope"] == scope and tx["Plan"]["SourceObjects"] == n
                and tx["Plan"]["SourceBytes"] == n*BLOCK and tx["Plan"]["FinalBytes"] == SIZE,
                "cleanup receipt differs")
    gc_file = one(gc["Plan"]["Files"], "GC file count differs")
    final_object = gc_file["Final"]
    require(gc_file["VolumeID"] == volume and source_map(gc_file["Sources"], volume, scope) == sources
            and source_map(purge["Plan"]["Sources"], volume, scope) == sources
            and final_object["Key"] == FINAL_KEY and final_object["SHA256"] == FINAL_SHA
            and final_object["PathDigest"] == digest(scope + "\0" + FINAL_KEY)
            and gc_file["PublicationOwnerSHA256"] == owner_sha(volume)
            and gc["Plan"]["PublicationProtocol"] == 1 and gc["Plan"]["PublicationPrefix"] == "files"
            and final_object["Identity"]["Size"] == SIZE
            and integer(final_object["Identity"]["ID"], 1, (1 << 63)-1)
            and final_object["Identity"]["ID"] not in {x["Identity"]["ID"] for x in sources.values()},
            "cleanup source or protected final identity differs")
    context = one(purge["Plan"]["Contexts"], "purge context count differs")
    protected = one(context["Files"], "purge protected final count differs")
    require(context["Scope"] == scope and protected["VolumeID"] == volume
            and not protected["Sources"] and protected["Final"] == final_object
            and protected["PublicationOwnerSHA256"] == owner_sha(volume)
            and context["PublicationProtocol"] == 1 and context["PublicationPrefix"] == "files",
            "purge final identity differs")
    before, after = purge["QuotaBefore"], purge["QuotaAfter"]
    for quota in (before, after):
        verify_quota_snapshot(quota)
    require(purge["QuotaObserved"] is True and before["TotalBytes"] == after["TotalBytes"]
            and before["UsedBytes"]-after["UsedBytes"] == after["AvailableBytes"]-before["AvailableBytes"] == n*BLOCK,
            "purge quota delta differs")
    uploads, trash = set(), set()
    for row in sources.values():
        upload, path_digest = verify_upload(journal, scope, row)
        uploads.add(upload)
        trash.add(path_digest+".trash-owned")
    upload, _ = verify_upload(journal, scope, final_object, final_owner=owner_sha(volume))
    uploads.add(upload)
    require({p.name for p in journal.glob("*.upload-owned")} == uploads
            and {p.name for p in journal.glob("*.trash-owned")} == trash
            and not any(journal.glob("*.pending"))
            and not any(os.path.lexists(queue/name) for name in ("gc-active.json", "purge-active.json")),
            "terminal ownership or fence evidence differs")
    native_records = verify_sdk_purge_journal(journal, scope, list(sources.values()))
    effects = dict(source_objects=n, source_bytes=n*BLOCK, sdk_purge_records=native_records,
                   final_bytes=SIZE, final_provider_id=final_object["Identity"]["ID"], final_sha256=final_object["SHA256"])
    return effects, volume, sources, after


def verify_lifecycle_files(base, scope, observed_sources, result):
    effects, volume, sources, after = verify_lifecycle_receipts(base, scope, observed_sources)
    prepublication_manifest_verified = verify_prepublication_manifest(base, volume, sources, result)
    require(result["source_bytes"] == effects["source_bytes"] and result["source_objects"] ==
            result["gc_confirmed"] == result["purge_confirmed"] == effects["source_objects"],
            "original source inventory differs")
    quota_window_verified = verify_quota_window(base, result, after)
    return dict(**effects, quota_window_verified=quota_window_verified,
                quota_capacity_delta_bytes=result.get("quota_capacity_delta_bytes", 0),
                prepublication_manifest_verified=prepublication_manifest_verified)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("snapshot", type=Path)
    for flag in ("action-sha", "invocation", "review-sha", "inventory-sha"):
        parser.add_argument("--"+flag, required=True)
    args = parser.parse_args()
    try:
        result = audit(args.snapshot, action_sha=args.action_sha, invocation=args.invocation,
                       review_sha=args.review_sha, inventory_sha=args.inventory_sha)
    except (ValueError, KeyError, TypeError, OSError) as exc:
        parser.exit(1, f"LOCAL_LIFECYCLE_AUDIT_FAILED: {type(exc).__name__}: {exc}\n")
    print(json.dumps(result, sort_keys=True))


if __name__ == "__main__":
    main()
