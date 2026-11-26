"""Regression coverage for a two-job purge and independent cold proof."""

from itertools import accumulate
import json
from pathlib import Path
from tempfile import TemporaryDirectory
import unittest

from audit_purge_receipt_chain import (
    PurgeEvidenceMismatch, deterministic_range_sha256, expected_sdk_purge_records, read,
)
from audit_two_stock_purge import FINALS, PASSES, SOURCE_BYTES, sha, verify_two_stock_purge


def save(path, data):
    path.write_text(json.dumps(data), encoding="utf-8")
    return sha(path.read_bytes())


class TwoStockPurgeAuditTests(unittest.TestCase):
    def setUp(self):
        temp = TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        path = Path(temp.name)
        self.scope_file, self.plan_file = path / "scope.json", path / "plan.json"
        self.run, self.cold = path / "run", path / "cold"
        self.run.mkdir()
        self.cold.mkdir()
        journal = self.run / "journal"
        journal.mkdir()
        scope = "/_go_sberdisk_rwtest_two_stock_example"

        def object_ref(key, ident, length):
            return dict(Key=key, PathDigest=sha((scope + "\0" + key).encode()), SHA256=f"{ident:064x}",
                        Identity=dict(ID=ident, Size=length))

        volumes = ["1" * 32, "2" * 32]
        finals = [object_ref(key, i + 1, length) for i, (key, (length, _)) in enumerate(FINALS.items())]
        sources = [
            object_ref(f"chunkfs/{volumes[i // 65]}/block-{i:012d}-gen-{i:020d}", i + 3, 2 << 20)
            for i in range(130)
        ]
        frame = dict(NamespaceSHA256="a"*64, QueueSHA256="b"*64, Manifests={"a": "c"*64, "b": "d"*64})
        contexts = [dict(Scope=scope, InfoHash=f"{i:040x}", SourceObjects=0, **frame,
                         Files=[dict(Final=f, Sources=None, VolumeID=volumes[i])])
                    for i, f in enumerate(finals)]
        plan = dict(Version=1, Scope=scope, Backend="sberdisk", DryRun=True, RequiresFreshReview=True,
                    MutationAuthorized=False, SourceObjects=130, SourceBytes=SOURCE_BYTES, Contexts=contexts,
                    Sources=sources, FinalBytes=sum(f["Identity"]["Size"] for f in finals))
        digest = save(self.plan_file, plan)

        def ledger(payload, operations):
            return dict(Scope=scope, MaximumBytes=12000000000, ReservedBytes=payload, AttemptedOps=operations)

        before, after, final_ledger = ledger(100, 1), ledger(200, 2), ledger(300, 3)
        action = dict(scope=scope, plan_sha256=digest, max_purge_posts=130, max_purge_posts_per_pass=24,
                      expected_quota_delta=SOURCE_BYTES, max_soft_delete_posts=0, max_upload_posts=0,
                      no_retry_uncertain_post=True, protected_finals=finals, initial_ledger=before,
                      exact_purge_batches=[sources[i:i+24] for i in range(0, 130, 24)])
        self.scope_sha = save(self.scope_file, action)
        save(self.run / "action.json", dict(action, reviewed_scope_sha256=self.scope_sha, volume="purge-native"))
        q0 = dict(TotalBytes=1000000000, UsedBytes=900000000, AvailableBytes=100000000)
        q1 = dict(TotalBytes=q0["TotalBytes"], UsedBytes=q0["UsedBytes"]-SOURCE_BYTES,
                  AvailableBytes=q0["AvailableBytes"]+SOURCE_BYTES)
        checkpoints = []
        for number, count in enumerate(accumulate(PASSES), start=1):
            phase = "complete" if count == 130 else "paused"
            digest_tx = save(self.run / f"pass-{number}-tx.json",
                             dict(Version=1, Phase=phase, Plan=plan, PlanSHA256=digest, ExecutionQueueSHA256="e"*64,
                                  MaxSourcesPerPass=24, Attempts={s["Key"]: "confirmed" for s in sources[:count]},
                                  QuotaBefore=q0, QuotaAfter=q1, QuotaObserved=phase == "complete"))
            checkpoints.append(dict(number=number, phase=phase, confirmed=count, receipt_sha256=digest_tx))
            (self.run / f"pass-{number}.log").write_text(
                f"CHUNKFS_PURGE_LOCAL_COMMIT phase={phase} source_objects=130 confirmed_objects={count}\n",
                encoding="utf-8")
        for filename, record in expected_sdk_purge_records(scope, sources).items():
            save(journal / filename, record)
        marker = ("CHUNKFS_PURGE_LOCAL_COMMIT phase=complete source_objects=130 confirmed_objects=130 "
                  "complete=true quota_observed=true observed_available_delta=272629760\n")
        (self.run / "completed-get-only.log").write_text(marker, encoding="utf-8")
        (self.cold / "recover.log").write_text(marker, encoding="utf-8")
        terminal = dict(passed=True, runtime="exited", oom=False, jwt_discarded=True)
        save(self.run / "result.json", dict(terminal, exact_purged_objects=130, exact_sdk_records=260,
                                           available_delta_bytes=SOURCE_BYTES, completed_get_only=True,
                                           receipt_sha256=digest_tx, completed_passes=checkpoints, ledger=after))
        save(self.run / "ledger.json", after)
        save(self.cold / "action.json", dict(scope=scope, volume="cold-native", original_volume_readonly="purge-native",
                                            plan_sha256=digest, terminal_receipt_sha256=digest_tx, protected_finals=finals,
                                            maximum_provider_posts=0, old_ledger=after))
        ranges = [
            dict(key=key, offset=offset, bytes=32768, sha256=deterministic_range_sha256(offset, 32768, salt))
            for key, (length, salt) in FINALS.items() for offset in (0, length // 2, length - 32768)
        ]
        save(self.cold / "result.json", dict(terminal, provider_mutations=0, exact_absent_sources=130, original_finals=2,
                                            erofs_files=2, same_terminal_receipt=True, mount_absent=True,
                                            cold_ranges=ranges, ledger=final_ledger))
        save(self.cold / "ledger.json", final_ledger)

    def verify(self):
        return verify_two_stock_purge(self.scope_file, self.scope_sha, self.plan_file, self.run, self.cold)

    def test_two_jobs_with_exact_quota_and_salted_cold_ranges(self):
        self.assertEqual(self.verify()["released_bytes"], SOURCE_BYTES)

    def test_wrong_prefix_rejected_at_same_count(self):
        path = self.run / "pass-1-tx.json"
        receipt = read(path)
        key = next(iter(receipt["Attempts"]))
        del receipt["Attempts"][key]
        receipt["Attempts"][receipt["Plan"]["Sources"][25]["Key"]] = "confirmed"
        new_sha = save(path, receipt)
        result_path = self.run / "result.json"
        result = read(result_path)
        result["completed_passes"][0]["receipt_sha256"] = new_sha
        save(result_path, result)
        with self.assertRaisesRegex(PurgeEvidenceMismatch, "ordered purge checkpoint"):
            self.verify()

    def test_available_delta_alone_is_insufficient(self):
        path = self.run / "pass-6-tx.json"
        receipt = read(path)
        receipt["QuotaAfter"]["UsedBytes"] += 1
        new_sha = save(path, receipt)
        result_path = self.run / "result.json"
        result = read(result_path)
        result["completed_passes"][-1]["receipt_sha256"] = new_sha
        save(result_path, result)
        with self.assertRaisesRegex(PurgeEvidenceMismatch, "quota delta"):
            self.verify()

    def test_cold_read_detects_wrong_salt(self):
        path = self.cold / "result.json"
        result = read(path)
        result["cold_ranges"][3]["sha256"] = deterministic_range_sha256(0, 32768)
        save(path, result)
        with self.assertRaisesRegex(PurgeEvidenceMismatch, "cold range content"):
            self.verify()


if __name__ == "__main__":
    unittest.main()
