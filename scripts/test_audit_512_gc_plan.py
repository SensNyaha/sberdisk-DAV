import copy
import hashlib
import json
import pathlib
import unittest

import audit_512_gc_plan as audit


def obj(scope, key, ident, size, content):
    return {
        "Key": key,
        "PathDigest": audit.digest((scope + "\0" + key).encode()),
        "SHA256": audit.digest(content.encode()),
        "Identity": {"ID": ident, "Size": size},
    }


def fixture():
    scope = "/_go_sberdisk_rwtest_v145large_d6f4337d3a12499b"
    volume = "ec38e56f6667578702e64254fc83e803"
    sources = [
        obj(scope, "chunkfs/" + volume + "/block-" + format(i, "012d")
            + "-gen-00000000000000002273", 2000 + i,
            audit.BLOCK, "source-" + str(i))
        for i in range(audit.OBJECTS)
    ]
    final = obj(scope, "files/large-ordinary.bin", 777,
                audit.FINAL_BYTES, "protected-512")
    plan = {
        "Version": 1, "Backend": "sberdisk", "Scope": scope,
        "DryRun": True, "MutationAuthorized": False,
        "RequiresFreshReview": True,
        "SourceObjects": audit.OBJECTS,
        "SourceBytes": audit.SOURCE_BYTES,
        "FinalBytes": audit.FINAL_BYTES,
        "Files": [{"VolumeID": volume, "Final": final, "Sources": sources}],
    }
    raw = json.dumps(plan, indent=2).encode() + b"\n"
    sha = audit.digest(raw)
    review = {
        "status": "offline_candidate_only",
        "provider_calls": 0,
        "scope": scope,
        "dry_run_sha256": sha,
        "source_objects": audit.OBJECTS,
        "candidate_bytes": audit.SOURCE_BYTES,
        "protected_final": copy.deepcopy(final),
        "exact_soft_delete_candidates": copy.deepcopy(sources),
        "post_limits_per_pass": audit.PASSES[:],
        "max_soft_delete_posts": audit.OBJECTS,
        "max_upload_posts": 0, "max_purge_posts_in_gc": 0,
        "purge_requires_separate_trash_and_final_proof": True,
        "no_unknown_replay": True,
        "ledger_change_applied": False,
        "current_ledger": {
            "Scope": scope, "MaximumBytes": 12000000000,
            "ReservedBytes": 3818617047, "AttemptedOps": 1732,
        },
        "current_ledger_sha256": audit.digest(b"ledger"),
        "proposed_payload_limit": 18000000000,
        "source_volume": "go-sberdisk-synthetic-data",
        "image": "sha256:" + audit.digest(b"synthetic-image"),
        "manifest_raw_sha256": audit.digest(b"manifest"),
    }
    return plan, review, sha, scope


def check(plan, review, sha=None, scope=None):
    raw = json.dumps(plan, indent=2).encode() + b"\n"
    if sha is None:
        sha = audit.digest(raw)
    if scope is None:
        scope = "/_go_sberdisk_rwtest_v145large_d6f4337d3a12499b"
    return audit.audit(raw, json.dumps(review).encode(), sha, scope)


