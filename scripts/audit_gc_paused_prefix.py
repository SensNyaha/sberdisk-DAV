"""Validate a paused 512 MiB GC continuation, without authorizing mutations."""
import argparse
import hashlib
import json
from pathlib import Path
import re
import sys

from audit_512_gc_plan import audit as audit_original_plan

PLAN_SHA = "73213fc819982b0e983782c6246669e4acc7321e62b20b9f44aa70cdcf03ecdb"
SCOPE = "/_go_sberdisk_rwtest_v145large_d6f4337d3a12499b"
HEX = re.compile(r"[0-9a-f]{64}")


def require(ok, message):
    if not ok:
        raise ValueError(message)


def load(path):
    return json.loads(path.read_bytes())


def sha(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


def verify(dist, snapshot):
    review = dist / "fresh512-172-source-gc-review"
    original = dist / "fresh512-172-source-gc-live"
    resume = dist / "fresh512-172-source-gc-resume"
    plan_path = review / "canonical-plan.json"
    require(sha(plan_path) == PLAN_SHA, "canonical plan digest mismatch")
    plan = load(plan_path)
    audit_original_plan(plan_path.read_bytes(), (review / "review.json").read_bytes(),
                        PLAN_SHA, SCOPE)
    initial = load(original / "action.json")
    action = load(resume / "action.json")
    file, = plan["Files"]
    sources = file["Sources"]
    keys = [s["Key"] for s in sources]
    require(plan["Version"] == 1 and plan["Backend"] == "sberdisk"
            and plan["Scope"] == SCOPE and plan["DryRun"] is True
            and plan["MutationAuthorized"] is False
            and plan["RequiresFreshReview"] is True, "unsafe canonical plan")
    require(len(keys) == len(set(keys)) == plan["SourceObjects"] == 172
            and plan["SourceBytes"] == 360710144
            and plan["FinalBytes"] == 536870875, "incorrect inventory")
    for entry, allowed_sources in ((initial, sources), (action, sources[48:])):
        require(entry["scope"] == SCOPE and entry["gc_plan_sha256"] == PLAN_SHA
                and entry["exact_soft_delete_targets"] == allowed_sources
                and entry["protected_final"] == file["Final"], "action mismatch")
        require(entry["max_sources_per_pass"] == 24
                and entry["max_upload_posts"] == entry["max_purge_posts"] == 0
                and entry["no_replay_after_unknown"] is True, "unsafe action")
    require(initial["max_soft_delete_posts"] == 172
            and initial["per_pass_limits"] == [24] * 7 + [4],
            "initial pass policy mismatch")
    require(action["already_confirmed"] == 48
            and action["max_soft_delete_posts"] == 124
            and action["per_pass_limits"] == [24] * 5 + [4]
            and action["normal_tls"] is True, "resume pass policy mismatch")
    require(action["expected_delete_keys_per_pass"] ==
            [keys[i:i + 24] for i in range(48, 172, 24)],
            "resume key authority mismatch")
    queue = None
    for i in (1, 2, 3):
        folder = original if i < 3 else resume
        receipt_path = folder / f"pass-{i}-tx.json"
        receipt = load(receipt_path)
        require(receipt["Version"] == 1 and receipt["PlanSHA256"] == PLAN_SHA
                and receipt["Plan"] == plan and receipt["Phase"] == "paused"
                and receipt["MaxSourcesPerPass"] == 24, "receipt identity mismatch")
        seal = receipt["ExecutionQueueSHA256"]
        require(isinstance(seal, str) and HEX.fullmatch(seal), "invalid queue seal")
        if queue is None:
            queue = seal
        require(seal == queue, "changed queue seal")
        require(receipt["Attempts"] == dict.fromkeys(keys[:i * 24], "confirmed"),
                "receipt is not the exact confirmed prefix")
        log = (folder / f"pass-{i}.log").read_text(encoding="utf-8").strip()
        require("CHUNKFS_GC_EXECUTION_LOCAL_COMMIT" in log
                and f"confirmed_objects={24 * i} " in log
                and "phase=paused " in log and f"approval_sha256={PLAN_SHA}" in log,
                "commit marker mismatch")
    require(sha(original / "pass-2-tx.json") ==
            sha(resume / "paused-tx.json") == action["original_paused_tx_sha256"],
            "continuation baseline mismatch")
    current = snapshot / "gc-current-tx.json"
    require(sha(current) == sha(resume / "pass-3-tx.json"),
            "current transaction differs from last confirmed checkpoint")
    require(load(snapshot / "gc-active.json") == {"Version": 1, "PlanSHA256": PLAN_SHA},
            "protective fence mismatch")
    before = action["initial_transfer_budget"]
    after = load(snapshot / "gc-budget.json")
    for ledger in (before, after):
        require(ledger["Version"] == 1 and ledger["Scope"] == SCOPE
                and ledger["MaximumBytes"] == 24000000000,
                "budget identity mismatch")
        require(type(ledger["ReservedBytes"]) is int
                and 0 <= ledger["ReservedBytes"] <= ledger["MaximumBytes"]
                and type(ledger["AttemptedOps"]) is int
                and ledger["AttemptedOps"] >= 0, "invalid budget counters")
    require(after["ReservedBytes"] >= before["ReservedBytes"]
            and after["AttemptedOps"] >= before["AttemptedOps"],
            "budget counters regressed")
    return {"local_checkpoint_consistent": True, "confirmed": 72,
            "remaining": 100, "phase": "paused", "fence_retained": True,
            "current_tx_sha256": sha(current), "ledger": after,
            "additional_reserved_bytes": after["ReservedBytes"] - before["ReservedBytes"],
            "additional_attempted_ops": after["AttemptedOps"] - before["AttemptedOps"],
            "fresh_provider_review_required": True,
            "delete_authorized_by_auditor": False, "purge_authorized_by_auditor": False}


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--dist", required=True, type=Path)
    parser.add_argument("--snapshot", required=True, type=Path)
    args = parser.parse_args()
    try:
        result = verify(args.dist, args.snapshot)
    except (OSError, KeyError, TypeError, ValueError, IndexError) as exc:
        print("PAUSED_PREFIX_AUDIT_STOP: " + str(exc), file=sys.stderr)
        return 1
    print(json.dumps(result, indent=2, sort_keys=True))
    return 0


if __name__ == "__main__":
    sys.exit(main())
