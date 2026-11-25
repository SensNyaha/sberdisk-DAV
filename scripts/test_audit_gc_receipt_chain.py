"""Synthetic fail-closed tests for bounded GC checkpoint audit."""

import hashlib
import json
from pathlib import Path
from tempfile import TemporaryDirectory
import unittest

from audit_gc_receipt_chain import GCEvidenceError, verify_chain


def save(path, value):
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(json.dumps(value), encoding="utf-8")


class GCReceiptChainTests(unittest.TestCase):
    def setUp(self):
        self.temp = TemporaryDirectory()
        self.addCleanup(self.temp.cleanup)
        self.root = Path(self.temp.name)
        self.review = self.root / "review"
        self.run = self.root / "run"
        scope = "/_go_sberdisk_rwtest_v142large_0123456789abcdef"
        self.sources = [
            {"Key": f"chunkfs/block-{i}", "Identity": {"ID": 20 + i, "Size": 2097152}, "SHA256": f"{i+1:064x}"}
            for i in range(5)
        ]
        self.final = {"Key": "files/large-ordinary.bin",
                      "Identity": {"ID": 99, "Size": 777}, "SHA256": "a"*64}
        self.plan = {
            "Version": 1, "Backend": "sberdisk", "Scope": scope,
            "DryRun": True, "MutationAuthorized": False, "RequiresFreshReview": True,
            "SourceObjects": 5, "SourceBytes": 5 * 2097152, "FinalBytes": 777,
            "Files": [{"Final": self.final, "Sources": self.sources}],
        }
        raw = json.dumps(self.plan).encode()
        self.digest = hashlib.sha256(raw).hexdigest()
        (self.review / "canonical-plan.json").parent.mkdir(parents=True, exist_ok=True)
        (self.review / "canonical-plan.json").write_bytes(raw)
        save(self.review / "review.json", {
            "scope": scope, "dry_run_sha256": self.digest,
            "exact_sources": self.sources, "final_retained": self.final,
            "allowed_passes": [2, 2, 1], "max_soft_delete_posts": 5,
        })
        save(self.run / "action.json", {
            "scope": scope, "gc_plan_sha256": self.digest,
            "exact_soft_delete_targets": self.sources, "protected_final": self.final,
            "max_sources_per_pass": 2, "max_soft_delete_posts": 5,
            "max_upload_posts": 0, "max_purge_posts": 0,
            "no_replay_after_unknown": True,
        })
        for i, count in enumerate((2, 4, 5), 1):
            phase = "complete" if i == 3 else "paused"
            save(self.run / f"pass-{i}-tx.json", {
                "Version": 1, "PlanSHA256": self.digest,
                "ExecutionQueueSHA256": "c" * 64,
                "Plan": self.plan, "Phase": phase,
                "MaxSourcesPerPass": 2,
                "Attempts": {s["Key"]: "confirmed" for s in self.sources[:count]},
            })
            (self.run / f"pass-{i}.log").write_text(
                "CHUNKFS_GC_EXECUTION_LOCAL_COMMIT "
                f"phase={phase} confirmed_objects={count} approval_sha256={self.digest}\n",
                encoding="utf-8")

    def receipt(self, i):
        f = self.run / f"pass-{i}-tx.json"
        return json.loads(f.read_bytes()), f

    def test_valid_chain_does_not_claim_cloud_trash(self):
        result = verify_chain(self.review, self.run)
        self.assertEqual(result["confirmed_passes"], [2, 4, 5])
        self.assertTrue(result["soft_delete_receipt_chain_consistent"])
        self.assertTrue(result["provider_trash_visibility_not_proven_by_this_audit"])

    def test_unknown_source_rejected(self):
        receipt, f = self.receipt(3)
        receipt["Attempts"]["chunkfs/foreign"] = "confirmed"
        save(f, receipt)
        with self.assertRaisesRegex(GCEvidenceError, "receipt count"):
            verify_chain(self.review, self.run)

    def test_missing_confirmation_rejected(self):
        receipt, f = self.receipt(2)
        receipt["Attempts"][self.sources[2]["Key"]] = "pending"
        save(f, receipt)
        with self.assertRaisesRegex(GCEvidenceError, "unconfirmed"):
            verify_chain(self.review, self.run)

    def test_receipt_regression_rejected(self):
        receipt, f = self.receipt(3)
        del receipt["Attempts"][self.sources[0]["Key"]]
        receipt["Attempts"]["chunkfs/foreign"] = "confirmed"
        save(f, receipt)
        with self.assertRaises(GCEvidenceError):
            verify_chain(self.review, self.run)

    def test_same_count_out_of_order_prefix_rejected(self):
        receipt, f = self.receipt(1)
        del receipt["Attempts"][self.sources[1]["Key"]]
        receipt["Attempts"][self.sources[2]["Key"]] = "confirmed"
        save(f, receipt)
        with self.assertRaisesRegex(GCEvidenceError, "exact source prefix"):
            verify_chain(self.review, self.run)

    def test_changed_plan_digest_rejected(self):
        receipt, f = self.receipt(1)
        receipt["PlanSHA256"] = "0" * 64
        save(f, receipt)
        with self.assertRaisesRegex(GCEvidenceError, "plan"):
            verify_chain(self.review, self.run)

    def test_unapproved_purge_or_replay_rejected(self):
        f = self.run / "action.json"
        action = json.loads(f.read_bytes())
        action["max_purge_posts"] = 1
        save(f, action)
        with self.assertRaisesRegex(GCEvidenceError, "mutation/replay"):
            verify_chain(self.review, self.run)

    def test_replaced_final_rejected(self):
        f = self.review / "review.json"
        review = json.loads(f.read_bytes())
        review["final_retained"]["Identity"]["ID"] = 100
        save(f, review)
        with self.assertRaisesRegex(GCEvidenceError, "protected final"):
            verify_chain(self.review, self.run)

    def test_log_count_mismatch_rejected(self):
        f = self.run / "pass-3.log"
        f.write_text("CHUNKFS_GC_EXECUTION_LOCAL_COMMIT phase=complete confirmed_objects=4 "
                     f"approval_sha256={self.digest}\n", encoding="utf-8")
        with self.assertRaisesRegex(GCEvidenceError, "log and receipt"):
            verify_chain(self.review, self.run)

    def test_log_count_that_starts_with_expected_digits_rejected(self):
        f = self.run / "pass-1.log"
        f.write_text(f.read_text(encoding="utf-8").replace("confirmed_objects=2", "confirmed_objects=20"),
                     encoding="utf-8")
        with self.assertRaisesRegex(GCEvidenceError, "log and receipt"):
            verify_chain(self.review, self.run)

    def test_duplicate_log_confirmation_fields_rejected(self):
        f = self.run / "pass-1.log"
        f.write_text(f.read_text(encoding="utf-8").replace("confirmed_objects=2", "confirmed_objects=20 confirmed_objects=2"),
                     encoding="utf-8")
        with self.assertRaisesRegex(GCEvidenceError, "log and receipt"):
            verify_chain(self.review, self.run)


if __name__ == "__main__":
    unittest.main()
