"""Regression coverage for terminal native soft-delete reconciliation."""

import json
import os
from unittest.mock import patch

import audit_retained_gc_execution as execution
from audit_native_one_owner_lifecycle import BLOCK, SIZE, read, sha
from audit_retained_gc_review import LEDGER, PLAN, inventory
from native_terminal_unit_proof import DEACTIVATED, STARTED
from test_audit_retained_gc_review import RetainedGCReviewFixture


class RetainedGCExecutionFixture(RetainedGCReviewFixture):
    def setUp(self):
        super().setUp()
        self.plan_sha = sha(self.write(self.snapshot / PLAN, self.plan))
        row, = self.plan["Files"]
        source, = row["Sources"]
        action = dict(version=1, mode="soft-delete-exact-owned-test-chunks", scope=self.plan["Scope"],
                      get_plan_sha256=self.plan_sha, native_unit=self.unit, private_copy=str(self.snapshot),
                      protected_final=row["Final"], max_soft_delete_posts=1, exact_total_source_bytes=BLOCK,
                      max_upload_posts=0, max_purge_posts=0, replay_unknown_posts=False,
                      existing_ledger_reserved=200 + SIZE + BLOCK, existing_ledger_ops=10,
                      max_transfer_bytes=64_000_000_000)
        self.action = self.write(self.snapshot / "action.json", action)
        self.tx = self.snapshot / "queue" / f"gc-tx-{self.plan_sha}.json"
        self.write(self.tx, dict(Version=1, PlanSHA256=self.plan_sha, ExecutionQueueSHA256=self.plan["QueueSHA256"],
                                Phase="complete", Plan=self.plan, Attempts={source["Key"]: "confirmed"}))
        self.trash = self.write(self.snapshot / "journal" / f"{self.source_digest}.trash-owned",
                                dict(version=1, pathDigest=self.source_digest, fileId=8, fileBytes=BLOCK))
        self.manifest = self.snapshot / "state/volumes" / row["ID"] / "manifest.json"
        original_manifest = read(self.manifest)
        self.write(self.manifest, dict(original_manifest, Blocks={}, Retired=None,
                                       Final=dict(original_manifest["Final"], Pruning=True, GCDone=True)))
        ledger = read(self.snapshot / LEDGER)
        self.write(self.snapshot / LEDGER,
                   dict(ledger, ReservedBytes=200 + 2 * (SIZE + BLOCK), AttemptedOps=24))
        self.changed = (self.tx, self.trash, self.manifest, self.snapshot / LEDGER, self.snapshot / execution.BINDING)
        for path in self.changed:
            path.chmod(0o600)

    def audit(self, *, marker_count=1):
        manager = dict(UNIT=self.unit, _SYSTEMD_UNIT="init.scope", _PID="1",
                       INVOCATION_ID=self.invocation, _BOOT_ID="9" * 32)
        ledger = (self.snapshot / LEDGER).stat()
        rows = [dict(manager, MESSAGE_ID=STARTED, MESSAGE="Started " + self.unit),
                dict(_SYSTEMD_UNIT=self.unit, _SYSTEMD_INVOCATION_ID=self.invocation, _BOOT_ID="9" * 32,
                     _UID=str(ledger.st_uid), _GID=str(ledger.st_gid),
                     MESSAGE=f"{execution.MARKER} action=execute-completion-gc phase=complete source_objects=1 "
                             f"confirmed_objects={marker_count} complete=true approval_sha256={self.plan_sha}"),
                dict(manager, MESSAGE_ID=DEACTIVATED, MESSAGE=self.unit + ": Deactivated successfully.")]
        raw = b"\n".join(json.dumps(row).encode() for row in rows)

        def platform_inventory(root):
            actual = inventory(root)
            if os.name == "nt" and root == self.snapshot:
                # Windows chmod does not expose Linux's owner-only mode.
                for path in self.changed:
                    entry = actual.get(path.relative_to(root).as_posix())
                    if entry:
                        entry[0] = 0o600
            return actual

        with patch.object(execution, "terminal_state", return_value=self.state), \
                patch.object(execution, "props", return_value=self.state), \
                patch.object(execution, "journal_bytes", return_value=raw), \
                patch.object(execution, "inventory", side_effect=platform_inventory):
            return execution.audit(self.snapshot, sha(self.seal), self.action, sha(self.action), self.invocation)


class RetainedGCExecutionTest(RetainedGCExecutionFixture):
    def test_complete_local_evidence(self):
        report = self.audit()
        self.assertEqual(report["confirmed_source_objects"], 1)
        self.assertEqual(report["gc_transaction_sha256"], sha(self.tx))
        self.assertFalse(report["purge_authorized"])
        self.assertTrue(report["fresh_trash_proof_required"])

    def test_wrong_trash_identity(self):
        self.write(self.trash, dict(read(self.trash), fileId=9))
        with self.assertRaisesRegex(ValueError, "soft-delete receipt differs"):
            self.audit()

    def test_unknown_outcome(self):
        self.write(self.tx, dict(read(self.tx), Attempts={self.plan["Files"][0]["Sources"][0]["Key"]: "intent"}))
        with self.assertRaisesRegex(ValueError, "transaction does not confirm"):
            self.audit()

    def test_changed_final_record(self):
        manifest = read(self.manifest)
        self.write(self.manifest, dict(manifest, Final=dict(manifest["Final"], Key="files/foreign")))
        with self.assertRaisesRegex(ValueError, "manifest changes exceed confirmed cleanup"):
            self.audit()

    def test_fence_and_foreign_evidence(self):
        self.write(self.snapshot / "queue/gc-active.json", {"PlanSHA256": self.plan_sha})
        with self.assertRaisesRegex(ValueError, "unexpected added or missing records"):
            self.audit()

    def test_wrong_marker_and_unfinished_unit(self):
        with self.assertRaisesRegex(ValueError, "terminal marker differs"):
            self.audit(marker_count=0)
        self.state.update(LoadState="loaded", ActiveState="active", MainPID="31", InvocationID=self.invocation)
        with self.assertRaisesRegex(ValueError, "unit not terminal"):
            self.audit()
