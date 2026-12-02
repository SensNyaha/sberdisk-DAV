import json
from pathlib import Path
import tempfile
import unittest

import audit_torrent_range_checkpoint as audit


class TorrentRangeCheckpointTest(unittest.TestCase):
    BLOCK = 4096
    PIECE = 16384
    SIZE = 2 * PIECE + 37

    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        self.root = Path(temp.name)
        self.scope = "/_go_sberdisk_rwtest_sample"
        self.snapshot = {key: audit.digest(key.encode()) for key in audit.SNAPSHOT_FIELDS}
        self.review = dict(version=1, scope=self.scope, file_bytes=self.SIZE, piece_bytes=self.PIECE,
                           block_bytes=self.BLOCK, range_pieces=2, snapshot=self.snapshot,
                           maximum_bytes=64000, maximum_operations=21, maximum_audit_gets=12,
                           starting_ledger=self.ledger(0), starting_ledger_sha256=audit.ledger_digest(self.ledger(0)),
                           receipts=[])
        self.first = self.receipt(0, [True, False], 0, 4)
        self.last = self.receipt(2, [True], 5, 6)
        self.set_current(7)

    def ledger(self, gets):
        return dict(Version=1, Scope=self.scope, MaximumBytes=64000,
                    ReservedBytes=160 + gets * self.BLOCK, AttemptedOps=7 + gets)

    def write(self, name, value):
        raw = json.dumps(value, separators=(",", ":")).encode()
        (self.root / name).write_bytes(raw)
        return audit.digest(raw)

    def set_current(self, gets):
        self.review["current_ledger_sha256"] = self.write("transfer-budget.json", self.ledger(gets))

    def receipt(self, first, bits, before, after):
        end = first + len(bits)
        offset = first * self.PIECE
        length = min(end * self.PIECE, self.SIZE) - offset
        verified_bytes = sum(min(self.PIECE, self.SIZE - i * self.PIECE)
                             for i, ok in enumerate(bits, first) if ok)
        return dict(self.snapshot, scope=self.scope, writer_authorized=False, cloud_mutations=0,
                    before=self.ledger(before), after=self.ledger(after),
                    ledger_sha=audit.ledger_digest(self.ledger(after)),
                    range=dict(FirstPiece=first, EndPiece=end, Offset=offset, Length=length,
                               Audit=dict(Verified=bits, VerifiedPieces=sum(bits),
                                          VerifiedBytes=verified_bytes, SnapshotSHA256="a" * 64)))

    def add(self, name, receipt):
        self.review["receipts"].append(dict(name=name, sha256=self.write(name, receipt)))

    def result(self):
        review_sha = self.write("review.json", self.review)
        return audit.audit_checkpoint(self.root, self.root / "review.json", review_sha)

    def test_partial_prefix_retains_spend_after_the_last_completed_interval(self):
        self.add("range-audit-01-0000.json", self.first)
        result = self.result()
        self.assertFalse(result["scan_complete"])
        self.assertEqual((result["next_piece"], result["next_end_piece"]), (2, 3))
        self.assertEqual(result["mismatching_pieces"], [1])
        self.assertEqual((result["completed_range_gets"], result["other_charged_gets"]), (4, 3))
        self.assertEqual((result["reserved_bytes"], result["attempted_ops"], result["remaining_gets"]),
                         (160 + 7 * self.BLOCK, 14, 5))

    def test_complete_prefix_joins_across_attempts_and_counts_the_short_piece(self):
        self.add("range-audit-01-0000.json", self.first)
        self.add("range-audit-02-0002.json", self.last)
        result = self.result()
        self.assertTrue(result["scan_complete"])
        self.assertIsNone(result["next_piece"])
        self.assertEqual((result["verified_pieces"], result["verified_bytes"]), (2, self.PIECE + 37))
        self.assertEqual((result["completed_range_gets"], result["other_charged_gets"]), (5, 2))
        self.assertFalse(result["whole_file_sha_verified"])
        self.assertFalse(result["writer_authorized"])

    def test_changed_receipt_and_review_are_rejected_even_with_plausible_payloads(self):
        self.add("range-audit-01-0000.json", self.first)
        review_sha = self.write("review.json", self.review)
        self.first["manifest_sha"] = "b" * 64
        self.write("range-audit-01-0000.json", self.first)
        with self.assertRaisesRegex(ValueError, "SHA-256 differs"):
            audit.audit_checkpoint(self.root, self.root / "review.json", review_sha)
        with self.assertRaisesRegex(ValueError, "SHA-256 differs"):
            audit.audit_checkpoint(self.root, self.root / "review.json", "c" * 64)

    def test_exact_pins_must_also_share_one_snapshot(self):
        self.first["manifest_sha"] = "b" * 64
        self.add("range-audit-01-0000.json", self.first)
        with self.assertRaisesRegex(ValueError, "different snapshot"):
            self.result()

    def test_missing_prefix_and_malformed_range_are_refused(self):
        self.add("range-audit-02-0002.json", self.last)
        with self.assertRaisesRegex(ValueError, "out-of-order"):
            self.result()
        self.review["receipts"] = []
        self.first["range"]["EndPiece"] = 1
        self.add("range-audit-01-0000.json", self.first)
        with self.assertRaisesRegex(ValueError, "coverage"):
            self.result()

    def test_ledger_reset_or_faulty_charge_is_refused(self):
        self.add("range-audit-01-0000.json", self.first)
        self.set_current(3)
        with self.assertRaisesRegex(ValueError, "went backwards"):
            self.result()
        bad = self.ledger(7)
        bad["ReservedBytes"] -= 1
        self.review["current_ledger_sha256"] = self.write("transfer-budget.json", bad)
        with self.assertRaisesRegex(ValueError, "different read size"):
            self.result()

    def test_false_bitmap_and_budget_overrun_are_refused(self):
        self.first["range"]["Audit"]["Verified"] = [True, 1]
        self.add("range-audit-01-0000.json", self.first)
        with self.assertRaisesRegex(ValueError, "bitmap"):
            self.result()
        self.review["maximum_audit_gets"] = 6
        with self.assertRaisesRegex(ValueError, "GET ceiling"):
            self.result()


if __name__ == "__main__":
    unittest.main()
