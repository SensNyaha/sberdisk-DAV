"""Fail-closed synthetic proof checks for three-pass permanent purge."""

import hashlib
import json
from pathlib import Path
import shutil
from tempfile import TemporaryDirectory
import unittest

from audit_512_gc_plan import BLOCK, FINAL_BYTES, OBJECTS, SOURCE_BYTES
from audit_purge_receipt_chain import (LARGE_512_FINALS, MULTIFILE_FINALS, PurgeEvidenceMismatch,
                                       deterministic_range_sha256, expected_sdk_purge_records,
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

    def build_512_evidence(self):
        scope = "/_go_sberdisk_rwtest_v145large_0123456789abcdef"
        vol, file_id = "a" * 32, "b" * 32
        key, = LARGE_512_FINALS

        def obj(name, ident, size):
            return dict(Key=name, Identity=dict(ID=ident, Size=size), SHA256=f"{ident:064x}",
                        PathDigest=hashlib.sha256((scope + "\0" + name).encode()).hexdigest())

        final = obj(key, 9, FINAL_BYTES)
        sources = [obj(f"chunkfs/{vol}/block-{i:012d}-gen-{i:020d}", 1000 + i, BLOCK)
                   for i in range(OBJECTS)]
        file = dict(ID=file_id, VolumeID=vol, Final=final, Sources=sources)
        original = dict(self.plan, Scope=scope, SourceObjects=OBJECTS, SourceBytes=SOURCE_BYTES,
                        FinalBytes=FINAL_BYTES)
        del original["Contexts"], original["Sources"]
        original["Files"] = [file]
        canonical = self.gc / "canonical.json"
        save(canonical, original)
        gc_sha = hashlib.sha256(canonical.read_bytes()).hexdigest()
        plan = dict(self.plan, Scope=scope, SourceObjects=OBJECTS, SourceBytes=SOURCE_BYTES,
                    FinalBytes=FINAL_BYTES, Sources=sources,
                    Contexts=[dict(SourceObjects=0, Files=[dict(file, Sources=None)])])
        plan_file = self.gc / "purge-plan.json"
        save(plan_file, plan)
        plan_sha = hashlib.sha256(plan_file.read_bytes()).hexdigest()
        start = dict(Scope=scope, MaximumBytes=24000000000, ReservedBytes=4716198066,
                     AttemptedOps=2316, Version=1)
        ledger = dict(start, ReservedBytes=15200000000, AttemptedOps=5000)
        gc_result = dict(passed=True, runtime="exited", oom=False, jwt_discarded=True,
                         helpers_terminal=True, snapshot_copied=True, original_evidence_retained=True,
                         ledger=ledger, trash_proofs=OBJECTS, final_only_verified=True, purge_plan_sha256=plan_sha)
        save(self.gc / "action.json", dict(scope=scope, volume="gc-volume", protected_final=final,
             gc_plan_sha256=gc_sha, per_pass_limits=[24]*7+[4], max_sources_per_pass=24,
             max_soft_delete_posts=OBJECTS, max_upload_posts=0, max_purge_posts=0,
             no_replay_after_unknown=True, exact_soft_delete_targets=sources, initial_transfer_budget=start))
        action = json.loads((self.purge / "action.json").read_bytes())
        save(self.purge / "action.json", dict(action, scope=scope, original_volume_readonly="gc-volume",
             prior_ledger=ledger, protected_final=final, max_permanent_posts=OBJECTS,
             purge_plan_sha256=plan_sha, exact_targets=sources, expected_quota_delta_bytes=SOURCE_BYTES))
        gc_snapshot, purge_snapshot = self.gc / "snapshot", self.purge / "snapshot"
        for n, count in enumerate([24, 48, 72, 96, 120, 144, 168, OBJECTS], 1):
            phase = "complete" if n == 8 else "paused"
            attempts = dict.fromkeys((s["Key"] for s in sources[:count]), "confirmed")
            gc_result[f"pass_{n}"] = dict(phase=phase, confirmed_total=count)
            gc_tx = dict(Version=1, Plan=original, PlanSHA256=gc_sha, Phase=phase, MaxSourcesPerPass=24, Attempts=attempts)
            save(self.gc / f"pass-{n}-tx.json", gc_tx)
            tx = dict(Version=1, Plan=plan, PlanSHA256=plan_sha, ExecutionQueueSHA256="d"*64,
                      Phase=phase, MaxSourcesPerPass=24, Attempts=attempts, QuotaObserved=n == 8,
                      QuotaBefore={"AvailableBytes": 9000}, QuotaAfter={"AvailableBytes": 9000 + SOURCE_BYTES})
            save(self.purge / f"pass-{n}-tx.json", tx)
            (self.purge / f"pass-{n}.log").write_text(
                f"CHUNKFS_PURGE_LOCAL_COMMIT phase={phase} source_objects={OBJECTS} confirmed_objects={count}\n",
                encoding="utf-8")
        save(gc_snapshot / "queue" / f"gc-tx-{gc_sha}.json", gc_tx)
        save(gc_snapshot / "post-gc-review" / "trash.json", plan)
        save(gc_snapshot / "state" / "transfer-budget.json", ledger)
        manifest = gc_snapshot / "state" / "volumes" / file_id / "manifest.json"
        save(manifest, dict(VolumeID=vol, Blocks={}, Retired=[], Records=[], Pending=None,
             Final=dict(Verified=True, GCDone=True, Pruning=True, Key=key, Size=FINAL_BYTES, SHA256=final["SHA256"])))
        save(self.gc / "result.json", gc_result)
        save(purge_snapshot / "queue" / f"purge-tx-{plan_sha}.json", tx)
        after = dict(ledger, ReservedBytes=20700000000, AttemptedOps=7200)
        save(purge_snapshot / "state" / "transfer-budget.json", after)
        for name, record in expected_sdk_purge_records(scope, sources).items():
            save(purge_snapshot / "journal" / name, record)
        save(self.purge / "result.json", dict(passed=True, available_delta=SOURCE_BYTES,
             cold_ranges=3, erofs=True, mount_absent=True, runtime="exited", oom=False, jwt_discarded=True,
             original_local_evidence_exact=True, same_terminal_receipt=True, snapshot_copied=True,
             helpers_terminal=True, ledger=after, range_proofs=[
                 dict(key=key, offset=off, bytes=32768, sha256=deterministic_range_sha256(off, 32768))
                 for off in (0, FINAL_BYTES // 2, FINAL_BYTES - 32768)
             ]))
        return dict(original_plan=canonical, original_sha=gc_sha, large_512=True), manifest

    def test_512_exact_eight_passes_with_final_and_quota(self):
        args, _ = self.build_512_evidence()
        report = verify_purge_chain(self.gc, self.purge, **args)
        self.assertEqual(report["pass_confirmations"], [24, 48, 72, 96, 120, 144, 168, 172])
        self.assertEqual(report["released_quota_bytes"], SOURCE_BYTES)
        self.assertTrue(report["combined_acceptance_passed"])
        self.assertEqual(report["exact_native_sdk_purge_records"], 2 * OBJECTS)

    def test_512_stopped_controller_and_separate_get_only_cold_acceptance(self):
        args, _ = self.build_512_evidence()
        stopped, cold = self.purge / "snapshot", self.purge.parent / "cold512"
        result_path = self.purge / "result.json"
        result = json.loads(result_path.read_bytes())
        result_path.unlink()
        shutil.copytree(stopped, cold / "snapshot")
        action_path = self.purge / "action.json"
        binding = json.loads(action_path.read_bytes())
        binding.update(container="original-actor", volume="stopped-volume")
        save(action_path, binding)
        before = result["ledger"]
        digest = hashlib.sha256((self.purge / "pass-8-tx.json").read_bytes()).hexdigest()
        stop = dict(container=binding["container"], volume=binding["volume"], phase="post-purge-pre-cold",
                    exit=255, oom=False, no_controller_result=True, terminal_receipt_sha256=digest, prior_ledger=before)
        save(self.purge / "stop.json", stop)
        save(cold / "action.json", dict(original_volume_readonly=binding["volume"], volume="new-cold-volume",
             scope=binding["scope"], purge_plan_sha256=binding["purge_plan_sha256"],
             protected_final=binding["protected_final"], owner_sha256="c" * 64, read_only=True,
             provider_mutations_allowed=0, read_offsets=[0, FINAL_BYTES//2, FINAL_BYTES-32768],
             terminal_receipt_sha256=digest, prior_ledger=before))
        (cold / "completed.log").write_text(
            "CHUNKFS_PURGE_LOCAL_COMMIT phase=complete source_objects=172 confirmed_objects=172 "
            "complete=true quota_observed=true observed_available_delta=360710144\n", encoding="utf-8")
        current = dict(before, ReservedBytes=before["ReservedBytes"]+FINAL_BYTES+3*32768,
                       AttemptedOps=before["AttemptedOps"]+200)
        save(cold / "snapshot/state/transfer-budget.json", current)
        save(cold / "result.json", dict(result, ledger=current, completed_get_only=True, provider_mutations_allowed=0))
        report = verify_purge_chain(self.gc, self.purge, cold, **args)
        self.assertTrue(report["combined_acceptance_passed"])
        self.assertTrue(report["separate_cold_followup_verified"])
        self.assertIsNone(report["historical_purge_controller_passed"])
        self.assertEqual(report["exact_native_sdk_purge_records"], 344)
        save(self.purge / "stop.json", dict(stop, no_controller_result=False))
        with self.assertRaisesRegex(PurgeEvidenceMismatch, "stopped purge runtime"):
            verify_purge_chain(self.gc, self.purge, cold, **args)
        save(self.purge / "stop.json", stop)
        ledger_path = cold / "snapshot/state/transfer-budget.json"
        save(ledger_path, before)
        with self.assertRaisesRegex(PurgeEvidenceMismatch, "cold ledger differs"):
            verify_purge_chain(self.gc, self.purge, cold, **args)
        save(ledger_path, current)
        save(cold / "snapshot/local-extra.json", {})
        with self.assertRaisesRegex(PurgeEvidenceMismatch, "non-budget purge evidence"):
            verify_purge_chain(self.gc, self.purge, cold, **args)

    def test_512_rejects_missing_broken_or_extra_sdk_purge_proof(self):
        args, _ = self.build_512_evidence()
        journal = self.purge / "snapshot" / "journal"
        proof = next(journal.glob("*.trash-purge-absent"))
        original = proof.read_bytes()
        wrong = json.loads(original)
        wrong["FileID"] += 1
        save(proof, wrong)
        with self.assertRaisesRegex(PurgeEvidenceMismatch, "SDK purge record identity"):
            verify_purge_chain(self.gc, self.purge, **args)
        proof.unlink()
        with self.assertRaisesRegex(PurgeEvidenceMismatch, "SDK purge journal entry set"):
            verify_purge_chain(self.gc, self.purge, **args)
        proof.write_bytes(original)
        foreign = journal / f'{"0" * 64}.trash-purge-attempted'
        foreign.write_bytes(original)
        with self.assertRaisesRegex(PurgeEvidenceMismatch, "SDK purge journal entry set"):
            verify_purge_chain(self.gc, self.purge, **args)
        foreign.unlink()
        (journal / f'{"0" * 64}.pending').write_bytes(original)
        with self.assertRaisesRegex(PurgeEvidenceMismatch, "unresolved SDK intent"):
            verify_purge_chain(self.gc, self.purge, **args)

    def build_interrupted_512_evidence(self):
        args, _ = self.build_512_evidence()
        stopped = self.gc / "stopped"
        review = self.gc / "get-review"
        action_path, result_path = self.gc / "action.json", self.gc / "result.json"
        action, result = (json.loads(path.read_bytes()) for path in (action_path, result_path))
        sources = action["exact_soft_delete_targets"]
        old_budget = dict(action["initial_transfer_budget"], ReservedBytes=8801449977, AttemptedOps=4271)
        minimum_payload = FINAL_BYTES + 124 * BLOCK
        checked = dict(old_budget, ReservedBytes=old_budget["ReservedBytes"] + minimum_payload, AttemptedOps=4712)
        save(stopped / "action.json", dict(action, volume="stopped-volume"))
        history = dict(passed=False, phase="soft-delete-pass-3", runtime="exited", snapshot_copied=True,
                       jwt_discarded=True, oom=False)
        queue = f"queue/gc-tx-{args['original_sha']}.json"
        for i in range(1, 9):
            path = self.gc / f"pass-{i}-tx.json"
            checkpoint = dict(json.loads(path.read_bytes()), ExecutionQueueSHA256="e" * 64)
            if i <= 2:
                history[f"pass_{i}"] = result.pop(f"pass_{i}")
                save(stopped / path.name, checkpoint)
                path.unlink()
            else:
                save(path, checkpoint)
        paused = json.loads((stopped / "pass-2-tx.json").read_bytes())
        save(stopped / "snapshot" / queue, paused)
        save(stopped / "snapshot/state/transfer-budget.json", old_budget)
        save(self.gc / "paused-tx.json", paused)
        save(self.gc / "snapshot" / queue, checkpoint)
        save(stopped / "result.json", history)
        save(review / "action.json", dict(scope=action["scope"], plan_sha256=args["original_sha"],
             original_volume_readonly="stopped-volume", volume="review-volume", max_cloud_posts=0,
             normal_tls=True, original_ledger=old_budget, minimum_payload=minimum_payload))
        save(review / "result.json", dict(passed=True, cli_exit=0, cloud_posts=0, verified_final_objects=1,
             verified_active_sources=124, verified_trash_sources=48, helpers_terminal=True,
             non_budget_bytes_exact=True, original_ledger_exact=True, runtime="exited", oom=False,
             jwt_discarded=True, ledger=checked, added_payload=minimum_payload))
        (review / "review.log").write_text(
            "CHUNKFS_GC_INTERRUPTED_GET_ONLY_PASS phase=paused finals=1 active_sources=124 trashed_sources=48 "
            "active_source_bytes=260046848 trash_source_bytes=100663296 cloud_mutations=0 resume_authorized=false\n",
            encoding="utf-8")
        remaining = sources[48:]
        save(action_path, dict(action, original_failed_volume="stopped-volume", prior_snapshot_read_only="review-volume",
             original_paused_tx_sha256=hashlib.sha256((self.gc / "paused-tx.json").read_bytes()).hexdigest(),
             latest_get_proof_sha256=hashlib.sha256((review / "result.json").read_bytes()).hexdigest(),
             already_confirmed=48, per_pass_limits=[24]*5+[4], max_soft_delete_posts=124,
             exact_soft_delete_targets=remaining, expected_delete_keys_per_pass=[
                 [obj["Key"] for obj in remaining[i:i+24]] for i in range(0, len(remaining), 24)
             ], initial_transfer_budget=checked, normal_tls=True))
        save(result_path, dict(result, original_actor_passed=False, historical_confirmed=48))
        return dict(args, stopped_gc_dir=stopped, gc_review_dir=review)

    def test_512_checks_history_and_resumed_passes_without_reclassifying_failure(self):
        args = self.build_interrupted_512_evidence()
        report = verify_purge_chain(self.gc, self.purge, **args)
        self.assertTrue(report["combined_acceptance_passed"])
        self.assertIs(json.loads((args["stopped_gc_dir"] / "result.json").read_bytes())["passed"], False)

    def test_512_resume_rejects_resubmitting_previously_confirmed_object(self):
        args = self.build_interrupted_512_evidence()
        path = self.gc / "action.json"
        action = json.loads(path.read_bytes())
        history = json.loads((args["stopped_gc_dir"] / "action.json").read_bytes())
        action["exact_soft_delete_targets"][0] = history["exact_soft_delete_targets"][0]
        save(path, action)
        with self.assertRaisesRegex(PurgeEvidenceMismatch, "untouched target set"):
            verify_purge_chain(self.gc, self.purge, **args)

    def test_512_resume_rejects_changed_queue_seal_and_incomplete_proof(self):
        args = self.build_interrupted_512_evidence()
        path = self.gc / "pass-3-tx.json"
        checkpoint = json.loads(path.read_bytes())
        save(path, dict(checkpoint, ExecutionQueueSHA256="1" * 64))
        with self.assertRaisesRegex(PurgeEvidenceMismatch, "GC pass receipt"):
            verify_purge_chain(self.gc, self.purge, **args)
        save(path, checkpoint)
        (args["gc_review_dir"] / "review.log").write_text("missing provider proof", encoding="utf-8")
        with self.assertRaisesRegex(PurgeEvidenceMismatch, "GET-only proof"):
            verify_purge_chain(self.gc, self.purge, **args)

    def build_512_repeated_daemon_stop_evidence(self):
        args = self.build_interrupted_512_evidence()
        action_path = self.gc / "action.json"
        result_path = self.gc / "result.json"
        action = json.loads(action_path.read_bytes())
        sha = args["original_sha"]
        first, second = self.gc / "daemon-first", self.gc / "daemon-second"
        first.mkdir()
        second.mkdir()
        save(first / "action.json", dict(action, container="daemon-first", volume="daemon-first-data"))
        (self.gc / "paused-tx.json").replace(first / "paused-tx.json")
        (self.gc / "pass-3-tx.json").replace(first / "pass-3-tx.json")
        raw = (first / "pass-3-tx.json").read_bytes()
        receipt_sha = hashlib.sha256(raw).hexdigest()
        (first / "pass-3.log").write_text(
            f"CHUNKFS_GC_EXECUTION_LOCAL_COMMIT action=resume-completion-gc phase=paused "
            f"source_objects=172 confirmed_objects=72 complete=false approval_sha256={sha}\n",
            encoding="utf-8")
        (second / "paused-tx.json").write_bytes(raw)
        (self.gc / "paused-tx.json").write_bytes(raw)
        sources = action["exact_soft_delete_targets"][24:]
        keys = [source["Key"] for source in sources]
        next_step = dict(already_confirmed=72, per_pass_limits=[24]*4+[4],
                         max_soft_delete_posts=100, exact_soft_delete_targets=sources,
                         expected_delete_keys_per_pass=[keys[i:i+24] for i in range(0, len(keys), 24)],
                         original_paused_tx_sha256=receipt_sha)
        minimum = FINAL_BYTES + 100*BLOCK
        prior = action["initial_transfer_budget"]
        stops = []
        for actor, next_actor, added in ((first, second, 1_600_000_000), (second, self.gc, 460_000_000)):
            review = actor / "get-review"
            ledger = dict(prior, ReservedBytes=prior["ReservedBytes"] + added, AttemptedOps=prior["AttemptedOps"]+300)
            snap = actor / "stopped-snapshot"
            save(snap / "state" / "transfer-budget.json", ledger)
            save(snap / "queue" / "gc-active.json", {"Version": 1, "PlanSHA256": sha})
            (snap / "queue" / f"gc-tx-{sha}.json").write_bytes(raw)
            (snap / "sdk-pending.sha256").write_bytes(b"")
            save(actor / "stop.json", dict(container=actor.name, volume=actor.name+"-data",
                 completed_passes=3, interrupted_pass=4, runtime="exited", exit_code=255, oom=False,
                 sdk_pending=0, local_audit_only=True, tx_sha256=receipt_sha, ledger=ledger))
            prior = dict(ledger, ReservedBytes=ledger["ReservedBytes"]+minimum,
                         AttemptedOps=ledger["AttemptedOps"]+320)
            save(review / "action.json", dict(scope=action["scope"], plan_sha256=sha,
                 original_volume_readonly=actor.name+"-data", volume=actor.name+"-review",
                 max_cloud_posts=0, normal_tls=True, original_ledger=ledger, minimum_payload=minimum))
            save(review / "result.json", dict(passed=True, cli_exit=0, cloud_posts=0, verified_final_objects=1,
                 verified_active_sources=100, verified_trash_sources=72, helpers_terminal=True, non_budget_bytes_exact=True,
                 original_ledger_exact=True, runtime="exited", oom=False, jwt_discarded=True, ledger=prior,
                 added_payload=minimum))
            (review / "review.log").write_text(
                "CHUNKFS_GC_INTERRUPTED_GET_ONLY_PASS phase=paused finals=1 active_sources=100 trashed_sources=72 "
                "active_source_bytes=209715200 trash_source_bytes=150994944 cloud_mutations=0 resume_authorized=false\n",
                encoding="utf-8")
            next_action = dict(action, **next_step)
            next_action.update(container=next_actor.name, original_failed_volume=actor.name+"-data",
                 prior_snapshot_read_only=actor.name+"-review", initial_transfer_budget=prior,
                 latest_get_proof_sha256=hashlib.sha256((review / "result.json").read_bytes()).hexdigest())
            if next_actor != self.gc:
                next_action["volume"] = next_actor.name+"-data"
            save(next_actor / "action.json", next_action)
            stops.append((actor, review))
        result = json.loads(result_path.read_bytes())
        del result["pass_3"]
        result["ledger"]["AttemptedOps"] = prior["AttemptedOps"] + 200
        save(self.gc / "snapshot" / "state" / "transfer-budget.json", result["ledger"])
        purge_action = json.loads((self.purge / "action.json").read_bytes())
        save(self.purge / "action.json", dict(purge_action, prior_ledger=result["ledger"]))
        save(result_path, dict(result, historical_confirmed=72))
        return dict(args, daemon_stops=stops)

    def test_512_repeated_daemon_stop_keeps_entire_receipt_chain(self):
        args = self.build_512_repeated_daemon_stop_evidence()
        report = verify_purge_chain(self.gc, self.purge, **args)
        self.assertTrue(report["combined_acceptance_passed"])

    def test_512_repeated_daemon_stop_cannot_skip_charged_reads(self):
        args = self.build_512_repeated_daemon_stop_evidence()
        with self.assertRaisesRegex(PurgeEvidenceMismatch, "resume uses different GET-only review"):
            verify_purge_chain(self.gc, self.purge, **dict(args, daemon_stops=args["daemon_stops"][:1]))

    def test_512_repeated_daemon_stop_rejects_unknown_intent(self):
        args = self.build_512_repeated_daemon_stop_evidence()
        actor = args["daemon_stops"][1][0]
        stop_path = actor / "stop.json"
        stop = json.loads(stop_path.read_bytes())
        save(stop_path, dict(stop, sdk_pending=1))
        with self.assertRaisesRegex(PurgeEvidenceMismatch, "daemon-stop evidence differs"):
            verify_purge_chain(self.gc, self.purge, **args)

    def test_512_intervening_read_only_hops_preserve_ledger_and_receipt(self):
        args = self.build_512_repeated_daemon_stop_evidence()
        actor, review = args["daemon_stops"][-1]
        good_action = json.loads((review / "action.json").read_bytes())
        good_result = json.loads((review / "result.json").read_bytes())
        gc_action = json.loads((self.gc / "action.json").read_bytes())
        donor, prior = good_action["original_volume_readonly"], good_action["original_ledger"]
        snapshot = actor / "stopped-snapshot"
        tx = f"gc-tx-{args['original_sha']}.json"
        for i, delta in enumerate((200 << 20, 24 << 20), 1):
            hop = review / "prior-reads" / f"{i:03d}"
            volume = f"read-hop-{i}"
            save(hop / "action.json", dict(good_action, volume=volume, original_volume_readonly=donor,
                                          original_ledger=prior, gc_plan_sha256=args["original_sha"]))
            charged = dict(prior, ReservedBytes=prior["ReservedBytes"]+delta, AttemptedOps=prior["AttemptedOps"]+5)
            save(hop / "result.json", dict(runtime="exited", oom=False, non_budget_bytes_exact=True,
                                          cloud_posts=0, ledger=charged))
            save(hop / "state" / "transfer-budget.json", charged)
            (hop / "queue").mkdir()
            for entry in (tx, "gc-active.json"):
                (hop / "queue" / entry).write_bytes((snapshot / "queue" / entry).read_bytes())
            (hop / "sdk-pending.sha256").write_bytes(b"")
            donor, prior = volume, charged
        checked = dict(prior, ReservedBytes=prior["ReservedBytes"] + good_result["added_payload"],
                       AttemptedOps=prior["AttemptedOps"]+320)
        save(review / "action.json", dict(good_action, original_volume_readonly=donor, original_ledger=prior))
        save(review / "result.json", dict(good_result, ledger=checked))
        save(self.gc / "action.json", dict(gc_action, initial_transfer_budget=checked,
             latest_get_proof_sha256=hashlib.sha256((review / "result.json").read_bytes()).hexdigest()))
        self.assertTrue(verify_purge_chain(self.gc, self.purge, **args)["combined_acceptance_passed"])
        (hop / "sdk-pending.sha256").write_bytes(b"unresolved")
        with self.assertRaisesRegex(PurgeEvidenceMismatch, "read-only hop changed the paused receipt"):
            verify_purge_chain(self.gc, self.purge, **args)

    def test_512_refuses_displaced_source_in_gc_pass(self):
        args, _ = self.build_512_evidence()
        path = self.gc / "pass-7-tx.json"
        tx = json.loads(path.read_bytes())
        sources = tx["Plan"]["Files"][0]["Sources"]
        del tx["Attempts"][sources[0]["Key"]]
        tx["Attempts"][sources[-1]["Key"]] = "confirmed"
        save(path, tx)
        with self.assertRaisesRegex(PurgeEvidenceMismatch, "GC pass receipt"):
            verify_purge_chain(self.gc, self.purge, **args)

    def test_512_refuses_retained_live_source_reference(self):
        args, manifest = self.build_512_evidence()
        state = json.loads(manifest.read_bytes())
        state["Blocks"]["0"] = {"Key": "retained"}
        save(manifest, state)
        with self.assertRaisesRegex(PurgeEvidenceMismatch, "final-only"):
            verify_purge_chain(self.gc, self.purge, **args)

    def test_512_refuses_reset_ledger(self):
        args, _ = self.build_512_evidence()
        path = self.purge / "action.json"
        action = json.loads(path.read_bytes())
        action["prior_ledger"]["ReservedBytes"] = 0
        save(path, action)
        with self.assertRaisesRegex(PurgeEvidenceMismatch, "ledger differs"):
            verify_purge_chain(self.gc, self.purge, **args)

    def test_512_receipts_alone_do_not_accept_the_cold_final(self):
        args, _ = self.build_512_evidence()
        (self.purge / "result.json").unlink()
        report = verify_purge_chain(self.gc, self.purge, **args)
        self.assertFalse(report["combined_acceptance_passed"])


if __name__ == "__main__":
    unittest.main()
