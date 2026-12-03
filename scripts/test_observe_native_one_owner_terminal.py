import subprocess
import unittest
from unittest.mock import patch

import observe_native_one_owner_terminal as observer


class WaitForNativeTerminalTest(unittest.TestCase):
    unit = "sberdav-one-owner-live1g-0123456789abcdef.service"
    invocation = "6"*32

    def test_waits_through_query_timeout_and_running_state(self):
        running = dict(ActiveState="active", MainPID="123", InvocationID=self.invocation, NRestarts="0")
        terminal = dict(ActiveState="inactive", MainPID="0", InvocationID="", NRestarts="0")
        with patch.object(observer, "props", side_effect=[running, subprocess.TimeoutExpired("systemctl", 15),
                                                            terminal]) as query, \
                patch.object(observer.time, "sleep") as sleep:
            observer.wait_for_terminal(self.unit, self.invocation, 120)
        self.assertEqual(query.call_count, 3)
        self.assertEqual(sleep.call_count, 2)

    def test_wrong_invocation_and_restart_are_refused(self):
        for invocation, restarts in (("7"*32, "0"), (self.invocation, "1")):
            with self.subTest(invocation=invocation, restarts=restarts), \
                    patch.object(observer, "props", return_value=dict(ActiveState="active", MainPID="123",
                                                                       InvocationID=invocation, NRestarts=restarts)), \
                    self.assertRaisesRegex(ValueError, "invocation changed"):
                observer.wait_for_terminal(self.unit, self.invocation, 120)

    def test_observation_deadline_does_not_accept_a_live_actor(self):
        running = dict(ActiveState="active", MainPID="123", InvocationID=self.invocation, NRestarts="0")
        with patch.object(observer, "props", return_value=running), \
                patch.object(observer.time, "monotonic", side_effect=[10, 11]), \
                self.assertRaisesRegex(ValueError, "no verified terminal state"):
            observer.wait_for_terminal(self.unit, self.invocation, 1)
