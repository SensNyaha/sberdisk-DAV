import copy
from pathlib import Path
import tempfile
import unittest

import audit_native_shared_staging as audit


class SharedStagingAuditTest(unittest.TestCase):
    def setUp(self):
        self.action = dict(source_commit="a"*40, runtime_seconds=29100, memory_max=2 << 30)
        self.action_sha = "b"*64
        self.observed = dict(test_seconds=300.0, final_bytes=637534196, source_objects=1220,
                             ledger=dict(ReservedBytes=6000000000, AttemptedOps=1300))
        self.controller = dict(**self.observed, pass_result=True, mount_absent=True, test_exit=0,
                               action_sha256=self.action_sha, source_commit=self.action["source_commit"],
                               elapsed_seconds=301.0, memory_peak_bytes=1200000000,
                               memory_events=dict.fromkeys(audit.EVENTS, 0),
                               sampled_cgroup_memory=dict(samples=301, largest_current_sample=dict(
                                   current_bytes=1100000000, anon_bytes=200000000,
                                   file_bytes=880000000, kernel_bytes=20000000, shmem_bytes=0)))

    def test_controller_must_match_independent_terminal_checks(self):
        audit.verify_result(self.controller, self.action, self.action_sha, self.observed)
        for field, value in (("action_sha256", "c"*64), ("pass_result", False),
                             ("mount_absent", False), ("test_exit", 1),
                             ("ledger", dict(ReservedBytes=0, AttemptedOps=0)),
                             ("source_objects", 1219), ("elapsed_seconds", 299.0)):
            with self.subTest(field=field), self.assertRaises(ValueError):
                audit.verify_result(dict(self.controller, **{field: value}), self.action,
                                    self.action_sha, self.observed)

    def test_memory_limit_events_are_retained_with_zero_oom(self):
        controller = copy.deepcopy(self.controller)
        controller["memory_events"]["max"] = 20
        audit.verify_result(controller, self.action, self.action_sha, self.observed)
        controller["memory_events"]["oom_kill"] = 1
        with self.assertRaisesRegex(ValueError, "memory events differ"):
            audit.verify_result(controller, self.action, self.action_sha, self.observed)

    def test_sample_cannot_exceed_kernel_peak(self):
        controller = copy.deepcopy(self.controller)
        controller["sampled_cgroup_memory"]["largest_current_sample"]["current_bytes"] = 1300000000
        with self.assertRaisesRegex(ValueError, "memory sample differs"):
            audit.verify_result(controller, self.action, self.action_sha, self.observed)

    def test_action_cannot_select_an_unreviewed_python_controller(self):
        with tempfile.TemporaryDirectory() as tmp:
            tools = Path(tmp)
            script = tools / "live-run.py"
            script.write_bytes(b'raise RuntimeError("unsealed controller executed")\n')
            with self.assertRaisesRegex(ValueError, "controller seal differs"):
                audit.load_controller(tools, dict(controller_sha256=audit.sha(script)))


if __name__ == "__main__":
    unittest.main()