class Audit512GCPlanTest(unittest.TestCase):
    def test_full_172_source_plan_passes_without_network(self):
        plan, review, sha, scope = fixture()
        result = check(plan, review, sha, scope)
        self.assertEqual(result["source_objects"], 172)
        self.assertEqual(result["passes"], [24] * 7 + [4])
        self.assertEqual(result["provider_calls"], 0)
        self.assertFalse(result["delete_authorized"])

    def test_raw_plan_sha_must_match_immutable_pin(self):
        plan, review, sha, scope = fixture()
        plan["Files"][0]["Final"]["SHA256"] = audit.digest(b"tamper")
        with self.assertRaisesRegex(audit.AuditFailure, "canonical plan bytes"):
            check(plan, review, sha, scope)

    def test_fresh_review_required_and_mutation_denied(self):
        for field, value in (
            ("MutationAuthorized", True),
            ("RequiresFreshReview", False),
            ("DryRun", False),
        ):
            with self.subTest(field=field):
                plan, review, _, scope = fixture()
                plan[field] = value
                with self.assertRaises(audit.AuditFailure):
                    check(plan, review, scope=scope)

    def test_reject_modified_source_identity_even_if_plan_rehashed(self):
        plan, review, _, scope = fixture()
        plan["Files"][0]["Sources"][7]["Identity"]["ID"] += 100000
        review["dry_run_sha256"] = audit.digest(
            json.dumps(plan, indent=2).encode() + b"\n")
        with self.assertRaisesRegex(audit.AuditFailure, "candidates differ"):
            check(plan, review, scope=scope)

    def test_duplicate_provider_id_rejected_even_with_matching_review(self):
        plan, review, _, scope = fixture()
        plan["Files"][0]["Sources"][1]["Identity"]["ID"] = 2000
        review["exact_soft_delete_candidates"] = copy.deepcopy(
            plan["Files"][0]["Sources"])
        review["dry_run_sha256"] = audit.digest(
            json.dumps(plan, indent=2).encode() + b"\n")
        with self.assertRaisesRegex(audit.AuditFailure, "duplicate or invalid ID"):
            check(plan, review, scope=scope)

    def test_reject_foreign_source_volume_and_bad_path_digest(self):
        for change in ("volume", "digest"):
            with self.subTest(change=change):
                plan, review, _, scope = fixture()
                target = plan["Files"][0]["Sources"][3]
                if change == "volume":
                    target["Key"] = target["Key"].replace(
                        "ec38e56f6667578702e64254fc83e803",
                        "00000000000000000000000000000001")
                    target["PathDigest"] = audit.digest(
                        (scope + "\0" + target["Key"]).encode())
                else:
                    target["PathDigest"] = audit.digest(b"wrong")
                review["exact_soft_delete_candidates"] = copy.deepcopy(
                    plan["Files"][0]["Sources"])
                review["dry_run_sha256"] = audit.digest(
                    json.dumps(plan, indent=2).encode() + b"\n")
                with self.assertRaises(audit.AuditFailure):
                    check(plan, review, scope=scope)

    def test_reject_unauthorized_purge_upload_or_eighth_pass(self):
        for key, value in (
            ("max_purge_posts_in_gc", 1),
            ("max_upload_posts", 1),
            ("post_limits_per_pass", [24] * 8),
            ("no_unknown_replay", False),
            ("provider_calls", 1),
            ("ledger_change_applied", True),
        ):
            with self.subTest(key=key):
                plan, review, _, scope = fixture()
                review[key] = value
                with self.assertRaises(audit.AuditFailure):
                    check(plan, review, scope=scope)

    def test_reject_missing_final_or_unmatched_review(self):
        plan, review, _, scope = fixture()
        review["protected_final"]["Identity"]["ID"] += 1
        with self.assertRaisesRegex(audit.AuditFailure, "final identity differs"):
            check(plan, review, scope=scope)

    def test_reject_ledger_account_or_spent_budget_drift(self):
        for modification in ("scope", "negative", "limit"):
            with self.subTest(modification=modification):
                plan, review, _, scope = fixture()
                if modification == "scope":
                    review["current_ledger"]["Scope"] = "/foreign"
                if modification == "negative":
                    review["current_ledger"]["ReservedBytes"] = -1
                if modification == "limit":
                    review["current_ledger"]["ReservedBytes"] = 19000000000
                with self.assertRaises(audit.AuditFailure):
                    check(plan, review, scope=scope)

    def test_original_retained_provider_512_plan_when_present(self):
        base = pathlib.Path(__file__).resolve().parents[1] / "dist" / "fresh512-172-source-gc-review"
        planfile, reviewfile = base / "canonical-plan.json", base / "review.json"
        if not planfile.is_file() or not reviewfile.is_file():
            self.skipTest("private retained 512 MiB provider evidence absent from CI")
        result = audit.audit(
            planfile.read_bytes(), reviewfile.read_bytes(),
            "73213fc819982b0e983782c6246669e4acc7321e62b20b9f44aa70cdcf03ecdb",
            "/_go_sberdisk_rwtest_v145large_d6f4337d3a12499b",
        )
        self.assertEqual(result["audit"], "PASS")
        self.assertEqual(result["source_bytes"], 360710144)


if __name__ == "__main__":
    unittest.main()
