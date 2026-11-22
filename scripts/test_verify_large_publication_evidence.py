"""Synthetic fail-closed regressions for local large-final evidence audit."""

import json
from pathlib import Path
from tempfile import TemporaryDirectory
import unittest

from verify_large_publication_evidence import EvidenceMismatch, verify_publication


def save(path: Path, data):
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(json.dumps(data), encoding="utf-8")


class LargePublicationEvidenceTests(unittest.TestCase):
    def setUp(self):
        self.temporary = TemporaryDirectory()
        self.addCleanup(self.temporary.cleanup)
        self.base = Path(self.temporary.name)
        self.old = self.base / "original"
        self.new = self.base / "published"
        sha = "a" * 64
        self.seal = {"File": "large.bin", "Size": 123, "SHA256": sha}
        manifest = {
            "Version": 4,
            "Size": 123,
            "Final": None,
            "Blocks": {"0": {"Key": "a"}},
            "Retired": [],
            "Pending": None,
            "Records": [{"Seq": 1}],
        }
        self.old_manifest = self.old / "state/volumes/volume/manifest.json"
        self.new_manifest = self.new / "state/volumes/volume/manifest.json"
        save(self.old_manifest, manifest)
        save(self.new_manifest, dict(manifest, Final={
            "Key": "files/large.bin", "Size": 123, "SHA256": sha,
            "Verified": True, "GCDone": False,
        }, Records=[]))
        save(self.old / "queue/job.job", {
            "InfoHash": "b" * 40, "State": "blocked", "Entries": [self.seal],
        })
        save(self.new / "queue/history/job.job", {
            "InfoHash": "b" * 40, "State": "complete", "Entries": [self.seal],
        })
        self.old_receipt = self.old / "journal/block.upload-owned"
        self.old_receipt.parent.mkdir(parents=True, exist_ok=True)
        self.old_receipt.write_bytes(b"unchanged source")
        self.new_receipt = self.new / "journal/block.upload-owned"
        self.new_receipt.parent.mkdir(parents=True, exist_ok=True)
        self.new_receipt.write_bytes(self.old_receipt.read_bytes())
        (self.new / "journal/final.upload-owned").write_bytes(b"final receipt")
        save(self.old / "state/transfer-budget.json", {
            "MaximumBytes": 1000, "ReservedBytes": 100, "AttemptedOps": 5,
        })
        save(self.new / "state/transfer-budget.json", {
            "MaximumBytes": 1000, "ReservedBytes": 350, "AttemptedOps": 9,
        })
        save(self.new / "action.json", {
            "original_receipts": 1,
            "final_bytes": 123, "final_sha256": sha,
            "current_final": "files/large.bin",
            "preceding_ledger": {
                "MaximumBytes": 1000, "ReservedBytes": 150, "AttemptedOps": 6,
            },
        })
        save(self.new / "result.json", {
            "passed": False, "job_state": "complete", "final_verified": True,
            "source_references_exact": True, "old_receipts_exact": True,
            "added_receipts": 1, "pending": False, "staged_records": 0,
            "sdk_pending": 0, "owner_exit": 0, "runtime": "exited",
            "oom": False, "jwt_discarded": True, "mount_absent": False,
            "ledger": {
                "MaximumBytes": 1000, "ReservedBytes": 350, "AttemptedOps": 9,
            },
        })
        save(self.new / "independent-unmount.json", {
            "pre_exit_unmount_observed": True,
            "previous_mount_observed": True,
            "absence_code": 32,
        })

    def test_valid_evidence_is_consistent_without_claiming_live_get(self):
        result = verify_publication(self.old, self.new)
        self.assertTrue(result["evidence_consistent"])
        self.assertFalse(result["full_independent_provider_get_passed"])
        self.assertFalse(result["continuous_from_empty_scope_passed"])
        self.assertEqual(result["receipt_sources_preserved"], 1)

    def test_tampered_original_receipt_refused(self):
        self.new_receipt.write_bytes(b"changed source")
        with self.assertRaisesRegex(EvidenceMismatch, "receipt modified"):
            verify_publication(self.old, self.new)

    def test_wrong_final_sha_refused(self):
        manifest = json.loads(self.new_manifest.read_bytes())
        manifest["Final"]["SHA256"] = "c" * 64
        save(self.new_manifest, manifest)
        with self.assertRaisesRegex(EvidenceMismatch, "SHA/seal"):
            verify_publication(self.old, self.new)

    def test_unverified_final_refused(self):
        manifest = json.loads(self.new_manifest.read_bytes())
        manifest["Final"]["Verified"] = False
        save(self.new_manifest, manifest)
        with self.assertRaisesRegex(EvidenceMismatch, "not verified"):
            verify_publication(self.old, self.new)

    def test_mount_error_is_not_accepted(self):
        save(self.new / "independent-unmount.json", {
            "pre_exit_unmount_observed": True,
            "previous_mount_observed": True,
            "absence_code": 1,
        })
        with self.assertRaisesRegex(EvidenceMismatch, "unmount proof"):
            verify_publication(self.old, self.new)

    def test_pending_marker_refused(self):
        (self.new / "journal/unknown.pending").write_bytes(b"unresolved")
        with self.assertRaisesRegex(EvidenceMismatch, "pending marker"):
            verify_publication(self.old, self.new)

    def test_historical_pass_is_never_rewritten(self):
        status = json.loads((self.new / "result.json").read_bytes())
        status["passed"] = True
        save(self.new / "result.json", status)
        with self.assertRaisesRegex(EvidenceMismatch, "historical result"):
            verify_publication(self.old, self.new)


if __name__ == "__main__":
    unittest.main()
