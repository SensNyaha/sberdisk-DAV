import unittest

from audit_native_one_owner_lifecycle import digest
from review_native_three_gib_failure import observe_quota, retained_sources


class RetainedThreeGiBReviewTest(unittest.TestCase):
    def setUp(self):
        self.scope = "/_go_sberdisk_rwtest_v150large_"+"1"*16
        self.block, volume = 4 << 20, "2"*32
        prefix = f"chunkfs/{volume}/"
        keys = [prefix + f"block-{i:012d}-gen-{i+5:020d}" for i in range(2)]
        hashes = ["3"*64, "4"*64]
        refs = [dict(Key=key, SHA256=checksum) for key, checksum in zip(keys, hashes, strict=True)]
        self.manifest = dict(VolumeID=volume, BlockBytes=self.block, Seq=5, Size=3 << 30,
                             Pending=dict(Block=1, **refs[1]), Final=None, Blocks={"0": refs[0]}, Retired=None)
        receipts = [dict(version=1, fileBytes=self.block, sourceSha256=checksum, createdAt="original",
                         fileId=i+11, pathDigest=digest(f"sberdisk-sandbox-upload-v1\0{self.scope}\0{self.scope}/{key}"))
                    for i, (key, checksum) in enumerate(zip(keys, hashes, strict=True))]
        self.existing = {receipts[0]["pathDigest"]: receipts[0]}
        self.recovered = receipts[1]
        self.marker = dict(version=4, pathDigest=self.recovered["pathDigest"], expectedSize=self.block,
                           sourceSha256=hashes[1], createdAt="original", multipartAcknowledged=True)
        self.rows = [dict(name=key.removeprefix(prefix), id=i+11, bytes=self.block) for i, key in enumerate(keys)]

    def sources(self):
        return retained_sources(self.scope, self.manifest, self.marker, self.existing, self.recovered)

    def test_recovered_receipt_must_bind_the_original_acknowledged_generation(self):
        self.assertEqual(self.sources(), self.rows)
        for field, value in (("createdAt", "other"), ("fileId", 11), ("sourceSha256", "0"*64)):
            with self.subTest(field=field):
                original = self.recovered[field]
                self.recovered[field] = value
                with self.assertRaises(ValueError):
                    self.sources()
                self.recovered[field] = original
        self.marker["multipartAcknowledged"] = False
        with self.assertRaisesRegex(ValueError, "acknowledgment binding"):
            self.sources()

    def test_quota_handoff_requires_exact_lists_and_unchanged_used_bytes(self):
        total, used, retained = 32_000_000_000, 1_000_000_000, 2 * self.block
        baseline = dict(TotalBytes=total, UsedBytes=used, AvailableBytes=total-used)
        quota = dict(TotalBytes=total, UsedBytes=used+retained, AvailableBytes=total-used-retained)
        plan = dict(sources=self.rows, baseline_quota=baseline, before_ledger={"AttemptedOps": 18},
                    reserve_metadata_ops=16)
        observed = dict(sources=self.rows, final_absent=True, mutations=0, plan_sha256="a"*64,
                        quota_before=quota, quota_after=quota.copy(), listing_pages=5, https_connections=7)
        self.assertEqual(observe_quota(plan, observed, "a"*64, {"AttemptedOps": 34}),
                         (total-used, retained, total-used-retained))
        for fields in (dict(final_absent=False), dict(sources=self.rows[1:]), dict(https_connections=17),
                       dict(quota_after=baseline), dict(quota_before=baseline, quota_after=baseline)):
            with self.subTest(fields=fields), self.assertRaises(ValueError):
                observe_quota(plan, dict(observed, **fields), "a"*64, {"AttemptedOps": 34})
        with self.assertRaisesRegex(ValueError, "reservation differs"):
            observe_quota(plan, observed, "a"*64, {"AttemptedOps": 18})
