#!/usr/bin/env python3
"""Offline, strictly read-only preflight of the 512 MiB / 172-source GC plan.

This compares independent retained review.json and canonical-plan.json
byte-for-byte/digest-bound evidence. It NEVER accesses a provider, mounts a
volume, writes a journal, or authorizes an actual DELETE/PURGE.
A successful audit is NOT a fresh cloud identity/SHA/trash observation.
"""
import argparse
import hashlib
import json
import re
from pathlib import Path

OBJECTS = 172
BLOCK = 2 * 1024 * 1024
SOURCE_BYTES = OBJECTS * BLOCK
FINAL_BYTES = (512 << 20) - 37
PASSES = [24] * 7 + [4]
SOURCE_RE = re.compile(r"^chunkfs/([a-f0-9]{32})/block-[0-9]{12,19}-gen-[0-9]{20}$")
SHA_RE = re.compile(r"^[a-f0-9]{64}$")
SCOPE_RE = re.compile(r"^/_go_sberdisk_rwtest_[a-zA-Z0-9_]+$")
FIELD_KEYS = {"Key", "PathDigest", "SHA256", "Identity"}


class AuditFailure(ValueError):
    pass


def require(condition, text):
    if not condition:
        raise AuditFailure(text)


def digest(data):
    return hashlib.sha256(data).hexdigest()


def exact_object(item, scope, expected_prefix, ids, keys):
    require(isinstance(item, dict) and set(item) == FIELD_KEYS, "invalid object fields")
    key = item["Key"]
    require(isinstance(key, str) and key.startswith(expected_prefix), "unexpected object key")
    require(key not in keys, "duplicate provider key")
    keys.add(key)
    require(SHA_RE.fullmatch(item["SHA256"]) is not None, "invalid object SHA")
    require(item["PathDigest"] == digest((scope + "\0" + key).encode()), "path digest mismatch")
    identity = item["Identity"]
    require(isinstance(identity, dict) and set(identity) == {"ID", "Size"}, "invalid identity")
    ident = identity["ID"]
    require(type(ident) is int and ident > 0 and ident not in ids, "duplicate or invalid ID")
    require(type(identity["Size"]) is int and identity["Size"] > 0, "invalid size")
    ids.add(ident)
    return identity["Size"]


