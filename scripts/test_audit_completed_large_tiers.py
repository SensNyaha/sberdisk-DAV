"""Synthetic, cloud-free refusal tests for completed large-tier evidence."""
import copy
import hashlib
import unittest

import audit_completed_large_tiers as a


def fixture():
    action = dict(
        container=a.CONTAINER, scope=a.SCOPE,
        volume=a.CONTAINER + "-data",
        build={"commit": "41f1e6f176a05147d3f5fc09bc10a423fd2036a9"},
        only_new_scope_writes=True, delete_or_purge=False,
        exact_finals=a.FILES.copy(), payload_limit=12000000000,
        memory_limit=2 << 30, total_stage_bytes=192 << 20, block_bytes=2 << 20,
    )
    result = dict(
        passed=True, exit=0, runtime="exited", oom=False,
        helpers_terminal=True, jwt_discarded=True, mount_absent=True,
        snapshot_copied=True, erofs=True, exact_finals=True, cold_ranges=6,
        source_objects=106, final_bytes=402653200,
        peak_memory_bytes=362409984,
        ledger={"Scope": a.SCOPE, "MaximumBytes": 12000000000,
                "ReservedBytes": 2541944880, "AttemptedOps": 970},
    )
    review = dict(
        Scope=a.SCOPE, Backend="sberdisk", DryRun=True,
        MutationAuthorized=False, RequiresFreshReview=True, Files=[],
    )
    manifests, receipts = {}, {}
    next_id = 1500000000
    files = list(a.FILES.items())
    for j, (key, size) in enumerate(files):
        volume = "f" * 31 + str(j)
        final_sha = hashlib.sha256(key.encode()).hexdigest()
        entries = []
        final = dict(
            Key=key, PathDigest="1" * 64, SHA256=final_sha,
            Identity={"ID": next_id, "Size": size},
        )
        entries.append(final)
        next_id += 1
        for n in range((41, 65)[j]):
            source_key = f"chunkfs/{volume}/block-{n:012d}-gen-{100+n:020d}"
            entries.append(dict(
                Key=source_key, PathDigest="2" * 64,
                SHA256=hashlib.sha256(source_key.encode()).hexdigest(),
                Identity={"ID": next_id, "Size": 2 << 20},
            ))
            next_id += 1
        for item in entries:
            ident = item["Identity"]
            h = a.sha(("sberdisk-sandbox-upload-v1\0" + a.SCOPE + "\0" + a.SCOPE + "/" + item["Key"]).encode())
            name = f'{h}-{ident["ID"]}.upload-owned'
            receipts[name] = dict(pathDigest=h, sourceSha256=item["SHA256"],
                                  fileId=ident["ID"], fileBytes=ident["Size"])
        review["Files"].append(dict(VolumeID=volume, Final=final, Sources=entries[1:]))
        manifests[volume] = dict(
            VolumeID=volume, Version=4, Pending=None, Records=None,
            Final={"Verified": True, "Key": key, "Size": size,
                   "SHA256": final_sha},
        )
    log = (
        "LARGE_MULTIFILE_STOCK_QUOTA_USED_DELTA bytes=624951312\n"
        "LARGE_MULTIFILE_STOCK_FULL_SHA_AND_COLD_PASS bytes=402653200 sources=106\n"
        "--- PASS: TestLargeOrdinaryMultifileStockRealProvider (3864.86s)\n"
    )
    return action, result, review, manifests, receipts, log


class LargeTierEvidenceTest(unittest.TestCase):
    def test_consistent_synthetic_double_final_and_106_sources(self):
        self.assertEqual(a.validate_multifile(*fixture())["matching_receipts"], 108)

    def test_refuse_modified_exact_receipt_fields(self):
        for field, value in (
            ("sourceSha256", "0" * 64), ("fileBytes", 1), ("fileId", 99),
            ("pathDigest", "f" * 64),
        ):
            with self.subTest(field=field):
                q = copy.deepcopy(fixture())
                receipt = next(iter(q[4].values()))
                receipt[field] = value
                with self.assertRaisesRegex(ValueError, "receipt"):
                    a.validate_multifile(*q)

    def test_refuse_foreign_scope_or_cloud_cleanup_policy(self):
        for field, value in (("scope", "/outside"), ("delete_or_purge", True),
                             ("payload_limit", 25000000000),
                             ("memory_limit", 4 << 30)):
            with self.subTest(field=field):
                q = copy.deepcopy(fixture())
                q[0][field] = value
                with self.assertRaises(ValueError):
                    a.validate_multifile(*q)

    def test_refuse_unverified_final_or_wrong_quota(self):
        for change in ("sha", "verified", "quota", "cold"):
            with self.subTest(change=change):
                q = copy.deepcopy(fixture())
                if change == "sha":
                    next(iter(q[3].values()))["Final"]["SHA256"] = "0"*64
                elif change == "verified":
                    next(iter(q[3].values()))["Final"]["Verified"] = False
                elif change == "quota":
                    q[1]["ledger"]["ReservedBytes"] += 1
                else:
                    q[1]["cold_ranges"] = 3
                with self.assertRaises(ValueError):
                    a.validate_multifile(*q)

    def test_refuse_missing_receipt_or_changed_final_identity(self):
        for change in ("missing", "id"):
            with self.subTest(change=change):
                q = copy.deepcopy(fixture())
                if change == "missing":
                    q[4].pop(next(iter(q[4])))
                else:
                    q[2]["Files"][0]["Final"]["Identity"]["ID"] += 4
                with self.assertRaises(ValueError):
                    a.validate_multifile(*q)


if __name__ == "__main__":
    unittest.main()
