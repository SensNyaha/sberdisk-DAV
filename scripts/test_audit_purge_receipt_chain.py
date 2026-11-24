"""Fail-closed synthetic proof checks for three-pass permanent purge."""

import hashlib
import json
from pathlib import Path
from tempfile import TemporaryDirectory
import unittest

from audit_purge_receipt_chain import (MULTIFILE_FINALS, PurgeEvidenceMismatch,
                                       deterministic_range_sha256,
                                       verify_purge_chain)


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

    def build_split_cold_evidence(self):
        size = (256 << 20) - 37
        self.final["Identity"]["Size"] = size
        self.plan["FinalBytes"] = size
        raw = json.dumps(self.plan).encode()
        digest = hashlib.sha256(raw).hexdigest()
        (self.gc / "purge-plan.json").write_bytes(raw)
        gcr = json.loads((self.gc / "result.json").read_bytes())
        gcr["purge_plan_sha256"] = digest
        save(self.gc / "result.json", gcr)
        action = json.loads((self.purge / "action.json").read_bytes())
        action.update(purge_plan_sha256=digest, protected_final=self.final,
                      immutable_cli_sha256="d" * 64,
                      volume="purge-source-volume")
        save(self.purge / "action.json", action)
        gc_action = json.loads((self.gc / "action.json").read_bytes())
        gc_action["protected_final"] = self.final
        save(self.gc / "action.json", gc_action)
        for n in (1, 2, 3):
            tx, path = self.transaction(n)
            tx["PlanSHA256"] = digest
            tx["Plan"] = self.plan
            save(path, tx)
        save(self.purge / "result.json", {
            "passed": False, "phase": "cold-kernel-final",
            "error_type": "TimeoutExpired",
            "pass_1": {"phase": "paused", "confirmed_total": 24},
            "pass_2": {"phase": "paused", "confirmed_total": 48},
            "pass_3": {"phase": "complete", "confirmed_total": 69},
            "available_delta": 69 * 2048,
            "same_terminal_receipt": True, "snapshot_copied": True,
            "runtime": "exited", "oom": False, "jwt_discarded": True,
        })
        cold = self.purge.parent / "cold"
        offsets = [0, size // 2, size - 32768]
        save(cold / "action.json", {
            "original_volume_readonly": action["volume"],
            "scope": action["scope"],
            "purge_plan_sha256": digest,
            "protected_final": self.final,
            "pinned_owner_sha256": "d" * 64,
            "read_only": True,
            "provider_mutations_allowed": 0,
            "cloud_session_uploads_allowed": 0,
            "expected_size": size, "read_offsets": offsets,
            "per_range_timeout_seconds": 180,
        })
        save(cold / "result.json", {
            "passed": True, "phase": "read-only-check", "read_only": True,
            "purge_was_not_replayed": True,
            "erofs": True, "mount_absent": True,
            "original_manifest_exact": True,
            "runtime": "exited", "oom": False, "jwt_discarded": True,
            "snapshot_copied": True,
            "range_proofs": [
                {"offset": off, "bytes": 32768,
                 "sha256": deterministic_range_sha256(off, 32768),
                 "elapsed_seconds": 1.25} for off in offsets
            ],
        })
        (cold / "snapshot").mkdir()
        (self.purge / "snapshot").mkdir()
        return cold

    def test_split_cold_proof_accepts_original_controller_failure(self):
        cold = self.build_split_cold_evidence()
        report = verify_purge_chain(self.gc, self.purge, cold)
        self.assertTrue(report["combined_acceptance_passed"])
        self.assertTrue(report["separate_cold_followup_verified"])
        self.assertIs(report["historical_purge_controller_passed"], False)

    def test_split_cold_rejects_other_source_volume(self):
        cold = self.build_split_cold_evidence()
        file = cold / "action.json"
        action = json.loads(file.read_bytes())
        action["original_volume_readonly"] = "other-volume"
        save(file, action)
        with self.assertRaisesRegex(PurgeEvidenceMismatch, "other volume"):
            verify_purge_chain(self.gc, self.purge, cold)

    def test_split_cold_rejects_wrong_range_digest(self):
        cold = self.build_split_cold_evidence()
        file = cold / "result.json"
        result = json.loads(file.read_bytes())
        result["range_proofs"][1]["sha256"] = "0" * 64
        save(file, result)
        with self.assertRaisesRegex(PurgeEvidenceMismatch, "range identity"):
            verify_purge_chain(self.gc, self.purge, cold)

    def test_split_cold_rejects_bad_original_purge_receipt(self):
        cold = self.build_split_cold_evidence()
        file = self.purge / "result.json"
        result = json.loads(file.read_bytes())
        result["same_terminal_receipt"] = False
        save(file, result)
        with self.assertRaisesRegex(PurgeEvidenceMismatch, "original failed"):
            verify_purge_chain(self.gc, self.purge, cold)

    def test_split_cold_rejects_pretend_success_without_cold_proof(self):
        self.build_split_cold_evidence()
        with self.assertRaisesRegex(PurgeEvidenceMismatch, "terminal controller"):
            verify_purge_chain(self.gc, self.purge)

    def test_split_cold_rejects_modified_final_identity(self):
        cold = self.build_split_cold_evidence()
        file = cold / "action.json"
        action = json.loads(file.read_bytes())
        action["protected_final"]["Identity"]["ID"] += 1
        save(file, action)
        with self.assertRaisesRegex(PurgeEvidenceMismatch, "other volume"):
            verify_purge_chain(self.gc, self.purge, cold)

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

    def build_multifile_evidence(self):
        files = [
            {"Final": {"Key": key, "Identity": {"ID": number + 2, "Size": size},
                       "SHA256": format(number + 1, "064x")}, "Sources": None}
            for number, (key, (size, _)) in enumerate(MULTIFILE_FINALS.items())
        ]
        finals = {f["Final"]["Key"]: f["Final"] for f in files}
        sources = [
            {"Key": f"chunkfs/v/block-{n}", "Identity": {"ID": n + 1000, "Size": 2 << 20},
             "SHA256": f"{n + 1:064x}"} for n in range(106)
        ]
        plan = dict(self.plan, SourceObjects=106, SourceBytes=222298112, FinalBytes=402653200,
                    Sources=sources, Contexts=[{"SourceObjects": 0, "Files": files}])
        original = {k: plan[k] for k in ("Scope", "SourceObjects", "SourceBytes", "FinalBytes")}
        original["Files"] = [dict(files[0], Sources=sources[:34]), dict(files[1], Sources=sources[34:])]
        canonical = self.gc / "original.json"
        save(canonical, original)
        gc_sha = hashlib.sha256(canonical.read_bytes()).hexdigest()
        plan_file = self.gc / "purge-plan.json"
        save(plan_file, plan)
        plan_sha = hashlib.sha256(plan_file.read_bytes()).hexdigest()
        prior = dict(Scope=plan["Scope"], Version=1, MaximumBytes=12000000000,
                     ReservedBytes=9300000000, AttemptedOps=5000)
        rotated = dict(prior, MaximumBytes=16000000000)
        prior_result = json.loads((self.gc / "result.json").read_bytes())
        save(self.gc / "result.json", dict(prior_result, trash_proofs=106,
             purge_plan_sha256=plan_sha, ledger=prior))
        save(self.gc / "action.json", dict(scope=plan["Scope"], volume="gc-volume",
             gc_plan_sha256=gc_sha, protected_finals=finals))
        save(self.gc / "pass-5-tx.json", dict(Plan=original, PlanSHA256=gc_sha,
             MaxSourcesPerPass=24, Phase="complete", Attempts={s["Key"]: "confirmed" for s in sources}))
        rotation = self.purge.parent / "rotation"
        save(rotation / "result.json", dict(passed=True, provider_calls=0, runtime="exited", oom=False,
             original_evidence_exact=True, old_volume="gc-volume", rotated_volume="rotated-volume",
             old_ledger=prior, new_ledger=rotated))
        action = json.loads((self.purge / "action.json").read_bytes())
        save(self.purge / "action.json", dict(action, original_volume_readonly="rotated-volume",
             prior_ledger=rotated, protected_finals=finals, max_permanent_posts=106,
             purge_plan_sha256=plan_sha, exact_targets=sources, expected_quota_delta_bytes=222298112))
        counts = [24, 48, 72, 96, 106]
        for number, count in enumerate(counts, 1):
            phase = "complete" if number == 5 else "paused"
            tx = dict(Version=1, Plan=plan, PlanSHA256=plan_sha,
                      ExecutionQueueSHA256="b" * 64, MaxSourcesPerPass=24, Phase=phase,
                      Attempts={s["Key"]: "confirmed" for s in sources[:count]},
                      QuotaBefore={"AvailableBytes": 45678}, QuotaAfter={"AvailableBytes": 222343790},
                      QuotaObserved=number == 5)
            save(self.purge / f"pass-{number}-tx.json", tx)
            (self.purge / f"pass-{number}.log").write_text(
                f"CHUNKFS_PURGE_LOCAL_COMMIT phase={phase} source_objects=106 confirmed_objects={count}\n",
                encoding="utf-8")
        save(self.purge / "snapshot" / "queue" / f"purge-tx-{plan_sha}.json", tx)
        ledger = dict(rotated, ReservedBytes=12500000000, AttemptedOps=6500)
        save(self.purge / "snapshot" / "state" / "transfer-budget.json", ledger)
        save(self.purge / "result.json", dict(passed=True, available_delta=222298112,
             cold_ranges=6, erofs=True, mount_absent=True, runtime="exited", oom=False,
             jwt_discarded=True, original_local_evidence_exact=True, same_terminal_receipt=True,
             snapshot_copied=True, helpers_terminal=True, ledger=ledger, range_proofs=[
                {"key": key, "offset": off, "bytes": 32768,
                 "sha256": deterministic_range_sha256(off, 32768, salt)}
                for key, (size, salt) in MULTIFILE_FINALS.items()
                for off in (0, size // 2, size - 32768)
             ]))
        return dict(original_plan=canonical, original_sha=gc_sha, rotation_dir=rotation)

    def test_multifile_five_passes_with_rotation_and_cold_ranges(self):
        args = self.build_multifile_evidence()
        report = verify_purge_chain(self.gc, self.purge, **args)
        self.assertEqual(report["pass_confirmations"], [24, 48, 72, 96, 106])
        self.assertEqual(report["released_quota_bytes"], 222298112)
        self.assertTrue(report["combined_acceptance_passed"])

    def test_multifile_refuses_changed_original_plan_seal(self):
        args = self.build_multifile_evidence()
        args["original_sha"] = "f" * 64
        with self.assertRaisesRegex(PurgeEvidenceMismatch, "plan seal"):
            verify_purge_chain(self.gc, self.purge, **args)

    def test_multifile_refuses_rotated_ledger_reset(self):
        args = self.build_multifile_evidence()
        file = args["rotation_dir"] / "result.json"
        result = json.loads(file.read_bytes())
        result["new_ledger"]["ReservedBytes"] = 0
        save(file, result)
        with self.assertRaisesRegex(PurgeEvidenceMismatch, "ledger differs"):
            verify_purge_chain(self.gc, self.purge, **args)

    def test_multifile_refuses_other_valid_target_in_early_pass(self):
        args = self.build_multifile_evidence()
        tx, file = self.transaction(1)
        del tx["Attempts"][tx["Plan"]["Sources"][0]["Key"]]
        tx["Attempts"][tx["Plan"]["Sources"][-1]["Key"]] = "confirmed"
        save(file, tx)
        with self.assertRaisesRegex(PurgeEvidenceMismatch, "target order"):
            verify_purge_chain(self.gc, self.purge, **args)

    def test_multifile_refuses_mismatched_second_final_range(self):
        args = self.build_multifile_evidence()
        file = self.purge / "result.json"
        result = json.loads(file.read_bytes())
        result["range_proofs"][4]["sha256"] = "a" * 64
        save(file, result)
        with self.assertRaisesRegex(PurgeEvidenceMismatch, "range content"):
            verify_purge_chain(self.gc, self.purge, **args)


if __name__ == "__main__":
    unittest.main()
