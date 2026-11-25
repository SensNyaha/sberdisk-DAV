"""Read-only verification of bounded, confirmed soft-delete GC receipts.

Validates one approved dry-run plan against the immutable source review,
the one-use controller consent and each retained transaction checkpoint.
Does not query SberDisk, clear a journal, or authorize permanent purge.
"""

import argparse
import hashlib
from itertools import accumulate
import json
from pathlib import Path
import sys


class GCEvidenceError(ValueError):
    pass


def require(condition, message):
    if not condition:
        raise GCEvidenceError(message)


def load(path):
    return json.loads(path.read_bytes())


def verify_chain(review_dir: Path, run_dir: Path):
    raw = (review_dir / "canonical-plan.json").read_bytes()
    digest = hashlib.sha256(raw).hexdigest()
    plan = json.loads(raw)
    review = load(review_dir / "review.json")
    action = load(run_dir / "action.json")
    final_file, = plan["Files"]
    sources = final_file["Sources"]
    keys = {item["Key"] for item in sources}
    require(len(keys) == len(sources), "duplicated canonical source")
    require(plan["Version"] == 1 and plan["Backend"] == "sberdisk", "unexpected plan version/backend")
    require(plan["DryRun"] is True and plan["MutationAuthorized"] is False
            and plan["RequiresFreshReview"] is True, "mutating or unaudited plan")
    require(plan["Scope"] == review["scope"] == action["scope"], "scope mismatch")
    require(plan["SourceObjects"] == len(sources) == len(review["exact_sources"]),
            "source count mismatch")
    require(plan["SourceBytes"] == sum(item["Identity"]["Size"] for item in sources),
            "source bytes mismatch")
    require(plan["FinalBytes"] == final_file["Final"]["Identity"]["Size"],
            "final byte count mismatch")
    require(final_file["Final"] == action["protected_final"] == review["final_retained"],
            "protected final mismatch")
    require(sources == action["exact_soft_delete_targets"] == review["exact_sources"],
            "source identities mismatch")
    require(final_file["Final"]["Key"] not in keys, "final collides with source")
    require(digest == review["dry_run_sha256"] == action["gc_plan_sha256"],
            "canonical dry-run digest mismatch")
    require(action["max_upload_posts"] == action["max_purge_posts"] == 0 and
            action["no_replay_after_unknown"] is True, "mutation/replay guard missing")
    max_per_pass = action["max_sources_per_pass"]
    require(type(max_per_pass) is int and 1 <= max_per_pass <= 24, "invalid per-pass ceiling")
    per_pass = review["allowed_passes"]
    require(type(per_pass) is list and per_pass and
            all(type(n) is int and 0 < n <= max_per_pass for n in per_pass) and
            sum(per_pass) == len(sources), "invalid planned pass limits")
    counts = list(accumulate(per_pass))
    require(action["max_soft_delete_posts"] == len(sources) ==
            review["max_soft_delete_posts"], "controller source ceiling mismatch")

    ordered_keys = sorted(keys)
    execution_queue = None
    for index, count in enumerate(counts, 1):
        receipt = load(run_dir / f"pass-{index}-tx.json")
        require(receipt["Version"] == 1 and receipt["PlanSHA256"] == digest and
                receipt["Plan"] == plan, "mutated canonical plan or receipt")
        require(receipt["MaxSourcesPerPass"] == max_per_pass, "mutated pass limit")
        queue_hash = receipt["ExecutionQueueSHA256"]
        require(isinstance(queue_hash, str) and len(queue_hash) == 64, "missing queue seal")
        if execution_queue is None:
            execution_queue = queue_hash
        require(queue_hash == execution_queue, "execution queue switched between passes")
        expected_phase = "complete" if index == len(counts) else "paused"
        require(receipt["Phase"] == expected_phase, "incorrect pass phase")
        attempts = receipt["Attempts"]
        require(type(attempts) is dict and len(attempts) == count, "receipt count mismatch")
        require(set(attempts).issubset(keys) and
                set(attempts.values()) == {"confirmed"}, "unknown or unconfirmed source")
        require(set(attempts) == set(ordered_keys[:count]), "receipt does not confirm the exact source prefix")
        log = (run_dir / f"pass-{index}.log").read_text(encoding="utf-8")
        commits = [line.split()[1:] for line in log.splitlines()
                   if line.startswith("CHUNKFS_GC_EXECUTION_LOCAL_COMMIT ")]
        require(len(commits) == 1, "pass log must contain exactly one local commit")
        fields = dict(field.split("=", 1) for field in commits[0])
        require(len(fields) == len(commits[0]) and fields.get("confirmed_objects") == str(count)
                and fields.get("phase") == expected_phase and fields.get("approval_sha256") == digest,
                "pass log and receipt disagree")
    return {
        "soft_delete_receipt_chain_consistent": True,
        "scope_matches": True,
        "sources": len(sources),
        "source_bytes": plan["SourceBytes"],
        "final_size": plan["FinalBytes"],
        "confirmed_passes": counts,
        "no_cloud_mutations_by_auditor": True,
        "permanent_purge_not_approved_by_auditor": True,
        "provider_trash_visibility_not_proven_by_this_audit": True,
        "canonical_plan_sha256": digest,
    }


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--review", required=True, type=Path)
    parser.add_argument("--run", required=True, type=Path)
    args = parser.parse_args()
    try:
        result = verify_chain(args.review, args.run)
    except (OSError, KeyError, TypeError, ValueError, json.JSONDecodeError) as exc:
        print("SOFT_DELETE_CHAIN_AUDIT_STOP: " + type(exc).__name__, file=sys.stderr)
        return 1
    print(json.dumps(result, indent=2, sort_keys=True))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
