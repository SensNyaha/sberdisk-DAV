import json
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch

import audit_native_rclone_readback as readback
from native_terminal_unit_proof import DEACTIVATED, STARTED


class RcloneReadbackEvidenceTest(unittest.TestCase):
    def setUp(self):
        scratch = tempfile.TemporaryDirectory()
        self.addCleanup(scratch.cleanup)
        root = Path(scratch.name).resolve()
        self.actor, self.tools = root / "actor", root / "tools"
        self.attempt = self.tools / "attempt"
        self.actor.mkdir()
        self.attempt.mkdir(parents=True)
        mountinfo = root / "mountinfo"
        mountinfo.write_bytes(b"1 0 0:1 / / rw - ext4 /dev/test rw\n")
        self.stub("Path", return_value=mountinfo)
        self.invocation, self.unit = "9" * 32, "sberdav-rclone-readback-0123456789abcdef.service"
        state = dict(MainPID="0", NRestarts="0", ActiveState="inactive", LoadState="not-found",
                     InvocationID="", Result="success", ExecMainStatus="0")
        self.stub("terminal_state", return_value=state)
        self.stub("props", return_value=state)
        scope, size = "/_go_sberdisk_rwtest_v151lifecycle_0123456789abcdef", 1073741787
        before = dict(Version=1, Scope=scope, MaximumBytes=64_000_000_000, ReservedBytes=30_000_000_000,
                      AttemptedOps=13000)
        after = dict(before, ReservedBytes=before["ReservedBytes"] + size + 1, AttemptedOps=13003)
        self.original = dict(quota_window_verified=True, action_sha256="b"*64, invocation="c"*32,
                             terminal_review_sha256="d"*64, terminal_inventory_sha256="e"*64,
                             final_provider_id=1234, final_bytes=size, final_sha256="f"*64, ledger=before)
        self.original_audit = self.stub("audit_lifecycle", return_value=dict(self.original))
        acceptance = self.write(self.tools / "terminal-acceptance.json", self.original)
        plan = dict(mode="native-rclone-copyto-read-only", scope=scope, final_id=1234,
                    final_bytes=size, final_sha256="f"*64, archive_sha256="a"*64,
                    terminal_acceptance_sha256=acceptance, ledger_before=before,
                    ledger_with_readback_reservation=after, maximum_payload_bytes=size + 1,
                    maximum_commands=3, cloud_mutations=0)
        self.action = self.write(self.tools / "readback-action.json", plan)
        self.write(self.attempt / "start.json", dict(action_sha256=self.action, ledger=after, cloud_mutations=0))
        self.result = dict(passed=True, action_sha256=self.action, provider_id=1234, file_bytes=size,
                           file_sha256="f"*64, listings=2, copies=1, cloud_mutations=0, reserved_ledger=after)
        self.result_path = self.attempt / "result.json"
        self.write(self.result_path, self.result)
        manager = dict(UNIT=self.unit, _SYSTEMD_UNIT="init.scope", _PID="1",
                       INVOCATION_ID=self.invocation, _BOOT_ID="a"*32)
        self.journal = [
            dict(manager, MESSAGE_ID=STARTED, MESSAGE="Started " + self.unit),
            dict(_SYSTEMD_UNIT=self.unit, _SYSTEMD_INVOCATION_ID=self.invocation,
                 _BOOT_ID="a"*32, MESSAGE=json.dumps(self.result)),
            dict(manager, MESSAGE_ID=DEACTIVATED, MESSAGE=self.unit + ": Deactivated successfully."),
        ]
        self.stub("journal_bytes", side_effect=lambda _: "\n".join(map(json.dumps, self.journal)).encode())

    def stub(self, name, **options):
        stub = patch.object(readback, name, **options)
        self.addCleanup(stub.stop)
        return stub.start()

    @staticmethod
    def write(path, value):
        path.write_text(json.dumps(value), encoding="utf-8")
        return readback.sha(path)

    def check(self):
        return readback.audit(self.actor, self.tools, self.action, self.invocation)

    def test_exact_terminal_reader_and_unchanged_actor(self):
        proof = self.check()
        self.assertEqual(proof["final_provider_id"], 1234)
        self.assertEqual(proof["ledger"]["AttemptedOps"], 13003)
        self.assertEqual(proof["ledger"]["ReservedBytes"], 31073741788)
        self.original_audit.assert_called_once_with(
            self.actor, action_sha="b"*64, invocation="c"*32, review_sha="d"*64, inventory_sha="e"*64)

    def test_rejects_another_reader_result_or_foreign_invocation(self):
        self.journal[1]["MESSAGE"] = json.dumps(dict(self.result, file_sha256="0"*64))
        with self.assertRaisesRegex(ValueError, "unique journal report"):
            self.check()
        self.journal[1]["MESSAGE"] = json.dumps(self.result)
        self.journal[1]["_SYSTEMD_INVOCATION_ID"] = "0"*32
        with self.assertRaisesRegex(ValueError, "another invocation"):
            self.check()

    def test_rejects_residual_scratch_and_changed_original(self):
        scratch = self.attempt / "readback-remnant"
        scratch.mkdir()
        with self.assertRaisesRegex(ValueError, "scratch or evidence differs"):
            self.check()
        scratch.rmdir()
        self.original_audit.return_value = dict(self.original, terminal_inventory_sha256="0"*64)
        with self.assertRaisesRegex(ValueError, "original acceptance or inventory differs"):
            self.check()


if __name__ == "__main__":
    unittest.main()
