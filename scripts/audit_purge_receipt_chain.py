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
import sys


class PurgeEvidenceMismatch(ValueError):
    pass


def require(value, reason):
    if not value:
        raise PurgeEvidenceMismatch(reason)


def read(path):
    return json.loads(path.read_bytes())


def verify_purge_chain(gc_dir: Path, purge_dir: Path):
    gc_result = read(gc_dir / "result.json")
    gc_action = read(gc_dir / "action.json")
    plan_bytes = (gc_dir / "purge-plan.json").read_bytes()
    plan = json.loads(plan_bytes)
    digest = hashlib.sha256(plan_bytes).hexdigest()
    action = read(purge_dir / "action.json")
    require(gc_result["passed"] is True and gc_result["trash_proofs"] == 69 and
            gc_result["final_only_verified"] is True and
            gc_result["runtime"] == "exited" and gc_result["oom"] is False and
            gc_result["jwt_discarded"] is True, "previous GC not safely accepted")
    require(digest == gc_result["purge_plan_sha256"] == action["purge_plan_sha256"],
            "canonical purge plan digest changed")
    require(plan["Version"] == 1 and plan["Backend"] == "sberdisk" and
            plan["DryRun"] is True and plan["MutationAuthorized"] is False and
            plan["RequiresFreshReview"] is True, "unexpected purge plan authority")
    require(gc_action["scope"] == plan["Scope"] == action["scope"], "scope changed")
    require(action["original_volume_readonly"] == gc_action["volume"],
            "GC volume was not retained read-only")
    require(action["max_upload_posts"] == action["max_soft_delete_posts"] == 0 and
            action["no_uncertain_post_replay"] is True, "unapproved mutation/retry")
    src = plan["Sources"]
    keys = {x["Key"] for x in src}
    ids = {x["Identity"]["ID"] for x in src}
    require(len(keys) == len(ids) == plan["SourceObjects"] == 69, "source ID set mismatch")
    require(plan["SourceBytes"] == sum(x["Identity"]["Size"] for x in src),
            "source byte sum mismatch")
    require(src == action["exact_targets"] and
            {x["Key"]: x for x in src} ==
            {x["Key"]: x for x in gc_action["exact_soft_delete_targets"]},
            "source identities changed from GC")
    protected = action["protected_final"]
    require(protected == gc_action["protected_final"], "protected final changed")
    require(protected["Key"] not in keys and protected["Identity"]["ID"] not in ids,
            "final overlaps purge candidates")
    context, = plan["Contexts"]
    final_file, = context["Files"]
    # Go emits a nil []Sources slice as JSON null, while some
    # offline fixtures use []. Reject empty strings/maps and other types.
    retained_sources = final_file["Sources"]
    empty_sources = retained_sources is None or (
        type(retained_sources) is list and len(retained_sources) == 0)
    require(context["SourceObjects"] == 0 and empty_sources and
            final_file["Final"] == protected and
            plan["FinalBytes"] == protected["Identity"]["Size"],
            "final-only provider review not retained")
    limit = action["per_pass"]
    require(type(limit) is int and 0 < limit <= 24 and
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
    if final_result_file.exists():
        run = read(final_result_file)
        require(run["passed"] is True and
                run["available_delta"] == plan["SourceBytes"] and
                run["cold_ranges"] == 3 and run["erofs"] is True and
                run["mount_absent"] is True and run["runtime"] == "exited" and
                run["oom"] is False and run["jwt_discarded"] is True and
                run["original_local_evidence_exact"] is True and
                run["same_terminal_receipt"] is True and
                run["snapshot_copied"] is True and
                run["helpers_terminal"] is True,
                "terminal controller/cold FUSE not accepted")
    return {
        "purge_receipt_chain_consistent": True,
        "count": len(keys),
        "pass_confirmations": pass_counts,
        "released_quota_bytes": after-before,
        "plan_sha256": digest,
        "terminal_cold_fuse_verified": final_result_file.exists(),
        "no_provider_calls_by_this_auditor": True,
    }


def main():
    a = argparse.ArgumentParser(description=__doc__)
    a.add_argument("--gc", type=Path, required=True)
    a.add_argument("--purge", type=Path, required=True)
    args = a.parse_args()
    try:
        data = verify_purge_chain(args.gc, args.purge)
    except (OSError, TypeError, KeyError, ValueError, json.JSONDecodeError) as exc:
        print("PURGE_CHAIN_AUDIT_STOP: " + type(exc).__name__, file=sys.stderr)
        return 1
    print(json.dumps(data, indent=2))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
