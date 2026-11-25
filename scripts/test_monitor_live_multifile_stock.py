"""Read-only guard and completed/live evidence tests for v148 monitor."""
import json
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch

import monitor_live_multifile_stock as monitor

NONCE = "1d1a018923e34d00"
NAME = "go-sberdisk-fresh384-multifile-" + NONCE
SCOPE = "/_go_sberdisk_rwtest_v148multifile_" + NONCE


def action():
    return {
        "container": NAME,
        "scope": SCOPE,
        "volume": NAME + "-data",
        "exact_finals": monitor.EXPECTED.copy(),
        "payload_limit": monitor.MAX,
        "block_bytes": 2 << 20,
        "stage_bytes_per_file": 96 << 20,
        "total_stage_bytes": 192 << 20,
        "memory_limit": 2 << 30,
        "cpus": 2,
        "only_new_scope_writes": True,
        "delete_or_purge": False,
        "prior_single_file_outcome_preserved": True,
        "build": {"commit": monitor.BUILD},
    }


def ledger():
    return json.dumps({
        "Version": 1, "Scope": SCOPE,
        "MaximumBytes": monitor.MAX,
        "ReservedBytes": 1675624427,
        "AttemptedOps": 555,
    }).encode()


class MonitorTest(unittest.TestCase):
    def setUp(self):
        self.temp = tempfile.TemporaryDirectory()
        self.addCleanup(self.temp.cleanup)
        self.root = Path(self.temp.name)
        self.path = self.root / "action.json"
        self.path.write_text(json.dumps(action()), encoding="utf-8")
        (self.root / "stock.log").write_text(
            "=== RUN TestLargeOrdinaryMultifileStockRealProvider\n"
            "LARGE_MULTIFILE_STOCK_CALLBACK_ENTERED\n", encoding="utf-8")

    def test_rejects_any_unreviewed_scope_budget_or_mutation(self):
        for field, value in (
            ("scope", "/_go_sberdisk_rwtest_v148multifile_other"),
            ("container", "go-sberdisk-fresh384-multifile-evil"),
            ("volume", "unrelated"),
            ("exact_finals", {}),
            ("payload_limit", monitor.MAX + 1),
            ("block_bytes", 4 << 20),
            ("stage_bytes_per_file", 128 << 20),
            ("total_stage_bytes", 194 << 20),
            ("memory_limit", 3 << 30),
            ("cpus", 4),
            ("only_new_scope_writes", False),
            ("delete_or_purge", True),
            ("prior_single_file_outcome_preserved", False),
            ("build", {"commit": "unreviewed"}),
        ):
            with self.subTest(field=field):
                a = action()
                a[field] = value
                with self.assertRaises(ValueError):
                    monitor.validate_action(a)

    def test_running_reads_counters_without_mutation_or_false_pass(self):
        invoked = []
        def fake_docker(*parts):
            invoked.append(parts)
            if parts[0] == "inspect":
                return b'{"Status":"running","OOMKilled":false}'
            if parts[-1].endswith("/state/transfer-budget.json"):
                return ledger()
            if parts[-1] == "/sys/fs/cgroup/memory.events":
                return b"max 0\noom 0\noom_kill 0\n"
            if parts[-1] == "/sys/fs/cgroup/memory.current":
                return b"237973504\n"
            if parts[:4] == ("exec", NAME, "find", monitor.BASE + "/journal/."):
                return b"".join(f"{n}.upload-owned\0".encode() for n in range(107)) + b"source.pending\0"
            if parts[:4] == ("exec", NAME, "find", monitor.BASE + "/queue/."):
                return b"complete.job\0"
            self.fail("Unexpected Docker operation")
        with patch.object(monitor, "docker", side_effect=fake_docker):
            result = monitor.inspect(self.path)
        self.assertEqual(result["controller_passed"], None)
        self.assertEqual(result["expected_final_bytes"], 402653200)
        self.assertEqual(result["owned_upload_receipts"], 107)
        self.assertEqual(result["sdk_pending_markers"], 1)
        self.assertEqual(result["queue_jobs"], 1)
        self.assertFalse(result["queue_drained"])
        self.assertTrue(result["torrent_callback_entered"])
        self.assertEqual(result["ledger"]["reserved_bytes"], 1675624427)
        for parts in invoked:
            self.assertEqual(parts[0], "inspect" if parts[0] == "inspect" else "exec")
            self.assertNotIn("rm", parts)
            self.assertNotIn("stop", parts)

    def test_drained_queue_during_final_audit_does_not_imply_pass(self):
        # Regression: the real owner publishes two finals and removes its
        # queue job before the stock harness finishes cold SHA review.
        for jobs, valid in ((0, True), (1, True), (2, False)):
            with self.subTest(jobs=jobs):
                def fake(*parts):
                    if parts[0] == "inspect":
                        return b'{"Status":"running","OOMKilled":false}'
                    if parts[-1].endswith("/state/transfer-budget.json"):
                        return ledger()
                    if parts[-1] == "/sys/fs/cgroup/memory.events":
                        return b"max 0\noom 0\noom_kill 0\n"
                    if parts[-1] == "/sys/fs/cgroup/memory.current":
                        return b"42323968\n"
                    if parts[3] == monitor.BASE + "/journal/.":
                        return b"".join(f"{n}.upload-owned\0".encode() for n in range(108))
                    return b"".join(f"{n}.job\0".encode() for n in range(jobs))
                with patch.object(monitor, "docker", side_effect=fake):
                    if not valid:
                        with self.assertRaises(ValueError):
                            monitor.inspect(self.path)
                    else:
                        report = monitor.inspect(self.path)
                        self.assertIsNone(report["controller_passed"])
                        self.assertEqual(report["queue_jobs"], jobs)
                        self.assertEqual(report["queue_drained"], jobs == 0)
                        self.assertEqual(report["sdk_pending_markers"], 0)

    def test_corrupt_runtime_counts_fail_closed(self):
        def fake(*parts):
            if parts[0] == "inspect":
                return b'{"Status":"running","OOMKilled":false}'
            if parts[-1].endswith("/state/transfer-budget.json"):
                return ledger()
            if parts[-1] == "/sys/fs/cgroup/memory.events":
                return b"max 0\noom 0\noom_kill 0\n"
            if parts[-1] == "/sys/fs/cgroup/memory.current":
                return b"123\n"
            if parts[3] == monitor.BASE + "/journal/.":
                return b"first.pending\0second.pending\0third.pending\0"
            return b"complete.job\0"
        with patch.object(monitor, "docker", side_effect=fake):
            with self.assertRaisesRegex(ValueError, "unexpected queue or SDK pending"):
                monitor.inspect(self.path)

    def test_finished_pass_requires_exact_final_and_clean_pending(self):
        result = {
            "passed": True, "exit": 0, "runtime": "exited",
            "oom": False, "helpers_terminal": True, "mount_absent": True,
            "jwt_discarded": True, "snapshot_copied": True,
            "final_bytes": 402653200, "exact_finals": True,
            "cold_ranges": 6, "source_objects": 107,
            "peak_memory_bytes": 512 << 20,
        }
        snapshot = self.root / "snapshot"
        (snapshot / "state").mkdir(parents=True)
        (snapshot / "journal").mkdir()
        for i in range(109):
            (snapshot / "journal" / f"{i}.upload-owned").write_text("owned")
        (snapshot / "state/transfer-budget.json").write_bytes(ledger())
        (self.root / "result.json").write_text(json.dumps(result), encoding="utf-8")
        with patch.object(monitor, "docker", return_value=b'{"Status":"exited","OOMKilled":false}'):
            report = monitor.inspect(self.path)
        self.assertTrue(report["controller_passed"])
        self.assertEqual(report["sdk_pending_markers"], 0)
        (snapshot / "journal"/"x.pending").write_text("retained")
        with patch.object(monitor, "docker", return_value=b'{"Status":"exited","OOMKilled":false}'):
            with self.assertRaises(ValueError):
                monitor.inspect(self.path)

    def test_failed_controller_never_becomes_pass(self):
        (self.root / "result.json").write_text(
            json.dumps({"passed": False, "exit": 1, "runtime": "exited", "oom": False}),
            encoding="utf-8")
        with patch.object(monitor, "docker", side_effect=RuntimeError("unavailable")):
            report = monitor.inspect(self.path)
        self.assertIs(report["controller_passed"], False)
        self.assertEqual(report["runtime_source"], "retained_controller")


if __name__ == "__main__":
    unittest.main()
