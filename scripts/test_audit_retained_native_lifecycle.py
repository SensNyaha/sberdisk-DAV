"""Retained systemd actor proof regressions."""

import json
import unittest

from audit_retained_native_lifecycle import TEST, verify_terminal
from native_terminal_unit_proof import STARTED


class RetainedTerminalTest(unittest.TestCase):
    def setUp(self):
        self.unit = "sberdav-retained-live1g-759ec306.service"
        self.invocation = "2"*32
        self.state = dict(ActiveState="active", SubState="exited", InvocationID=self.invocation,
                          MainPID="0", Result="success", ExecMainStatus="0", ExecMainCode="1",
                          ExecMainPID="2740493", NRestarts="0")
        manager = dict(UNIT=self.unit, _SYSTEMD_UNIT="init.scope", _PID="1",
                       MESSAGE_ID=STARTED, INVOCATION_ID=self.invocation, _BOOT_ID="3"*32,
                       MESSAGE="Started "+self.unit+" - fixture")
        actor = dict(_SYSTEMD_UNIT=self.unit, _SYSTEMD_INVOCATION_ID=self.invocation,
                     _BOOT_ID=manager["_BOOT_ID"], _PID=self.state["ExecMainPID"])
        self.rows = [manager, *(dict(actor, MESSAGE=message) for message in (
            "=== RUN   "+TEST,
            "runner.go:80: RETAINED_LARGE_ONE_OWNER_FINAL_GC_PURGE_COLD_PASS "
            "bytes=1073741787 sources=712 seed_bytes=364118016",
            "--- PASS: "+TEST+" (4218.10s)",
            "PASS",
        ))]

    def verify(self):
        raw = "\n".join(json.dumps(row) for row in self.rows).encode()
        return verify_terminal(self.state, raw, self.unit, self.invocation)

    def test_exited_retained_unit(self):
        self.assertEqual(self.verify(), (1073741787, 712, 364118016))

    def test_running_unit_cannot_use_success_marker(self):
        self.state.update(SubState="running", MainPID="2740493")
        with self.assertRaisesRegex(ValueError, "terminal exit"):
            self.verify()

    def test_previous_invocation_cannot_supply_pass(self):
        self.rows[-1]["_SYSTEMD_INVOCATION_ID"] = "5"*32
        with self.assertRaisesRegex(ValueError, "single retained invocation"):
            self.verify()

    def test_duplicate_pass_marker_rejected(self):
        self.rows.insert(3, self.rows[2].copy())
        with self.assertRaisesRegex(ValueError, "ordered PASS"):
            self.verify()


if __name__ == "__main__":
    unittest.main()
