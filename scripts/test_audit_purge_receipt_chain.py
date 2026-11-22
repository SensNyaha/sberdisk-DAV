"""Fail-closed synthetic proof checks for three-pass permanent purge."""

import hashlib
import json
from pathlib import Path
from tempfile import TemporaryDirectory
import unittest

from audit_purge_receipt_chain import PurgeEvidenceMismatch, verify_purge_chain


def save(path, value):
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(json.dumps(value), encoding="utf-8")


class PurgeAuditTests(unittest.TestCase):
    def setUp(self):
        self.temp = TemporaryDirectory()
        self.addCleanup(self.temp.cleanup)
        root = Path(self.temp.name)
        self.gc = root / "gc"
        self.purge = root / "purge"
        self.sources = [
            {"Key": f"chunkfs/v/block-{n}", "Identity": {"ID": n + 1000, "Size": 2048},
             "SHA256": f"{n:064x}"}
            for n in range(69)
        ]
        self.final = {"Key": "files/final.bin", "Identity": {"ID": 5, "Size": 500},
                      "SHA256": "f" * 64}
        self.plan = {
            "Version": 1, "Backend": "sberdisk", "Scope": "/_go_sberdisk_rwtest_v142large_0123456789abcdef",
            "DryRun": True, "MutationAuthorized": False, "RequiresFreshReview": True,
            "SourceObjects": 69, "SourceBytes": 69 * 2048, "FinalBytes": 500,
            "Sources": self.sources, "Contexts": [
                {"SourceObjects": 0, "Files": [{"Final": self.final, "Sources": []}]}
            ],
        }
        raw = json.dumps(self.plan).encode()
        self.sha = hashlib.sha256(raw).hexdigest()
        (self.gc / "purge-plan.json").parent.mkdir(parents=True, exist_ok=True)
        (self.gc / "purge-plan.json").write_bytes(raw)
        scope = self.plan["Scope"]
        save(self.gc / "result.json", {
            "passed": True, "trash_proofs": 69, "final_only_verified": True,
            "runtime": "exited", "oom": False, "jwt_discarded": True,
            "purge_plan_sha256": self.sha,
        })
        save(self.gc / "action.json", {
            "volume": "source-volume", "scope": scope, "protected_final": self.final,
            "exact_soft_delete_targets": self.sources,
        })
        save(self.purge / "action.json", {
            "scope": scope, "original_volume_readonly": "source-volume",
            "purge_plan_sha256": self.sha, "exact_targets": self.sources,
            "protected_final": self.final, "per_pass": 24,
            "max_permanent_posts": 69, "max_upload_posts": 0,
            "max_soft_delete_posts": 0, "no_uncertain_post_replay": True,
            "expected_quota_delta_bytes": 69 * 2048,
        })
        for i, count in enumerate((24, 48, 69), 1):
            phase = "complete" if i == 3 else "paused"
            save(self.purge / f"pass-{i}-tx.json", {
                "Version": 1, "Plan": self.plan, "PlanSHA256": self.sha,
                "ExecutionQueueSHA256": "a" * 64, "MaxSourcesPerPass": 24,
                "Phase": phase, "QuotaObserved": i == 3,
                "QuotaBefore": {"AvailableBytes": 9999},
                "QuotaAfter": {"AvailableBytes": 9999 + 69 * 2048},
                "Attempts": {x["Key"]: "confirmed" for x in self.sources[:count]},
            })
            (self.purge / f"pass-{i}.log").write_text(
                f"CHUNKFS_PURGE_LOCAL_COMMIT phase={phase} source_objects=69 confirmed_objects={count}\n",
                encoding="utf-8")

    def transaction(self, n):
        path = self.purge / f"pass-{n}-tx.json"
        return json.loads(path.read_bytes()), path

    def test_complete_transaction_chain(self):
        report = verify_purge_chain(self.gc, self.purge)
        self.assertEqual(report["pass_confirmations"], [24, 48, 69])
        self.assertEqual(report["released_quota_bytes"], 69 * 2048)
        self.assertFalse(report["terminal_cold_fuse_verified"])

    def test_nil_sources_in_go_json_accepted(self):
        for number in (1, 2, 3):
            tx, file = self.transaction(number)
            tx["Plan"]["Contexts"][0]["Files"][0]["Sources"] = None
            save(file, tx)
        self.plan["Contexts"][0]["Files"][0]["Sources"] = None
        raw = json.dumps(self.plan).encode()
        new_sha = hashlib.sha256(raw).hexdigest()
        (self.gc / "purge-plan.json").write_bytes(raw)
        gc_result = json.loads((self.gc / "result.json").read_bytes())
        gc_result["purge_plan_sha256"] = new_sha
        save(self.gc / "result.json", gc_result)
        action = json.loads((self.purge / "action.json").read_bytes())
        action["purge_plan_sha256"] = new_sha
        save(self.purge / "action.json", action)
        for number in (1, 2, 3):
            tx, file = self.transaction(number)
            tx["PlanSHA256"] = new_sha
            save(file, tx)
        self.assertTrue(verify_purge_chain(self.gc, self.purge)["purge_receipt_chain_consistent"])

    def test_nonempty_sources_in_final_only_context_rejected(self):
        self.plan["Contexts"][0]["Files"][0]["Sources"] = [self.sources[0]]
        raw = json.dumps(self.plan).encode()
        new_sha = hashlib.sha256(raw).hexdigest()
        (self.gc / "purge-plan.json").write_bytes(raw)
        gc_result = json.loads((self.gc / "result.json").read_bytes())
        gc_result["purge_plan_sha256"] = new_sha
        save(self.gc / "result.json", gc_result)
        action = json.loads((self.purge / "action.json").read_bytes())
        action["purge_plan_sha256"] = new_sha
        save(self.purge / "action.json", action)
        for number in (1, 2, 3):
            tx, file = self.transaction(number)
            tx["PlanSHA256"] = new_sha
            tx["Plan"]["Contexts"][0]["Files"][0]["Sources"] = [self.sources[0]]
            save(file, tx)
        with self.assertRaisesRegex(PurgeEvidenceMismatch, "final-only"):
            verify_purge_chain(self.gc, self.purge)

    def test_empty_map_sources_rejected(self):
        # Falsy objects other than Go nil or a real empty slice are invalid.
        self.plan["Contexts"][0]["Files"][0]["Sources"] = {}
        raw = json.dumps(self.plan).encode()
        new_sha = hashlib.sha256(raw).hexdigest()
        (self.gc / "purge-plan.json").write_bytes(raw)
        gc_result = json.loads((self.gc / "result.json").read_bytes())
        gc_result["purge_plan_sha256"] = new_sha
        save(self.gc / "result.json", gc_result)
        action = json.loads((self.purge / "action.json").read_bytes())
        action["purge_plan_sha256"] = new_sha
        save(self.purge / "action.json", action)
        for number in (1, 2, 3):
            tx, file = self.transaction(number)
            tx["PlanSHA256"] = new_sha
            tx["Plan"]["Contexts"][0]["Files"][0]["Sources"] = {}
            save(file, tx)
        with self.assertRaisesRegex(PurgeEvidenceMismatch, "final-only"):
            verify_purge_chain(self.gc, self.purge)

    def test_changed_final_refused(self):
        file = self.purge / "action.json"
        action = json.loads(file.read_bytes())
        action["protected_final"]["Identity"]["ID"] = 99
        save(file, action)
        with self.assertRaisesRegex(PurgeEvidenceMismatch, "protected final"):
            verify_purge_chain(self.gc, self.purge)

    def test_unknown_attempt_refused(self):
        tx, file = self.transaction(3)
        del tx["Attempts"][self.sources[0]["Key"]]
        tx["Attempts"]["unknown"] = "confirmed"
        save(file, tx)
        with self.assertRaisesRegex(PurgeEvidenceMismatch, "unknown"):
            verify_purge_chain(self.gc, self.purge)

    def test_unconfirmed_attempt_refused(self):
        tx, file = self.transaction(2)
        tx["Attempts"][self.sources[4]["Key"]] = "intent"
        save(file, tx)
        with self.assertRaisesRegex(PurgeEvidenceMismatch, "unconfirmed"):
            verify_purge_chain(self.gc, self.purge)

    def test_quota_mismatch_refused(self):
        tx, file = self.transaction(3)
        tx["QuotaAfter"]["AvailableBytes"] -= 1
        save(file, tx)
        with self.assertRaisesRegex(PurgeEvidenceMismatch, "released quota"):
            verify_purge_chain(self.gc, self.purge)

    def test_final_overlap_refused(self):
        file = self.purge / "action.json"
        action = json.loads(file.read_bytes())
        action["protected_final"] = self.sources[0]
        save(file, action)
        with self.assertRaisesRegex(PurgeEvidenceMismatch, "protected final"):
            verify_purge_chain(self.gc, self.purge)

    def test_controller_pass_requires_cold_mount(self):
        save(self.purge / "result.json", {"passed": True, "available_delta": 69 * 2048,
             "cold_ranges": 2, "erofs": True, "mount_absent": True,
             "runtime": "exited", "oom": False, "jwt_discarded": True,
             "original_local_evidence_exact": True,
             "same_terminal_receipt": True, "snapshot_copied": True,
             "helpers_terminal": True})
        with self.assertRaisesRegex(PurgeEvidenceMismatch, "terminal controller"):
            verify_purge_chain(self.gc, self.purge)

    def test_full_controller_success(self):
        save(self.purge / "result.json", {"passed": True, "available_delta": 69 * 2048,
             "cold_ranges": 3, "erofs": True, "mount_absent": True,
             "runtime": "exited", "oom": False, "jwt_discarded": True,
             "original_local_evidence_exact": True,
             "same_terminal_receipt": True, "snapshot_copied": True,
             "helpers_terminal": True})
        self.assertTrue(verify_purge_chain(self.gc, self.purge)["terminal_cold_fuse_verified"])

    def test_no_terminal_receipt_identity_refused(self):
        save(self.purge / "result.json", {"passed": True, "available_delta": 69 * 2048,
             "cold_ranges": 3, "erofs": True, "mount_absent": True,
             "runtime": "exited", "oom": False, "jwt_discarded": True,
             "original_local_evidence_exact": True,
             "same_terminal_receipt": False, "snapshot_copied": True,
             "helpers_terminal": True})
        with self.assertRaisesRegex(PurgeEvidenceMismatch, "terminal controller"):
            verify_purge_chain(self.gc, self.purge)


if __name__ == "__main__":
    unittest.main()
