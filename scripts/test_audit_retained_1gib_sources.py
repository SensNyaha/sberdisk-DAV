import json
import unittest

from audit_retained_1gib_sources import (BLOCK_BYTES, BLOCKS, FILE_BYTES, FINAL_KEY, LEDGER,
                                       path_digest, sha, verify_checkpoint)


def encode(value):
    return json.dumps(value, separators=(",", ":")).encode()


class RetainedSourceAuditTests(unittest.TestCase):
    def setUp(self):
        self.scope = "/_go_sberdisk_rwtest_v147large_0123456789abcdef"
        volume_id = "a" * 32
        digest = "b" * 64
        refs = {str(n): {"Key": f"chunkfs/{volume_id}/fixture-{n}", "SHA256": digest} for n in range(BLOCKS)}
        manifest = encode(dict(VolumeID=volume_id, Size=FILE_BYTES, BlockBytes=BLOCK_BYTES, Blocks=refs,
                               PublicationKey=FINAL_KEY, Final=dict(Verified=False, Key=FINAL_KEY,
                                                                    SHA256=digest, Size=FILE_BYTES)))
        pending_digest = path_digest(self.scope, FINAL_KEY)
        owner = encode(dict(VolumeID=volume_id, Key=FINAL_KEY, Size=FILE_BYTES, SHA256=digest))
        pending = encode(dict(version=3, pathDigest=pending_digest, expectedSize=FILE_BYTES,
                              ownerSha256=sha(b"chunkfs-publication-owner-v1\0" + owner)))
        ledger = dict(Version=1, Scope=self.scope, MaximumBytes=24_000_000_000,
                      ReservedBytes=BLOCK_BYTES, AttemptedOps=1)
        self.original = {LEDGER: encode(ledger), f"state/volumes/{volume_id}/manifest.json": manifest,
                         f'queue/{"d" * 40}.job': encode(dict(State="blocked", Entries=[dict(Size=FILE_BYTES, SHA256=digest)])),
                         f"journal/{pending_digest}.pending": pending}
        self.proofs = {}
        for index in (0, 1, 3):
            file_id = index + 20
            ref = refs[str(index)]
            binding = path_digest(self.scope, ref["Key"])
            self.original[f"journal/{binding}-{file_id}.upload-owned"] = encode(dict(
                version=1, pathDigest=binding, fileId=file_id, fileBytes=BLOCK_BYTES, sourceSha256=digest))
            proof = dict(index=index, first_piece=index * 16, piece_count=16, block_key=ref["Key"],
                         block_sha256=digest, manifest_sha256=sha(manifest + b"\n"),
                         provider={"ID": file_id, "Size": BLOCK_BYTES}, logical_bytes=BLOCK_BYTES, cloud_posts=0)
            if index != 0:
                proof["logical_sha256"] = digest
            self.proofs[f"block-{index:03d}.json"] = encode(proof)
        self.current = dict(self.original)
        self.current[LEDGER] = encode(dict(ledger, ReservedBytes=4 * BLOCK_BYTES, AttemptedOps=5))
        self.action = dict(scope=self.scope, normal_tls=True, max_cloud_posts=0,
                           marker_sha256=sha(pending), carried_block_receipts=1,
                           carried_ledger=dict(ledger, ReservedBytes=2 * BLOCK_BYTES, AttemptedOps=2),
                           exact_new_blocks=list(range(1, BLOCKS)), max_file_gets=510, max_payload_bytes=510 * BLOCK_BYTES)
        self.prefix = [sha(self.proofs["block-000.json"])]

    def audit(self):
        return verify_checkpoint(self.original, self.current, self.proofs, self.action, self.prefix)

    def test_accepts_sparse_proof_after_interruption(self):
        report = self.audit()
        self.assertTrue(report["local_checkpoint_consistent"])
        self.assertEqual((report["receipts"], report["pieces"], report["logical_bytes"]), (3, 48, 3 * BLOCK_BYTES))
        self.assertEqual(report["provider_calls_by_auditor"], 0)

    def test_refuses_changed_carried_receipt_even_when_json_is_equivalent(self):
        self.proofs["block-000.json"] += b"\n"
        with self.assertRaisesRegex(ValueError, "carried source proof bytes"):
            self.audit()

    def test_refuses_changed_donor_evidence(self):
        key = next(key for key in self.current if key.endswith(".pending"))
        self.current[key] += b"\n"
        with self.assertRaisesRegex(ValueError, "non-budget donor evidence"):
            self.audit()

    def test_refuses_undercharged_checkpoint(self):
        self.current[LEDGER] = encode(dict(self.action["carried_ledger"], ReservedBytes=3 * BLOCK_BYTES))
        with self.assertRaisesRegex(ValueError, "data GET accounting"):
            self.audit()

    def test_refuses_proofs_for_wrong_source_or_torrent_range(self):
        name = "block-003.json"
        original = json.loads(self.proofs[name])
        for field, value in (("first_piece", 32), ("provider", {"ID": 20, "Size": BLOCK_BYTES}),
                             ("logical_sha256", "c" * 64), ("cloud_posts", 1)):
            with self.subTest(field=field):
                corrupt = dict(original)
                corrupt[field] = value
                self.proofs[name] = encode(corrupt)
                with self.assertRaises(ValueError):
                    self.audit()


if __name__ == "__main__":
    unittest.main()
