"""Fail-closed, offline audit of a paused/blocked real-provider two-file GC.

Checks the exact sealed plan, owned source IDs, protected finals, all completed
bounded passes, the latest durable transaction and the failure fence.
Does NOT contact the provider, authorize retry, infer trash state or grant purge.
"""
import argparse
import hashlib
import json
from pathlib import Path
import re
import sys


class AuditError(ValueError):
    pass


def require(ok, message):
    if not ok:
        raise AuditError(message)


def load(path):
    return json.loads(path.read_bytes())


def verify(run: Path, expected_sha256: str):
    require(isinstance(expected_sha256, str) and
            re.fullmatch(r"[0-9a-f]{64}", expected_sha256),
            "independent expected digest required")
    action = load(run / "action.json")
    review_raw = (run / "snapshot" / "review.json").read_bytes()
    review = json.loads(review_raw)
    digest = hashlib.sha256(review_raw).hexdigest()
    require(re.fullmatch(r"[0-9a-f]{64}", digest) is not None, "bad plan SHA")
    require(action["gc_plan_sha256"] == digest == expected_sha256,
            "different approved plan bytes")
    require(action["scope"] == review["Scope"] and
            review["Version"] == 1 and review["Backend"] == "sberdisk" and
            review["DryRun"] is True and review["MutationAuthorized"] is False and
            review["RequiresFreshReview"] is True, "unapproved or foreign plan")
    require(action["max_upload_posts"] == action["max_purge_posts"] == 0 and
            action["no_replay_after_unknown"] is True, "unsafe mutation policy")
    require(action["max_sources_per_pass"] == 24 and
            action["per_pass_limits"] == [24, 24, 24, 24, 10] and
            action["max_soft_delete_posts"] == 106, "unbounded deletion policy")
    files = review["Files"]
    require(len(files) == 2 and sorted(len(f["Sources"]) for f in files) == [34, 72],
            "wrong two-final source distribution")
    require(review["SourceObjects"] == 106 and review["SourceBytes"] == 222298112 and
            review["FinalBytes"] == 402653200, "wrong inventory size")
    sources = [s for f in files for s in f["Sources"]]
    require(len(sources) == 106 and all(s["Identity"]["Size"] == 2097152 and
            re.fullmatch(r"[0-9a-f]{64}", s["SHA256"]) and
            re.fullmatch(r"[0-9a-f]{64}", s["PathDigest"]) for s in sources),
            "wrong source sizes/digests")
    src_by_key = {s["Key"]: s for s in sources}
    require(len(src_by_key) == 106, "duplicate source path")
    source_ids = [s["Identity"]["ID"] for s in sources]
    require(len(set(source_ids)) == 106 and
            all(type(i) is int and i > 0 for i in source_ids), "duplicate/invalid source ID")
    require(all(re.fullmatch(r"chunkfs/[0-9a-f]{32}/block-\d{12}-gen-\d{20}", key)
                for key in src_by_key), "foreign source path")
    require({s["Key"]: s for s in action["exact_soft_delete_targets"]} == src_by_key and
            len(action["exact_soft_delete_targets"]) == 106,
            "controller source identities changed")
    finals = {f["Final"]["Key"]: f["Final"] for f in files}
    final_owners = {f["Final"]["Key"]: f["PublicationOwnerSHA256"] for f in files}
    require(len(final_owners) == 2 and
            all(isinstance(owner, str) and
                re.fullmatch(r"[0-9a-f]{64}", owner) for owner in final_owners.values()),
            "missing immutable publication owner for protected final")
    require(len(finals) == 2 and finals == action["protected_finals"] and
            set(finals).isdisjoint(src_by_key) and
            set(source_ids).isdisjoint({f["Identity"]["ID"] for f in finals.values()}),
            "a final is not protected")
    require(sum(f["Identity"]["Size"] for f in finals.values()) == 402653200 and
            all(re.fullmatch(r"[0-9a-f]{64}", f["SHA256"]) and
                re.fullmatch(r"[0-9a-f]{64}", f["PathDigest"]) for f in finals.values()),
            "protected final size/digest differs")
    groups = action["expected_delete_keys_per_pass"]
    require([len(group) for group in groups] == [24, 24, 24, 24, 10] and
            len(set(k for g in groups for k in g)) == 106 and
            set(k for g in groups for k in g) == set(src_by_key),
            "invalid bounded deletion schedule")
    txfile = run / "snapshot" / "queue" / ("gc-tx-" + digest + ".json")
    tx = load(txfile)
    require(tx["Version"] == 1 and tx["Phase"] == "blocked" and
            tx["PlanSHA256"] == digest and tx["Plan"] == review and
            tx["MaxSourcesPerPass"] == 24, "blocked transaction mismatch")
    active = load(run / "snapshot" / "queue" / "gc-active.json")
    require(active == {"Version": 1, "PlanSHA256": digest}, "GC fence missing")
    previous = {}
    queue_hash = None
    for index, expected_count in enumerate((24, 48), 1):
        receipt = load(run / f"pass-{index}-tx.json")
        require(receipt["Version"] == 1 and receipt["Phase"] == "paused" and
                receipt["PlanSHA256"] == digest and receipt["Plan"] == review and
                receipt["MaxSourcesPerPass"] == 24, "bad checkpoint")
        current = receipt["Attempts"]
        require(type(current) is dict and len(current) == expected_count and
                all(v == "confirmed" and k in src_by_key for k, v in current.items()) and
                all(current.get(k) == v for k, v in previous.items()),
                "invalid/changed confirmed attempts")
        require(set(current).difference(previous) == set(groups[index-1]),
                "out-of-order or unapproved deletion")
        sealed = receipt["ExecutionQueueSHA256"]
        require(isinstance(sealed, str) and re.fullmatch(r"[0-9a-f]{64}", sealed) and
                (queue_hash is None or queue_hash == sealed),
                "completion queue identity changed")
        queue_hash = sealed
        log = (run / f"pass-{index}.log").read_text(encoding="utf-8")
        require("CHUNKFS_GC_EXECUTION_LOCAL_COMMIT" in log and
                f"confirmed_objects={expected_count}" in log and
                "phase=paused" in log and f"approval_sha256={digest}" in log,
                "checkpoint log does not match receipt")
        previous = current
    require(tx["ExecutionQueueSHA256"] == queue_hash and
            tx["Attempts"] == previous, "blocked transaction has new or lost delete attempts")
    # An SDK soft-delete receipt is written BEFORE the first mutation POST.
    # Confirm that the 48 committed GC keys possess their own exact,
    # domain-separated ownership evidence, and that no additional source
    # has a hidden pre-delete marker. This is LOCAL evidence, not Trash proof.
    journal = run / "snapshot" / "journal"
    require(journal.is_dir() and not journal.is_symlink(),
            "SDK ownership journal missing or redirected")
    actual_uploads = set()
    actual_trash = set()
    for entry in journal.iterdir():
        require(entry.is_file() and not entry.is_symlink(),
                "unsafe SDK journal entry")
        if entry.name.endswith(".pending"):
            raise AuditError("SDK pending marker would block any cleanup")
        if entry.name.endswith(".upload-owned"):
            actual_uploads.add(entry.name)
        elif entry.name.endswith(".trash-owned"):
            actual_trash.add(entry.name)
        else:
            raise AuditError("unexpected SDK journal entry")
    def exact_receipt(filename):
        path = journal / filename
        require(path.is_file() and not path.is_symlink() and
                path.stat().st_size <= 2048, "missing or unsafe SDK receipt")
        receipt = load(path)
        require(type(receipt) is dict, "unexpected SDK receipt schema")
        return receipt
    all_objects = list(sources) + list(finals.values())
    expected_uploads = set()
    expected_trash = set()
    for obj in all_objects:
        full = action["scope"] + "/" + obj["Key"]
        sdk_digest = hashlib.sha256(
            ("sberdisk-sandbox-upload-v1" + chr(0) + action["scope"] +
             chr(0) + full).encode("utf-8")).hexdigest()
        identity = obj["Identity"]
        upload_name = f'{sdk_digest}-{identity["ID"]}.upload-owned'
        expected_uploads.add(upload_name)
        receipt = exact_receipt(upload_name)
        expect_final = obj["Key"] in finals
        require(type(receipt.get("version")) is int and
                receipt["version"] == (2 if expect_final else 1) and
                ((expect_final and
                  receipt.get("ownerSha256") == final_owners[obj["Key"]]) or
                 (not expect_final and not receipt.get("ownerSha256"))) and
                receipt.get("pathDigest") == sdk_digest and
                type(receipt.get("fileId")) is int and
                receipt["fileId"] == identity["ID"] and
                type(receipt.get("fileBytes")) is int and
                receipt["fileBytes"] == identity["Size"] and
                receipt.get("sourceSha256") == obj["SHA256"],
                "SDK upload receipt is not bound to the original object")
        if obj["Key"] in previous:
            trash_name = sdk_digest + ".trash-owned"
            expected_trash.add(trash_name)
            removed = exact_receipt(trash_name)
            require(removed == {"version": 1, "pathDigest": sdk_digest,
                                "fileId": identity["ID"],
                                "fileBytes": identity["Size"]},
                    "SDK soft-delete receipt does not match owned source")
    require(actual_uploads == expected_uploads and len(expected_uploads) == 108,
            "source/final upload ownership receipts are incomplete or unexpected")
    require(actual_trash == expected_trash and len(expected_trash) == 48,
            "unexpected, missing or unconfirmed soft-delete intent")
    # A confirmed deletion must also be absent from the durable FUSE manifest.
    # Conversely, each not-yet-deleted reference must still point to the
    # original source key and SHA; an absent object is never implied purged.
    remaining_manifest_keys = set()
    for file in files:
        mid = file["ID"]
        require(re.fullmatch(r"[0-9a-f]{32}", mid) is not None,
                "invalid namespace volume ID")
        manifest_path = (run / "snapshot" / "state" / "volumes" /
                         mid / "manifest.json")
        require(manifest_path.is_file() and not manifest_path.is_symlink() and
                manifest_path.stat().st_size <= 4 << 20,
                "missing or unsafe retained volume manifest")
        m = load(manifest_path)
        require(m["Version"] == 4 and m["VolumeID"] == file["VolumeID"] and
                m["BlockBytes"] == 2097152 and
                m["Size"] == file["Final"]["Identity"]["Size"] and
                m.get("Pending") is None and not m.get("Records") and
                not m.get("Retired"), "volume state inconsistent with GC checkpoint")
        f = m.get("Final")
        require(type(f) is dict and f.get("Verified") is True and
                f.get("Pruning") is True and f.get("GCKey", "") == "" and
                f.get("Key") == file["Final"]["Key"] and
                f.get("SHA256") == file["Final"]["SHA256"] and
                f.get("Size") == file["Final"]["Identity"]["Size"],
                "protected final changed during partial cleanup")
        expected_keys = {s["Key"]: s["SHA256"] for s in file["Sources"]
                         if s["Key"] not in previous}
        blocks = m.get("Blocks")
        require(type(blocks) is dict and
                len(blocks) == len(expected_keys), "volume reference count drift")
        actual_keys = {}
        for idx, source in blocks.items():
            require(re.fullmatch(r"[0-9]+", idx) and type(source) is dict and
                    isinstance(source.get("Key"), str) and
                    isinstance(source.get("SHA256"), str) and
                    source["Key"] not in actual_keys,
                    "invalid retained source reference")
            actual_keys[source["Key"]] = source["SHA256"]
        require(actual_keys == expected_keys and
                f["GCDone"] is (len(expected_keys) == 0),
                "confirmed source remains or unconfirmed source disappeared")
        remaining_manifest_keys.update(actual_keys)
    require(len(remaining_manifest_keys) == 58,
            "unexpected aggregate remaining references")
    result = load(run / "result.json")
    require(result["passed"] is False and result["phase"] == "soft-delete-pass-3" and
            result["runtime"] == "exited" and result["oom"] is False and
            result["jwt_discarded"] is True and result["snapshot_copied"] is True and
            result["pass_1"]["confirmed_total"] == 24 and
            result["pass_2"]["confirmed_total"] == 48, "controller state mismatch")
    failed_log = (run / "pass-3.log").read_text(encoding="utf-8")
    require("CHUNKFS_PROVIDER_FAILURE http=502 uncertain=true stage=metadata cause=http"
            in failed_log and "never replay uncertain POST" in failed_log and
            "CHUNKFS_GC_EXECUTION_LOCAL_COMMIT" not in failed_log,
            "missing/contradictory third-pass failure")
    return {
        "audit": "PASS",
        "provider_cleanup": "BLOCKED_REVIEW_REQUIRED",
        "plan_sha256": digest,
        "finals_protected_by_plan": 2,
        "total_source_objects": 106,
        "confirmed_receipt_objects": 48,
        "sdk_upload_receipts_verified": len(expected_uploads),
        "sdk_soft_delete_receipts_verified": len(expected_trash),
        "sdk_pending_markers": 0,
        "manifest_final_sha_bindings": 2,
        "remaining_manifest_source_sha_bindings": len(remaining_manifest_keys),
        "durably_completed_file_gc": 1,
        "durably_partial_file_gc": 1,
        "unconfirmed_remaining": 58,
        "confirmed_passes": [24, 24],
        "third_pass_attempts_added": 0,
        "exact_confirmation_bytes": 48 * 2097152,
        "gc_fence_retained": True,
        "no_provider_calls_by_auditor": True,
        "current_provider_trash_status": "NOT_VERIFIED",
        "source_bytes_purged": "NOT_VERIFIED",
        "resume_authorized": False,
        "permanent_purge_authorized": False,
    }


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--run", type=Path, required=True)
    parser.add_argument("--expected-plan-sha256", required=True)
    args = parser.parse_args()
    try:
        print(json.dumps(verify(args.run, args.expected_plan_sha256), indent=2, sort_keys=True))
    except (AuditError, KeyError, OSError, ValueError, TypeError,
            json.JSONDecodeError) as exc:
        print("INTERRUPTED_MULTIFILE_GC_AUDIT_REFUSED: " + type(exc).__name__,
              file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
