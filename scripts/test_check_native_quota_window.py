import json
from pathlib import PurePosixPath
import unittest
from unittest import mock

import check_native_quota_window as review
from native_terminal_unit_proof import DEACTIVATED, STARTED


class NativeQuotaWindowTest(unittest.TestCase):
    def setUp(self):
        self.tag = "1" * 16
        self.invocation, self.boot = "2" * 32, "3" * 32
        self.action_sha, self.controller_sha = "4" * 64, "5" * 64
        self.parent = PurePosixPath("/var/lib/sberdav-v1-lifecycle1g-" + self.tag + "-live")
        self.unit = "sberdav-one-owner-live1g-" + self.tag + ".service"
        self.plan = dict(scope="/_go_sberdisk_rwtest_v151lifecycle_" + self.tag,
                         parent=self.parent.as_posix(), source_commit="8fc8160")
        self.controller = dict(action_sha256=self.action_sha, source_commit="8fc8160",
                               pass_result=True, mount_absent=True, test_exit=0)
        self.state = dict(MainPID="0", NRestarts="0", ActiveState="inactive",
                          LoadState="not-found", InvocationID="", Result="success", ExecMainStatus="0")
        self.read = self.enterContext(mock.patch.object(review, "read", side_effect=self.read_input))
        self.sha = self.enterContext(mock.patch.object(review, "sha", side_effect=self.hash_input))
        self.terminal = self.enterContext(mock.patch.object(review, "terminal_state", return_value=self.state))
        self.journal = self.enterContext(mock.patch.object(review, "journal_bytes", side_effect=self.read_journal))
        self.seals = self.enterContext(mock.patch.object(review, "verify_sealed_inputs"))
        self.writers = self.enterContext(mock.patch.object(review.subprocess, "check_output", return_value=""))

    def read_input(self, path):
        return {"action.json": self.plan, "controller-result.json": self.controller}[path.name].copy()

    def hash_input(self, path):
        return {"action.json": self.action_sha, "controller-result.json": self.controller_sha}[path.name]

    def read_journal(self, unit):
        manager = dict(UNIT=unit, _SYSTEMD_UNIT="init.scope", _PID="1",
                       INVOCATION_ID=self.invocation, _BOOT_ID=self.boot)
        records = [
            dict(manager, MESSAGE_ID=STARTED, MESSAGE="Started " + unit + " - previous owner."),
            dict(_SYSTEMD_UNIT=unit, _SYSTEMD_INVOCATION_ID=self.invocation,
                 _BOOT_ID=self.boot, MESSAGE=json.dumps(self.controller)),
            dict(manager, MESSAGE_ID=DEACTIVATED, MESSAGE=unit + ": Deactivated successfully."),
        ]
        return "\n".join(json.dumps(row) for row in records).encode()

    def check(self, action_sha=None):
        return review.check_quota_window(self.parent, action_sha or self.action_sha, self.invocation)

    def test_exact_terminal_owner_releases_the_local_window(self):
        result = self.check()
        self.assertEqual(result, dict(local_quota_window_clear=True, unit=self.unit, invocation=self.invocation,
                                      action_sha256=self.action_sha, controller_sha256=self.controller_sha))
        self.assertEqual(self.terminal.call_count, 2)
        self.assertEqual(self.writers.call_count, 2)
        self.assertEqual(self.writers.call_args.args[0][-len(review.WRITER_UNITS):], list(review.WRITER_UNITS))
        self.seals.assert_called_once()

    def test_active_predecessor_cannot_open_another_baseline(self):
        self.terminal.side_effect = ValueError("unit is active or identity differs")
        with self.assertRaisesRegex(ValueError, "unit is active"):
            self.check()
        self.writers.assert_not_called()
        self.journal.assert_not_called()

    def test_another_writer_is_checked_again_after_the_terminal_proof(self):
        self.writers.side_effect = ["", "sberdav-shared-endurance-other.service loaded activating start"]
        with self.assertRaisesRegex(ValueError, "still holds the quota window"):
            self.check()
        self.journal.assert_called_once()

    def test_failed_or_rebound_report_does_not_open_the_window(self):
        for field, value in (("pass_result", False), ("test_exit", 1), ("mount_absent", False),
                             ("source_commit", "abcdef0"), ("action_sha256", "9" * 64)):
            with self.subTest(field=field):
                original = self.controller[field]
                self.controller[field] = value
                with self.assertRaisesRegex(ValueError, "separate quota disposition"):
                    self.check()
                self.controller[field] = original

    def test_action_and_repeated_terminal_state_are_pinned(self):
        with self.assertRaisesRegex(ValueError, "action seal differs"):
            self.check("9" * 64)
        self.terminal.side_effect = [self.state, dict(self.state, NRestarts="1")]
        with self.assertRaisesRegex(ValueError, "evidence changed"):
            self.check()


if __name__ == "__main__":
    unittest.main()
