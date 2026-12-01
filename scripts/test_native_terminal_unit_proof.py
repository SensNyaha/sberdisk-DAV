"""Terminal journal proof regressions, including unloaded transient units."""
import json
import unittest
from native_terminal_unit_proof import (
    verify_terminal_unit, STARTED, DEACTIVATED, PROCESS_EXITED, UNIT_FAILED,
)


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
    def unloaded_failure(self):
        manager = dict(self.rows[2])
        self.rows[2].update(MESSAGE_ID=UNIT_FAILED, UNIT_RESULT="exit-code",
                            MESSAGE=self.unit+": Failed with result 'exit-code'.")
        self.rows.insert(2, dict(manager, MESSAGE_ID=PROCESS_EXITED,
                                 EXIT_CODE="exited", EXIT_STATUS="1",
                                 MESSAGE=self.unit+": Main process exited, code=exited, status=1/FAILURE"))
        self.report.update(pass_result=False, test_exit=1)
        self.rows[1]["MESSAGE"] = json.dumps(self.report)

    def test_unloaded_failure(self):
        self.unloaded_failure()
        proof = self.check()
        self.assertFalse(proof["success"])
        self.assertTrue(proof["controller_bound"])

    def test_unloaded_failure_missing_exit(self):
        self.unloaded_failure()
        self.rows.pop(2)
        self.reject()

    def test_unloaded_failure_zero_exit(self):
        self.unloaded_failure()
        self.rows[2]["EXIT_STATUS"] = "0"
        self.reject()

    def test_unloaded_failure_duplicate_exit(self):
        self.unloaded_failure()
        self.rows.insert(2, dict(self.rows[2]))
        self.reject()

    def test_unloaded_failure_wrong_disposition(self):
        self.unloaded_failure()
        self.rows[3]["UNIT_RESULT"] = "timeout"
        self.reject()

    def test_unloaded_failure_controller_pass(self):
        self.unloaded_failure()
        self.report.update(pass_result=True, test_exit=0)
        self.rows[1]["MESSAGE"] = json.dumps(self.report)
        self.reject()

    def test_unloaded_failure_controller_missing(self):
        self.unloaded_failure()
        raw = "\n".join(json.dumps(r) for r in self.rows).encode()
        with self.assertRaises(ValueError):
            verify_terminal_unit(self.state, raw, self.unit, self.inv, require_controller=False)

    def test_unloaded_failure_wrong_order(self):
        self.unloaded_failure()
        self.rows[2], self.rows[3] = self.rows[3], self.rows[2]
        self.reject()

    def test_actor_after_terminal(self):
        self.rows[1],self.rows[2]=self.rows[2],self.rows[1]
        self.reject()
    def test_restart(self):
        self.state["NRestarts"]="1"
        self.reject()


if __name__ == "__main__":
    unittest.main()