def audit(plan_bytes, review_bytes, expected_sha256, expected_scope):
    require(isinstance(expected_sha256, str) and SHA_RE.fullmatch(expected_sha256), "invalid pinned SHA")
    require(isinstance(expected_scope, str) and SCOPE_RE.fullmatch(expected_scope), "invalid pinned scope")
    require(digest(plan_bytes) == expected_sha256, "canonical plan bytes differ from pin")
    try:
        plan = json.loads(plan_bytes)
        review = json.loads(review_bytes)
    except (TypeError, ValueError) as exc:
        raise AuditFailure("invalid input JSON") from exc
    require(isinstance(plan, dict) and isinstance(review, dict), "invalid object roots")
    require(plan.get("Version") == 1 and plan.get("Backend") == "sberdisk", "unexpected plan backend/version")
    require(plan.get("Scope") == expected_scope == review.get("scope"), "unexpected sandbox scope")
    require(plan.get("DryRun") is True and plan.get("MutationAuthorized") is False and
            plan.get("RequiresFreshReview") is True, "plan improperly authorizes mutation")
    require(plan.get("SourceObjects") == OBJECTS and plan.get("SourceBytes") == SOURCE_BYTES and
            plan.get("FinalBytes") == FINAL_BYTES, "inconsistent source/final sizes")
    require(isinstance(plan.get("Files"), list) and len(plan["Files"]) == 1, "expected exactly one final")
    require(review.get("status") == "offline_candidate_only" and review.get("provider_calls") == 0,
            "review claims an unsupported provider operation")
    require(review.get("dry_run_sha256") == expected_sha256, "review has different approved plan SHA")
    require(review.get("source_objects") == OBJECTS and review.get("candidate_bytes") == SOURCE_BYTES,
            "review inventory mismatch")
    require(review.get("post_limits_per_pass") == PASSES and
            review.get("max_soft_delete_posts") == OBJECTS and
            review.get("max_upload_posts") == 0 and
            review.get("max_purge_posts_in_gc") == 0 and
            review.get("purge_requires_separate_trash_and_final_proof") is True and
            review.get("no_unknown_replay") is True, "cleanup admission policy changed")
    require(review.get("ledger_change_applied") is False, "review claims to mutate ledger")
    ledger = review.get("current_ledger")
    require(isinstance(ledger, dict) and ledger.get("Scope") == expected_scope and
            type(ledger.get("MaximumBytes")) is int and ledger["MaximumBytes"] >= 0 and
            type(ledger.get("ReservedBytes")) is int and 0 <= ledger["ReservedBytes"] <= ledger["MaximumBytes"] and
            type(ledger.get("AttemptedOps")) is int and ledger["AttemptedOps"] >= 0,
            "invalid original transfer budget")
    require(SHA_RE.fullmatch(str(review.get("current_ledger_sha256", ""))) is not None,
            "missing original ledger SHA")
    require(type(review.get("proposed_payload_limit")) is int and
            review["proposed_payload_limit"] > ledger["MaximumBytes"],
            "proposed budget is not a non-applied increase")
    require(review.get("source_volume") and review.get("image") and
            SHA_RE.fullmatch(str(review.get("manifest_raw_sha256", ""))) is not None,
            "missing origin evidence")
    file = plan["Files"][0]
    require(isinstance(file, dict) and
            isinstance(file.get("Sources"), list) and len(file["Sources"]) == OBJECTS and
            file.get("Final") == review.get("protected_final"), "original final identity differs")
    ids, keys = set(), set()
    final_bytes = exact_object(file["Final"], expected_scope, "files/", ids, keys)
    require(final_bytes == FINAL_BYTES, "final size differs")
    require(isinstance(file.get("VolumeID"), str) and
            re.fullmatch("[a-f0-9]{32}", file["VolumeID"]) is not None, "volume ID invalid")
    for source in file["Sources"]:
        match = SOURCE_RE.fullmatch(source.get("Key", "")) if isinstance(source, dict) else None
        require(match is not None and match.group(1) == file["VolumeID"], "foreign or invalid source key")
        require(exact_object(source, expected_scope, "chunkfs/", ids, keys) == BLOCK,
                "source block size differs")
    candidates = review.get("exact_soft_delete_candidates")
    require(isinstance(candidates, list) and len(candidates) == OBJECTS and
            candidates == file["Sources"], "reviewed historical candidates differ from plan")
    require(len(ids) == OBJECTS + 1 and len(keys) == OBJECTS + 1, "duplicate cloud identity")
    return {
        "audit": "PASS",
        "mode": "OFFLINE_ONLY",
        "provider_calls": 0,
        "delete_authorized": False,
        "purge_authorized": False,
        "plan_sha256": expected_sha256,
        "source_objects": OBJECTS,
        "source_bytes": SOURCE_BYTES,
        "final_bytes": FINAL_BYTES,
        "passes": PASSES,
        "original_ledger_reserved_bytes": ledger["ReservedBytes"],
        "fresh_real_provider_review_required": True,
    }


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--plan", required=True, type=Path)
    parser.add_argument("--review", required=True, type=Path)
    parser.add_argument("--expected-plan-sha256", required=True)
    parser.add_argument("--expected-scope", required=True)
    args = parser.parse_args()
    try:
        report = audit(args.plan.read_bytes(), args.review.read_bytes(),
                       args.expected_plan_sha256, args.expected_scope)
    except (AuditFailure, OSError) as exc:
        parser.exit(1, "FAIL: " + str(exc) + "\n")
    print(json.dumps(report, indent=2, sort_keys=True))


if __name__ == "__main__":
    main()
