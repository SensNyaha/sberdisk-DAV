"""Offline two-job audit regressions at the retained 626 + 610 source scale."""
from copy import deepcopy
from pathlib import Path
from tempfile import TemporaryDirectory
import unittest

from audit_combined_purge_review import audit, go_json, sha


class CombinedPurgeReviewTest(unittest.TestCase):
    def setUp(self):
        tmp = TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.root = Path(tmp.name)
        self.scope = "/_go_sberdisk_rwtest_combined_example"
        self.path = self.root / "purge.json"
        binding = dict(Version=1, DryRun=True, MutationAuthorized=False,
                       RequiresFreshReview=True, Backend="sberdisk", Scope=self.scope,
                       State="/private/state", Queue="/private/queue", QueueID="a"*32)
        frames = dict(NamespaceSHA256="a"*64, QueueSHA256="b"*64,
                      Manifests={"1"*32: "c"*64, "2"*32: "d"*64})
        self.receipts, self.txs, targets, contexts = [], [], [], []
        next_id = 100
        for index, count in enumerate((626, 610), start=1):
            ident, volume = str(index)*32, str(index+2)*32
            final_key = f"files/{index}.bin"
            def obj(key, object_id, length):
                return dict(Key=key, PathDigest=sha((self.scope+"\0"+key).encode()),
                            SHA256=f"{object_id:064x}", Identity=dict(ID=object_id, Size=length))
            source = []
            for n in range(count):
                next_id += 1
                source.append(obj(f"chunkfs/{volume}/block-{n:012d}-gen-{n:020d}", next_id, 2<<20))
            size = 300<<20
            row = dict(File=f"{index}.bin", ID=ident, VolumeID=volume,
                       Final=obj(final_key, index, size), Sources=source)
            plan = dict(binding, InfoHash=f"{index:040x}", **frames, Files=[row],
                        SourceObjects=count, SourceBytes=count*(2<<20), FinalBytes=size,
                        PublicationProtocol=1, PublicationPrefix="files")
            plan_sha = sha(go_json(plan, indent=2))
            tx = dict(Version=1, PlanSHA256=plan_sha, ExecutionQueueSHA256="e"*64,
                      Phase="complete", Plan=plan, Attempts={s["Key"]: "confirmed" for s in source})
            self.txs.append(tx)
            receipt = self.root / f"gc-tx-{plan_sha}.json"
            raw = go_json(tx)
            receipt.write_bytes(raw)
            self.receipts.append((receipt, sha(raw), plan_sha))
            targets.extend(source)
            contexts.append(dict(plan, Files=[dict(row, Sources=None)], SourceBytes=0, SourceObjects=0,
                                 QueueSHA256="f"*64))
        self.purge = dict(binding, GCReceiptsSHA256=self.receipt_digest(), PurgeHistorySHA256=sha(b"null\n"),
                          Contexts=contexts, Sources=sorted(targets,key=lambda s:s["Key"]),
                          SourceObjects=1236, SourceBytes=1236*(2<<20), FinalBytes=600<<20,
                          Quota=dict(TotalBytes=10_000_000_000, UsedBytes=5_000_000_000,
                                     AvailableBytes=5_000_000_000))

    def receipt_digest(self):
        raws = [p.read_bytes()[:-1] for p, _, _ in sorted(self.receipts, key=lambda row:row[2])]
        return sha(b"["+b",".join(raws)+b"]\n")

    def verify(self, purge=None):
        raw = go_json(self.purge if purge is None else purge, indent=2)
        self.path.write_bytes(raw)
        return audit(self.path, sha(raw), self.scope, self.receipts)

    def test_exact_scale_and_receipt_order(self):
        self.receipts.reverse()
        report = self.verify()
        self.assertEqual(report["source_objects"], 1236)
        self.assertEqual(report["source_bytes"], 2592079872)
        self.assertFalse(report["mutation_authorized"])

    def test_wrong_id_same_count_and_size(self):
        changed = deepcopy(self.purge)
        changed["Sources"][0]["Identity"]["ID"] += 20000
        with self.assertRaisesRegex(ValueError, "exact GC union"):
            self.verify(changed)

    def test_duplicate_source_same_count(self):
        changed = deepcopy(self.purge)
        changed["Sources"][0] = changed["Sources"][1]
        with self.assertRaisesRegex(ValueError, "exact GC union"):
            self.verify(changed)

    def test_changed_final_and_mixed_frames(self):
        changed = deepcopy(self.purge)
        changed["Contexts"][0]["Files"][0]["Final"]["SHA256"] = "0"*64
        with self.assertRaisesRegex(ValueError, "protected final"):
            self.verify(changed)
        changed = deepcopy(self.purge)
        changed["Contexts"][1]["QueueSHA256"] = "0"*64
        with self.assertRaisesRegex(ValueError, "different snapshots"):
            self.verify(changed)

    def test_incomplete_gc_even_if_new_receipt_pinned(self):
        tx = deepcopy(self.txs[0])
        tx["Attempts"].pop(next(iter(tx["Attempts"])))
        path, _, plan = self.receipts[0]
        raw = go_json(tx)
        path.write_bytes(raw)
        self.receipts[0] = path, sha(raw), plan
        self.purge["GCReceiptsSHA256"] = self.receipt_digest()
        with self.assertRaisesRegex(ValueError, "incomplete GC receipt"):
            self.verify()

    def test_wrong_receipt_digest_or_history(self):
        for field in ("GCReceiptsSHA256", "PurgeHistorySHA256"):
            changed = dict(self.purge, **{field:"0"*64})
            with self.subTest(field=field), self.assertRaisesRegex(ValueError, "digest differs"):
                self.verify(changed)

    def test_quota_arithmetic_and_no_mutation_authority(self):
        changed = deepcopy(self.purge)
        changed["Quota"]["AvailableBytes"] -= 1
        with self.assertRaisesRegex(ValueError, "invalid quota"):
            self.verify(changed)
        with self.assertRaisesRegex(ValueError, "authority differs"):
            self.verify(dict(self.purge, MutationAuthorized=True))

    def test_refuses_python_numeric_aliases(self):
        changed = deepcopy(self.purge)
        changed["Sources"][0]["Identity"]["ID"] = float(changed["Sources"][0]["Identity"]["ID"])
        with self.assertRaisesRegex(ValueError, "exact GC union"):
            self.verify(changed)
        changed = deepcopy(self.purge)
        changed["Contexts"][0]["Files"][0]["Final"]["Identity"]["ID"] = True
        with self.assertRaisesRegex(ValueError, "protected final"):
            self.verify(changed)

    def test_tampered_receipt_pin(self):
        path, _, _ = self.receipts[0]
        path.write_bytes(path.read_bytes()+b" ")
        with self.assertRaisesRegex(ValueError, "evidence SHA differs"):
            self.verify()


if __name__ == "__main__":
    unittest.main()
