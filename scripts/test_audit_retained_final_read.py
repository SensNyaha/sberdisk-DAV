"""Regression fixtures for full native post-purge read evidence."""

import hashlib
import json
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch

import audit_retained_final_read as final_read
from audit_native_one_owner_lifecycle import sha
from native_terminal_unit_proof import DEACTIVATED, STARTED


class RetainedFinalReadTest(unittest.TestCase):
    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        self.base = Path(temp.name) / "state-root"
        self.tools = Path(temp.name) / "tools"
        for group in (self.base / "state", self.base / "queue", self.base / "journal", self.tools):
            group.mkdir(parents=True)
        (self.base / "state/tree.json").write_bytes(b"original")
        (self.tools / "run.py").write_bytes(b"controller")
        (self.tools / "owner").write_bytes(b"owner")
        count, digest = final_read.non_budget_inventory(self.base)
        self.ledger = dict(Version=1, Scope="/test", MaximumBytes=100_000, ReservedBytes=9000, AttemptedOps=31)
        self.plan = dict(mode="full-readonly-postpurge-kernel", cloud_mutations=0, final_id=17, size=4096,
                         sha256=hashlib.sha256(b"original final").hexdigest(),
                         owner_sha256=sha(self.tools / "owner"), controller_sha256=sha(self.tools / "run.py"),
                         ledger_before=dict(self.ledger, ReservedBytes=4000, AttemptedOps=25), max_new_payload=96000,
                         max_new_ops=49975, non_budget_files=count, non_budget_inventory_sha256=digest, memory_max=1 << 30)
        self.action = self.tools / "action.json"
        self.action.write_text(json.dumps(self.plan))
        self.result = dict(pass_result=True, cloud_mutations=0, action_sha256=sha(self.action), final_id=17,
                           owner_sha256=self.plan["owner_sha256"], owner_exit=0, mount_absent=True,
                           read_proof=dict(bytes=4096, sha256=self.plan["sha256"], erofs=True),
                           evidence_except_budget_exact=True, ledger=self.ledger, payload_reserved_bytes=5000,
                           operations_reserved=6, memory_peak_bytes=1234,
                           memory_events=dict.fromkeys(final_read.MEMORY_EVENTS, 0), elapsed_seconds=12.34,
                           cache=dict(hits=2, misses=1, evictions=0, entries=1, bytes=4096, capacity=16 << 20))
        self.unit, self.invocation = "sberdav-test-final-read.service", "4" * 32

    def audit(self, *, wrong_marker=False):
        (self.base / final_read.LEDGER).write_text(json.dumps(self.ledger))
        (self.tools / "result.json").write_text(json.dumps(self.result))
        manager = dict(UNIT=self.unit, _SYSTEMD_UNIT="init.scope", _PID="1", INVOCATION_ID=self.invocation, _BOOT_ID="9" * 32)
        rows = [dict(manager, MESSAGE_ID=STARTED, MESSAGE="Started " + self.unit),
                dict(_SYSTEMD_UNIT=self.unit, _SYSTEMD_INVOCATION_ID=self.invocation, _BOOT_ID="9" * 32,
                     MESSAGE=json.dumps(dict(self.result, final_id=0) if wrong_marker else self.result)),
                dict(manager, MESSAGE_ID=DEACTIVATED, MESSAGE=self.unit + ": Deactivated successfully.")]
        journal = b"\n".join(json.dumps(row).encode() for row in rows)
        state = dict(LoadState="not-found", ActiveState="inactive", MainPID="0", InvocationID="",
                     Result="success", ExecMainStatus="0", NRestarts="0")
        with patch.object(final_read, "terminal_state", return_value=state), \
                patch.object(final_read, "props", return_value=state), \
                patch.object(final_read, "journal_bytes", return_value=journal):
            return final_read.audit(self.base, self.tools, sha(self.action), self.unit, self.invocation)

    def test_full_exact_evidence(self):
        result = self.audit()
        self.assertEqual(result["full_kernel_read"]["bytes"], self.plan["size"])
        self.assertEqual(result["audit_provider_calls"], 0)

    def test_partial_read_rejected(self):
        self.result["read_proof"]["bytes"] -= 1
        with self.assertRaisesRegex(ValueError, "full kernel read proof differs"):
            self.audit()

    def test_terminal_report_cannot_be_swapped(self):
        with self.assertRaisesRegex(ValueError, "unique journal report"):
            self.audit(wrong_marker=True)

    def test_unrelated_state_changed(self):
        (self.base / "queue/new.json").write_bytes(b"unexpected")
        with self.assertRaisesRegex(ValueError, "non-budget evidence differs"):
            self.audit()

    def test_ledger_charged_less_than_full_size(self):
        self.ledger["ReservedBytes"] = 8000
        self.result["payload_reserved_bytes"] = 4000
        with self.assertRaisesRegex(ValueError, "ledger delta differs"):
            self.audit()

    def test_memory_event_is_not_a_pass(self):
        self.result["memory_events"]["oom_kill"] = 1
        with self.assertRaisesRegex(ValueError, "memory or runtime evidence differs"):
            self.audit()
