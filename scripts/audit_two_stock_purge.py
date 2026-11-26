"""Verify retained two-job purge receipts and the independent cold FUSE proof."""

import argparse
import hashlib
from itertools import accumulate
import json
from pathlib import Path
import re
import sys

from audit_512_gc_plan import SHA_RE, SOURCE_RE, SCOPE_RE, exact_object
from audit_purge_receipt_chain import read, require, verify_cold_ranges, verify_sdk_purge_journal


FINALS = {"files/alpha.bin": (117440529, 0), "files/beta.bin": (125829091, 7919)}
SOURCE_COUNT = 130
SOURCE_BYTES = SOURCE_COUNT * (2 << 20)
PASSES = (24, 24, 24, 24, 24, 10)


def sha(raw):
    return hashlib.sha256(raw).hexdigest()


def terminal(report):
    return (report["passed"] is True and report["runtime"] == "exited" and
            report["oom"] is False and report["jwt_discarded"] is True)


def verify_ledger(before, after, scope):
    require(before["Scope"] == after["Scope"] == scope and
            before["MaximumBytes"] == after["MaximumBytes"] == 12000000000 and
            type(before["ReservedBytes"]) is int and type(after["ReservedBytes"]) is int and
            type(before["AttemptedOps"]) is int and type(after["AttemptedOps"]) is int and
            0 <= before["ReservedBytes"] < after["ReservedBytes"] <= after["MaximumBytes"] and
            0 <= before["AttemptedOps"] < after["AttemptedOps"], "cumulative ledger changed or regressed")


