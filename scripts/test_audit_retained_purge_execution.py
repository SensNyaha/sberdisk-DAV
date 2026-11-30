"""Exercise the native manual purge terminal evidence contract."""

import json
import os
from unittest.mock import patch

import audit_retained_purge_execution as execution
from audit_native_one_owner_lifecycle import BLOCK, SIZE, read, sha
from audit_purge_receipt_chain import expected_sdk_purge_records
from audit_retained_gc_review import LEDGER, inventory
from native_terminal_unit_proof import DEACTIVATED, STARTED
from test_audit_retained_gc_execution import RetainedGCExecutionFixture


class RetainedPurgeExecutionTest(RetainedGCExecutionFixture):
    def setUp(self):
        super().setUp()
        row, = self.plan["Files"]
        self.scope = self.plan["Scope"]
        self.unit = "sberdav-test-retained-purge.service"
        self.purge_invocation = "d" * 32
        self.quota = {"UsedBytes": 2 * SIZE, "AvailableBytes": 2 * SIZE, "TotalBytes": 4 * SIZE}
        self.purge = {
            "DryRun": True, "MutationAuthorized": False, "RequiresFreshReview": True,
            "Scope": self.scope, "State": self.plan["State"], "Queue": self.plan["Queue"],
            "Contexts": [{"QueueSHA256": self.plan["QueueSHA256"], "Files": [row]}],
            "Sources": row["Sources"], "SourceObjects": 1, "SourceBytes": BLOCK,
            "FinalBytes": SIZE, "Quota": self.quota,
        }
        plan_path = self.write(self.snapshot / execution.PLAN, self.purge)
        self.purge_sha = sha(plan_path)
        self.ledger = read(self.snapshot / LEDGER)
        self.purge_action = self.write(self.snapshot / "review/action-purge.json", {
            "version": 1, "unit": self.unit, "plan_sha256": self.purge_sha,
            "scope": self.scope, "state": self.purge["State"], "queue": self.purge["Queue"], "final": row["Final"],
            "source_objects": 1, "source_bytes": BLOCK, "max_purge_posts": 1,
            "max_soft_delete_posts": 0, "max_upload_posts": 0, "replay_unknown_posts": False,
            "quota_observed": self.quota, "ledger_before": self.ledger,
        })
        bind_path = self.snapshot / execution.BINDING
        binding = dict(read(bind_path), PurgeProtocol=2)
        self.write(bind_path, binding)
        sealed = inventory(self.snapshot)
        del sealed[LEDGER]
        self.purge_inventory = self.write(self.snapshot / "review/inventory-purge.json", {
            "inventory": sealed, "binding": binding, "plan_sha256": self.purge_sha,
            "native_purge_invocation": self.purge_invocation,
        })
        self.purge_tx = {
            "Version": 1, "PlanSHA256": self.purge_sha, "ExecutionQueueSHA256": self.plan["QueueSHA256"],
            "Phase": "complete", "Plan": self.purge,
            "Attempts": {row["Sources"][0]["Key"]: "confirmed"}, "QuotaBefore": self.quota,
            "QuotaAfter": dict(self.quota, UsedBytes=self.quota["UsedBytes"] - BLOCK,
                               AvailableBytes=self.quota["AvailableBytes"] + BLOCK),
            "QuotaObserved": True,
        }
        records = expected_sdk_purge_records(self.scope, self.purge["Sources"])
        self.privileged = {LEDGER, execution.BINDING, f"queue/purge-tx-{self.purge_sha}.json"}
        self.privileged.update("journal/" + name for name in records)
        for name, record in records.items():
            self.write(self.snapshot / "journal" / name, record)
        self.write(self.snapshot / LEDGER, dict(self.ledger, ReservedBytes=self.ledger["ReservedBytes"] + 2 * SIZE,
                                                AttemptedOps=self.ledger["AttemptedOps"] + 5))

    def audit_execution(self, *, wrong_invocation=False):
        self.write(self.snapshot / "queue" / f"purge-tx-{self.purge_sha}.json", self.purge_tx)
        for key in self.privileged:
            (self.snapshot / key).chmod(0o600)
        info = (self.snapshot / LEDGER).stat()
        manager = dict(UNIT=self.unit, _SYSTEMD_UNIT="init.scope", _PID="1",
                       INVOCATION_ID=self.purge_invocation, _BOOT_ID="9" * 32)
        rows = [dict(manager, MESSAGE_ID=STARTED, MESSAGE="Started " + self.unit),
                dict(_SYSTEMD_UNIT=self.unit, _SYSTEMD_INVOCATION_ID="f" * 32 if wrong_invocation else self.purge_invocation,
                     _BOOT_ID="9" * 32, _UID=str(info.st_uid), _GID=str(info.st_gid),
                     MESSAGE=f"{execution.MARKER} phase=complete source_objects=1 confirmed_objects=1 "
                             f"complete=true quota_observed=true observed_available_delta={BLOCK}"),
                dict(manager, MESSAGE_ID=DEACTIVATED, MESSAGE=self.unit + ": Deactivated successfully.")]
        log = b"\n".join(json.dumps(row).encode() for row in rows)
        def platform_inventory(root):
            rows = inventory(root)
            if os.name == "nt":
                for key in self.privileged:
                    if key in rows:
                        rows[key][0] = 0o600
            return rows

        with patch.object(execution, "terminal_state", return_value=self.state), \
                patch.object(execution, "journal_bytes", return_value=log), \
                patch.object(execution, "props", return_value=self.state), \
                patch.object(execution, "inventory", side_effect=platform_inventory):
            return execution.audit(self.snapshot, self.purge_action, sha(self.purge_action),
                                   self.purge_inventory, sha(self.purge_inventory), self.purge_invocation)

    def test_exact_receipts_quota_and_unchanged_final(self):
        result = self.audit_execution()
        self.assertEqual(result["sdk_purge_records"], 2)
        self.assertEqual(result["quota_available_delta_bytes"], BLOCK)
        self.assertEqual(result["ledger"], read(self.snapshot / LEDGER))

    def test_foreign_journal_invocation(self):
        with self.assertRaisesRegex(ValueError, "another invocation"):
            self.audit_execution(wrong_invocation=True)

    def test_pending_receipt(self):
        key, = self.purge_tx["Attempts"]
        self.purge_tx["Attempts"][key] = "intent"
        with self.assertRaisesRegex(ValueError, "reviewed completed purge"):
            self.audit_execution()

    def test_quota_delta(self):
        self.purge_tx["QuotaAfter"] = self.quota
        with self.assertRaisesRegex(ValueError, "quota delta differs"):
            self.audit_execution()

    def test_unexpected_state(self):
        self.write(self.snapshot / "queue/purge-active.json", {})
        with self.assertRaisesRegex(ValueError, "unexpected state, journal or fence"):
            self.audit_execution()

    def test_changed_manifest(self):
        m = read(self.manifest)
        self.write(self.manifest, dict(m, Unexpected=True))
        with self.assertRaisesRegex(ValueError, "protected evidence"):
            self.audit_execution()
