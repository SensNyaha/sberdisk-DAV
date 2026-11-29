"""Terminal journal proof regressions, including unloaded transient units."""
import json
import unittest
from native_terminal_unit_proof import verify_terminal_unit, STARTED, DEACTIVATED


class TerminalUnitProofTest(unittest.TestCase):
    def setUp(self):
        self.unit = "sberdav-one-owner-live1g-test.service"
        self.inv = "a"*32
        self.boot = "b"*32
        self.state = dict(MainPID="0", NRestarts="0", ActiveState="inactive",
                          LoadState="not-found", InvocationID="", Result="success",
                          ExecMainStatus="0")
        self.report = {"action_sha256":"c"*64, "pass_result":True}
        manager = dict(UNIT=self.unit, _SYSTEMD_UNIT="init.scope", _PID="1",
                       INVOCATION_ID=self.inv, _BOOT_ID=self.boot)
        self.rows = [
            dict(manager, MESSAGE_ID=STARTED, MESSAGE="Started "+self.unit+" - actor."),
            dict(_SYSTEMD_UNIT=self.unit, _SYSTEMD_INVOCATION_ID=self.inv,
                 _BOOT_ID=self.boot, MESSAGE=json.dumps(self.report)),
            dict(manager, MESSAGE_ID=DEACTIVATED, MESSAGE=self.unit+": Deactivated successfully.")]
    def check(self):
        raw = "\n".join(json.dumps(r) for r in self.rows).encode()
        return verify_terminal_unit(self.state, raw, self.unit, self.inv, self.report)
    def reject(self):
        with self.assertRaises(ValueError):
            self.check()
    def test_unloaded_success(self):
        self.assertTrue(self.check()["success"])
    def test_loaded_success(self):
        self.state.update(LoadState="loaded",InvocationID=self.inv)
        self.assertTrue(self.check()["success"])
    def test_active(self):
        self.state.update(LoadState="loaded",InvocationID=self.inv,ActiveState="active",MainPID="100")
        self.reject()
    def test_empty_invocation_loaded(self):
        self.state["LoadState"]="loaded"
        self.reject()
    def test_other_invocation(self):
        self.rows[1]["_SYSTEMD_INVOCATION_ID"]="d"*32
        self.reject()
    def test_other_manager_invocation(self):
        self.rows[2]["INVOCATION_ID"]="d"*32
        self.reject()
    def test_spoof_manager(self):
        self.rows[2]["_PID"]="123"
        self.reject()
    def test_two_starts(self):
        self.rows.insert(0,dict(self.rows[0]))
        self.reject()
    def test_missing_terminal(self):
        self.rows.pop()
        self.reject()
    def test_controller_file_differs(self):
        self.report["pass_result"]=False
        self.reject()
    def test_duplicate_controller(self):
        self.rows.insert(2,dict(self.rows[1]))
        self.reject()
    def test_cross_boot(self):
        self.rows[1]["_BOOT_ID"]="d"*32
        self.reject()
    def test_failed_actor_retained(self):
        self.state.update(LoadState="loaded",InvocationID=self.inv,
                          ActiveState="failed",Result="exit-code",ExecMainStatus="1")
        self.rows[2].update(MESSAGE_ID="failed",MESSAGE=self.unit+": Failed with result 'exit-code'.")
        self.report["pass_result"]=False
        self.rows[1]["MESSAGE"]=json.dumps(self.report)
        self.assertFalse(self.check()["success"])
    def test_actor_after_terminal(self):
        self.rows[1],self.rows[2]=self.rows[2],self.rows[1]
        self.reject()
    def test_restart(self):
        self.state["NRestarts"]="1"
        self.reject()


if __name__ == "__main__":
    unittest.main()