def verify_two_stock_purge(scope_file: Path, scope_sha: str, plan_file: Path, run: Path, cold: Path):
    scope_raw = scope_file.read_bytes()
    require(SHA_RE.fullmatch(scope_sha) and sha(scope_raw) == scope_sha, "reviewed scope pin changed")
    action = json.loads(scope_raw)
    plan_raw = plan_file.read_bytes()
    plan_sha = sha(plan_raw)
    plan = json.loads(plan_raw)
    scope = plan["Scope"]
    require(SCOPE_RE.fullmatch(scope) and action["scope"] == scope and action["plan_sha256"] == plan_sha and
            plan["Version"] == 1 and plan["Backend"] == "sberdisk" and plan["DryRun"] is True and
            plan["RequiresFreshReview"] is True and plan["MutationAuthorized"] is False,
            "provider plan or scope differs")
    sources = plan["Sources"]
    batches = action["exact_purge_batches"]
    require(tuple(map(len, batches)) == PASSES and sources == sum(batches, []) and
            plan["SourceObjects"] == action["max_purge_posts"] == SOURCE_COUNT and
            action["max_purge_posts_per_pass"] == max(PASSES) and
            action["max_soft_delete_posts"] == action["max_upload_posts"] == 0 and
            action["no_retry_uncertain_post"] is True and
            plan["SourceBytes"] == action["expected_quota_delta"] == SOURCE_BYTES,
            "source batches or action boundary differs")
    contexts = plan["Contexts"]
    require(len(contexts) == 2 and all(c["Scope"] == scope and c["SourceObjects"] == 0 and len(c["Files"]) == 1
                                      for c in contexts), "expected two final-only job contexts")
    frames = [{k: c[k] for k in ("NamespaceSHA256", "QueueSHA256", "Manifests")} for c in contexts]
    require(frames[0] == frames[1] and len({c["InfoHash"] for c in contexts}) == 2,
            "finals do not belong to two jobs in one snapshot")
    files = [c["Files"][0] for c in contexts]
    protected = sorted((f["Final"] for f in files), key=lambda obj: obj["Key"])
    require(protected == action["protected_finals"] and [f["Key"] for f in protected] == sorted(FINALS) and
            all(not f["Sources"] for f in files), "protected final identities changed")
    volume_ids = {f["VolumeID"] for f in files}
    require(len(volume_ids) == 2, "expected separate source volumes")
    ids, keys = set(), set()
    require(sum(exact_object(f, scope, "files/", ids, keys) for f in protected) ==
            plan["FinalBytes"] == sum(size for size, _ in FINALS.values()) and
            all(f["Identity"]["Size"] == FINALS[f["Key"]][0] for f in protected), "final size differs")
    for source in sources:
        match = SOURCE_RE.fullmatch(source["Key"])
        require(match and match[1] in volume_ids and exact_object(source, scope, "chunkfs/", ids, keys) == 2 << 20,
                "source key, volume or size differs")
    require([f["Key"] for f in sources] == sorted(f["Key"] for f in sources), "source ordering differs")

    run_action = read(run / "action.json")
    result = read(run / "result.json")
    require(run_action["reviewed_scope_sha256"] == scope_sha and
            all(run_action.get(k) == v for k, v in action.items()) and terminal(result) and
            result["exact_purged_objects"] == SOURCE_COUNT and result["available_delta_bytes"] == SOURCE_BYTES and
            result["completed_get_only"] is True, "purge actor or terminal outcome differs")
    queue_seal = quota_before = None
    passes = result["completed_passes"]
    require(len(passes) == len(PASSES), "incomplete terminal receipt chain")
    for number, count in enumerate(accumulate(PASSES), start=1):
        receipt = (run / f"pass-{number}-tx.json").read_bytes()
        tx = json.loads(receipt)
        phase = "complete" if number == len(PASSES) else "paused"
        require(tx["Phase"] == phase and tx["Plan"] == plan and tx["PlanSHA256"] == plan_sha and
                tx["Version"] == 1 and tx["MaxSourcesPerPass"] == max(PASSES) and
                tx["Attempts"] == {obj["Key"]: "confirmed" for obj in sources[:count]} and
                passes[number-1] == dict(number=number, phase=phase, confirmed=count, receipt_sha256=sha(receipt)),
                "exact ordered purge checkpoint differs")
        if quota_before is None:
            quota_before, queue_seal = tx["QuotaBefore"], tx["ExecutionQueueSHA256"]
        require(SHA_RE.fullmatch(queue_seal) and tx["ExecutionQueueSHA256"] == queue_seal and
                tx["QuotaBefore"] == quota_before, "execution seal or quota baseline changed")
        log = (run / f"pass-{number}.log").read_text(encoding="utf-8")
        markers = [line.split()[1:] for line in log.splitlines() if line.startswith("CHUNKFS_PURGE_LOCAL_COMMIT ")]
        require(len(markers) == 1, "purge pass needs one terminal marker")
        fields = dict(field.split("=", 1) for field in markers[0])
        require(len(fields) == len(markers[0]) and fields.get("phase") == phase and
                fields.get("confirmed_objects") == str(count) and fields.get("source_objects") == str(SOURCE_COUNT),
                "purge terminal marker differs")

    quota_after = tx["QuotaAfter"]
    require(tx["QuotaObserved"] is True and
            quota_after["AvailableBytes"] - quota_before["AvailableBytes"] == SOURCE_BYTES and
            quota_before["UsedBytes"] - quota_after["UsedBytes"] == SOURCE_BYTES and
            quota_after["TotalBytes"] == quota_before["TotalBytes"], "quota delta differs")
    terminal_sha = sha(receipt)
    require(result["receipt_sha256"] == terminal_sha and
            result["exact_sdk_records"] == verify_sdk_purge_journal(run / "journal", scope, sources) == 2 * SOURCE_COUNT,
            "terminal SDK records or receipt changed")
    require(read(run / "ledger.json") == result["ledger"], "terminal purge ledger differs")
    verify_ledger(action["initial_ledger"], result["ledger"], scope)

    cold_action = read(cold / "action.json")
    proof = read(cold / "result.json")
    require(cold_action["scope"] == scope and cold_action["original_volume_readonly"] == run_action["volume"] and
            cold_action["volume"] != run_action["volume"] and cold_action["plan_sha256"] == plan_sha and
            cold_action["terminal_receipt_sha256"] == terminal_sha and cold_action["protected_finals"] == protected and
            cold_action["maximum_provider_posts"] == 0 and cold_action["old_ledger"] == result["ledger"] and
            terminal(proof) and proof["provider_mutations"] == 0 and proof["exact_absent_sources"] == SOURCE_COUNT and
            proof["original_finals"] == 2 and proof["erofs_files"] == 2 and
            proof["same_terminal_receipt"] is True and proof["mount_absent"] is True,
            "independent nil-writer proof is incomplete")
    require(read(cold / "ledger.json") == proof["ledger"], "cold ledger differs")
    verify_ledger(result["ledger"], proof["ledger"], scope)
    verify_cold_ranges({"range_proofs": proof["cold_ranges"]}, FINALS)
    marker = ("CHUNKFS_PURGE_LOCAL_COMMIT phase=complete source_objects=130 confirmed_objects=130 "
              "complete=true quota_observed=true observed_available_delta=272629760")
    for log in (run / "completed-get-only.log", cold / "recover.log"):
        require(marker in log.read_text(encoding="utf-8").splitlines(), "completed GET-only marker differs")
    return dict(verified_sources=SOURCE_COUNT, exact_sdk_records=result["exact_sdk_records"],
                protected_finals=len(protected), cold_ranges=len(proof["cold_ranges"]),
                released_bytes=SOURCE_BYTES, terminal_receipt_sha256=terminal_sha, ledger=proof["ledger"])


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--scope", type=Path, required=True)
    parser.add_argument("--scope-sha256", required=True)
    parser.add_argument("--plan", type=Path, required=True)
    parser.add_argument("--run", type=Path, required=True)
    parser.add_argument("--cold", type=Path, required=True)
    args = parser.parse_args()
    try:
        result = verify_two_stock_purge(args.scope, args.scope_sha256, args.plan, args.run, args.cold)
    except (KeyError, OSError, TypeError, ValueError) as error:
        print("TWO_STOCK_PURGE_AUDIT_STOP: " + str(error), file=sys.stderr)
        return 1
    print(json.dumps(result, indent=2, sort_keys=True))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
