"""Synthetic corruption tests for the paused GC checkpoint auditor."""
import copy
import json
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch

import audit_gc_paused_prefix as audit
from test_audit_512_gc_plan import fixture


class PausedGCAuditTests(unittest.TestCase):
    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        self.root = Path(temp.name)
        self.review = self.root / "fresh512-172-source-gc-review"
        self.original = self.root / "fresh512-172-source-gc-live"
        self.resume = self.root / "fresh512-172-source-gc-resume"
        self.snapshot = self.root / "snapshot"
        for p in (self.review, self.original, self.resume, self.snapshot):
            p.mkdir()
        plan, review, digest, scope = fixture()
        pin = patch.object(audit, "PLAN_SHA", digest)
        pin.start()
        self.addCleanup(pin.stop)
        self.digest = digest
        (self.review / "canonical-plan.json").write_bytes(json.dumps(plan, indent=2).encode() + b"\n")
        self.put(self.review / "review.json", review)
        file = plan["Files"][0]
        self.sources = file["Sources"]
        self.keys = [s["Key"] for s in self.sources]
        self.before = {"Version": 1, "Scope": scope, "MaximumBytes": 24000000000,
                       "ReservedBytes": 1000, "AttemptedOps": 10}
        initial = {"scope": scope, "gc_plan_sha256": digest,
                   "exact_soft_delete_targets": self.sources,
                   "protected_final": file["Final"], "max_sources_per_pass": 24,
                   "max_upload_posts": 0, "max_purge_posts": 0,
                   "no_replay_after_unknown": True, "max_soft_delete_posts": 172,
                   "per_pass_limits": [24] * 7 + [4]}
        self.put(self.original / "action.json", initial)
        for i in (1, 2, 3):
            directory = self.original if i < 3 else self.resume
            tx = {"Version": 1, "PlanSHA256": digest, "Plan": plan,
                  "Phase": "paused", "MaxSourcesPerPass": 24,
                  "ExecutionQueueSHA256": "a" * 64,
                  "Attempts": dict.fromkeys(self.keys[:i*24], "confirmed")}
            self.put(directory / f"pass-{i}-tx.json", tx)
            (directory / f"pass-{i}.log").write_text(
                f"CHUNKFS_GC_EXECUTION_LOCAL_COMMIT phase=paused confirmed_objects={i*24} approval_sha256={digest}\n")
        self.copy(self.original / "pass-2-tx.json", self.resume / "paused-tx.json")
        action = copy.deepcopy(initial)
        action.update(already_confirmed=48, max_soft_delete_posts=124,
                      exact_soft_delete_targets=self.sources[48:], normal_tls=True,
                      per_pass_limits=[24]*5+[4],
                      expected_delete_keys_per_pass=[self.keys[i:i+24] for i in range(48,172,24)],
                      original_paused_tx_sha256=audit.sha(self.resume / "paused-tx.json"),
                      initial_transfer_budget=self.before)
        self.put(self.resume / "action.json", action)
        self.copy(self.resume / "pass-3-tx.json", self.snapshot / "gc-current-tx.json")
        self.put(self.snapshot / "gc-active.json", {"Version": 1, "PlanSHA256": digest})
        self.put(self.snapshot / "gc-budget.json", dict(self.before, ReservedBytes=3000, AttemptedOps=40))

    @staticmethod
    def put(path, value):
        path.write_bytes(json.dumps(value).encode())

    @staticmethod
    def copy(source, target):
        target.write_bytes(source.read_bytes())

    def mutate(self, path, function):
        value = audit.load(path)
        function(value)
        self.put(path, value)

    def run_audit(self):
        return audit.verify(self.root, self.snapshot)

    def test_valid(self):
        result = self.run_audit()
        self.assertEqual((result["confirmed"], result["remaining"]), (72,100))
        self.assertEqual(result["additional_reserved_bytes"], 2000)
        self.assertFalse(result["delete_authorized_by_auditor"])
        self.assertTrue(result["fresh_provider_review_required"])

    def test_wrong_current_bytes(self):
        p = self.snapshot / "gc-current-tx.json"
        p.write_bytes(p.read_bytes() + b"\n")
        with self.assertRaisesRegex(ValueError, "differs"):
            self.run_audit()

    def test_unconfirmed_intent(self):
        self.mutate(self.resume / "pass-3-tx.json",
                    lambda x: x["Attempts"].update({self.keys[71]: "intent"}))
        with self.assertRaisesRegex(ValueError, "confirmed prefix"):
            self.run_audit()

    def test_wrong_key_same_count(self):
        def change(x):
            del x["Attempts"][self.keys[70]]
            x["Attempts"][self.keys[72]] = "confirmed"
        self.mutate(self.resume / "pass-3-tx.json", change)
        with self.assertRaisesRegex(ValueError, "confirmed prefix"):
            self.run_audit()

    def test_changed_resume_authority(self):
        self.mutate(self.resume / "action.json",
                    lambda x: x["expected_delete_keys_per_pass"][0].reverse())
        with self.assertRaisesRegex(ValueError, "key authority"):
            self.run_audit()

    def test_replay_authority(self):
        self.mutate(self.resume / "action.json",
                    lambda x: x.update(no_replay_after_unknown=False))
        with self.assertRaisesRegex(ValueError, "unsafe action"):
            self.run_audit()

    def test_changed_seal(self):
        self.mutate(self.resume / "pass-3-tx.json",
                    lambda x: x.update(ExecutionQueueSHA256="b"*64))
        with self.assertRaisesRegex(ValueError, "queue seal"):
            self.run_audit()

    def test_fence_removed(self):
        self.put(self.snapshot / "gc-active.json", {})
        with self.assertRaisesRegex(ValueError, "fence mismatch"):
            self.run_audit()

    def test_budget_regressed(self):
        self.mutate(self.snapshot / "gc-budget.json", lambda x: x.update(AttemptedOps=9))
        with self.assertRaisesRegex(ValueError, "regressed"):
            self.run_audit()

    def test_wrong_baseline(self):
        p = self.resume / "paused-tx.json"
        p.write_bytes(p.read_bytes() + b"\n")
        with self.assertRaisesRegex(ValueError, "baseline mismatch"):
            self.run_audit()


if __name__ == "__main__":
    unittest.main()
