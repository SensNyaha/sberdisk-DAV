"""Tests for the audited handoff from retained GC to selective purge review."""

import copy
import hashlib
import json
from unittest.mock import patch

import audit_retained_purge_review as purge_review
from audit_native_one_owner_lifecycle import BLOCK, SIZE, read, sha
from audit_retained_gc_review import LEDGER
from native_terminal_unit_proof import DEACTIVATED, STARTED
from test_audit_retained_gc_execution import RetainedGCExecutionFixture


class RetainedPurgeReviewTest(RetainedGCExecutionFixture):
    def setUp(self):
        super().setUp()
        tx_raw = self.tx.read_bytes()
        self.tx.write_bytes(tx_raw + b"\n")
        self.gc_result = self.write(self.snapshot / "review/gc-terminal.json", self.audit())
        manifest_sha = hashlib.sha256(self.manifest.read_bytes() + b"\n").hexdigest()
        row, = self.plan["Files"]
        frame = dict(self.plan, SourceObjects=0, SourceBytes=0, Files=[dict(row, Sources=None)],
                     Manifests={row["ID"]: manifest_sha})
        self.purge = {key: self.plan[key] for key in purge_review.BINDING_FIELDS}
        self.purge.update(DryRun=True, MutationAuthorized=False, RequiresFreshReview=True,
                          SourceObjects=1, SourceBytes=BLOCK, Sources=copy.deepcopy(row["Sources"]),
                          Contexts=[frame], GCReceiptsSHA256=hashlib.sha256(b"[" + tx_raw + b"]\n").hexdigest(),
                          PurgeHistorySHA256=hashlib.sha256(b"null\n").hexdigest(),
                          Quota=dict(TotalBytes=4 * SIZE, UsedBytes=2 * SIZE, AvailableBytes=2 * SIZE))
        ledger = read(self.snapshot / LEDGER)
        self.write(self.snapshot / LEDGER, dict(ledger, ReservedBytes=ledger["ReservedBytes"] + SIZE,
                                                AttemptedOps=ledger["AttemptedOps"] + 4))
        self.purge_unit, self.purge_inv = "sberdav-test-purge-review.service", "d" * 32

    def audit_purge(self, *, wrong_marker=False, live=False):
        path = self.write(self.snapshot / purge_review.PURGE_PLAN, self.purge)
        marker_sha = "0" * 64 if wrong_marker else sha(path)
        writer = (self.snapshot / LEDGER).stat()
        manager = dict(UNIT=self.purge_unit, _SYSTEMD_UNIT="init.scope", _PID="1",
                       INVOCATION_ID=self.purge_inv, _BOOT_ID="9" * 32)
        rows = [dict(manager, MESSAGE_ID=STARTED, MESSAGE="Started " + self.purge_unit),
                dict(_SYSTEMD_UNIT=self.purge_unit, _SYSTEMD_INVOCATION_ID=self.purge_inv, _BOOT_ID="9" * 32,
                     _UID=str(writer.st_uid), _GID=str(writer.st_gid),
                     MESSAGE=f"{purge_review.MARKER} source_objects=1 source_bytes={BLOCK} final_bytes={SIZE} "
                             f"plan_sha256={marker_sha} mutation_authorized=false"),
                dict(manager, MESSAGE_ID=DEACTIVATED, MESSAGE=self.purge_unit + ": Deactivated successfully.")]
        journal = b"\n".join(json.dumps(row).encode() for row in rows)
        state = self.state
        if live:
            state = dict(state, LoadState="loaded", ActiveState="active", MainPID="42", InvocationID=self.purge_inv)
        with patch.object(purge_review, "terminal_state", return_value=state), \
                patch.object(purge_review, "journal_bytes", return_value=journal), \
                patch.object(purge_review, "props", return_value=state), \
                patch.object(purge_review, "audit_gc", side_effect=lambda *_: self.audit()):
            return purge_review.audit(self.snapshot, sha(self.seal), self.action, sha(self.action), self.gc_result,
                                      sha(self.gc_result), self.purge_unit, self.purge_inv)

    def test_exact_gate(self):
        result = self.audit_purge()
        self.assertEqual(result["source_objects"], 1)
        self.assertEqual(result["ledger"], read(self.snapshot / LEDGER))
        self.assertFalse(result["mutation_authorized"])

    def test_changed_purge_id(self):
        self.purge["Sources"][0]["Identity"]["ID"] += 1
        with self.assertRaisesRegex(ValueError, "purge targets differ"):
            self.audit_purge()

    def test_wrong_receipt_set_digest(self):
        self.purge["GCReceiptsSHA256"] = "1" * 64
        with self.assertRaisesRegex(ValueError, "purge receipt or history digest differs"):
            self.audit_purge()

    def test_final_frame_includes_a_live_source(self):
        self.purge["Contexts"][0]["Files"][0] = self.plan["Files"][0]
        with self.assertRaisesRegex(ValueError, "final-only frame differs"):
            self.audit_purge()

    def test_inconsistent_quota(self):
        self.purge["Quota"]["AvailableBytes"] += 1
        with self.assertRaisesRegex(ValueError, "quota observation is invalid"):
            self.audit_purge()

    def test_ledger_delta_lacks_final_read(self):
        ledger = read(self.snapshot / LEDGER)
        ledger["ReservedBytes"] -= 1
        self.write(self.snapshot / LEDGER, ledger)
        with self.assertRaisesRegex(ValueError, "did not carry the audited ledger forward"):
            self.audit_purge()

    def test_live_or_wrong_marker(self):
        with self.assertRaisesRegex(ValueError, "unit not terminal"):
            self.audit_purge(live=True)
        with self.assertRaisesRegex(ValueError, "terminal marker differs"):
            self.audit_purge(wrong_marker=True)
