"""Fail-closed tests for the read-only, local Transmission monitor."""

import json
from pathlib import Path
from tempfile import TemporaryDirectory
import unittest
from unittest.mock import patch

import monitor_live_large_stock as monitor


NONCE = "3f139fb929214a43"
NAME = "go-sberdisk-fresh1024-" + NONCE
SCOPE = "/_go_sberdisk_rwtest_v147large_" + NONCE
ACTION = {
    "container": NAME, "scope": SCOPE,
    "expected_bytes": (1 << 30)-37,
    "cumulative_payload_limit_bytes": 24_000_000_000,
    "cloud_mutations": "test-sandbox uploads only; no GC or permanent purge",
}
SHARED = {
    "container": "go-sberdisk-two-stock-live-" + NONCE,
    "scope": "/_go_sberdisk_rwtest_v149shared_" + NONCE,
    "exact_finals": {"files/alpha.bin": (112 << 20) + 17, "files/beta.bin": (120 << 20) - 29},
    "payload_limit": 6_000_000_000, "only_new_scope_writes": True, "delete_or_purge": False,
}
MULTIFILE = {
    "container": "go-sberdisk-fresh384-multifile-" + NONCE,
    "scope": "/_go_sberdisk_rwtest_v148multifile_" + NONCE,
    "exact_finals": {"files/large-bundle/alpha.bin": (160 << 20) - 37,
                      "files/large-bundle/nested/beta.bin": (224 << 20) + 53},
    "payload_limit": 12_000_000_000, "only_new_scope_writes": True, "delete_or_purge": False,
}


class MonitorLargeStockTests(unittest.TestCase):
    def test_progress_last_value_without_modifying_log(self):
        data = b"Progress: 12.1%\rProgress: 20.4%\rProgress: 21.0%"
        self.assertEqual(monitor.parse_progress(data), 21.0)
        self.assertIsNone(monitor.parse_progress(b"torrent just started"))
        with self.assertRaises(ValueError):
            monitor.parse_progress(b"Progress: 101%")

    def test_ledger_is_cumulative_and_bounded(self):
        raw = json.dumps({
            "Scope": SCOPE, "MaximumBytes": 24_000_000_000,
            "ReservedBytes": 2_097_152, "AttemptedOps": 1,
        }).encode()
        result = monitor.parse_ledger(raw, SCOPE, 24_000_000_000)
        self.assertEqual(result["remaining_bytes"], 24_000_000_000-2_097_152)
        with self.assertRaises(ValueError):
            monitor.parse_ledger(raw, SCOPE + "other", 24_000_000_000)
        with self.assertRaises(ValueError):
            monitor.parse_ledger(raw, SCOPE, 20_000_000_000)

    def test_budget_overflow_or_malformed_values_refused(self):
        for wrong in (-1, 24_000_000_001, True, "1"):
            raw = json.dumps({"Scope": SCOPE, "MaximumBytes": 24_000_000_000,
                              "ReservedBytes": wrong, "AttemptedOps": 1}).encode()
            with self.assertRaises(ValueError):
                monitor.parse_ledger(raw, SCOPE, 24_000_000_000)

    def test_oom_events_are_explicit(self):
        events = monitor.parse_events(b"low 0\nhigh 0\nmax 17\noom 0\noom_kill 0\n")
        self.assertEqual(events, {"max": 17, "oom": 0, "oom_kill": 0})
        for incomplete in (b"", b"max 0\noom 0\n", b"max 0\noom 1\noom 0\noom_kill 0\n",
                           b"max 0\noom -1\noom_kill 0\n"):
            with self.subTest(incomplete=incomplete), self.assertRaises(ValueError):
                monitor.parse_events(incomplete)

    def test_action_rejects_other_scope_and_mutation_policy(self):
        profile = monitor.validate_action(ACTION)
        self.assertEqual((profile.container, profile.scope), (NAME, SCOPE))
        for changes in (
            {"scope": "/_go_sberdisk_rwtest_v147large_1111111111111111"},
            {"cloud_mutations": "purge"},
            {"cumulative_payload_limit_bytes": 100_000_000_000},
            {"container": "unrelated"},
        ):
            with self.subTest(changes=changes):
                with self.assertRaises(ValueError):
                    monitor.validate_action(dict(ACTION, **changes))

    def test_256_mib_requires_its_original_scope_and_budget(self):
        small = dict(ACTION, container="go-sberdisk-fresh256-" + NONCE,
                     scope="/_go_sberdisk_rwtest_v142large_" + NONCE,
                     expected_bytes=(256 << 20) - 37, cumulative_payload_limit_bytes=6_000_000_000)
        profile = monitor.validate_action(small)
        self.assertEqual((profile.container, profile.scope), (small["container"], small["scope"]))
        for field in ("scope", "expected_bytes", "cumulative_payload_limit_bytes"):
            with self.assertRaises(ValueError):
                monitor.validate_action(dict(small, **{field: ACTION[field]}))

    def test_512_mib_strictly_matches_v145_and_12gb_budget(self):
        half = dict(
            ACTION,
            container="go-sberdisk-fresh512-" + NONCE,
            scope="/_go_sberdisk_rwtest_v145large_" + NONCE,
            expected_bytes=(512 << 20) - 37,
            cumulative_payload_limit_bytes=12_000_000_000,
        )
        profile = monitor.validate_action(half)
        self.assertEqual((profile.container, profile.scope), (half["container"], half["scope"]))
        for field in ("scope", "expected_bytes", "cumulative_payload_limit_bytes"):
            with self.subTest(field=field):
                with self.assertRaises(ValueError):
                    monitor.validate_action(dict(half, **{field: ACTION[field]}))
        for field, value in (
            ("scope", "/_go_sberdisk_rwtest_v145large_ffffffffffffffff"),
            ("container", "go-sberdisk-fresh512-ffffffffffffffff"),
            ("cloud_mutations", "permanent purge"),
        ):
            with self.subTest(field=field):
                with self.assertRaises(ValueError):
                    monitor.validate_action(dict(half, **{field: value}))

    def test_multi_profiles_require_exact_scope_outputs_and_policy(self):
        for action, other, expected_bytes in ((SHARED, MULTIFILE, 243269620), (MULTIFILE, SHARED, 402653200)):
            profile = monitor.validate_action(action)
            self.assertEqual(profile.provider_bytes, expected_bytes)
            self.assertEqual(profile.snapshot_dir, "snapshot")
            for field in ("scope", "payload_limit", "exact_finals"):
                with self.subTest(container=action["container"], field=field):
                    with self.assertRaises(ValueError):
                        monitor.validate_action(dict(action, **{field: other[field]}))
            for change in ({"delete_or_purge": True}, {"only_new_scope_writes": False}, {"delete_or_purge": 0}):
                with self.subTest(container=action["container"], change=change):
                    with self.assertRaises(ValueError):
                        monitor.validate_action(dict(action, **change))

    def test_shared_staging_reads_both_client_logs_and_fixed_journal(self):
        root = "/data/shared-staging-stock"
        name = SHARED["container"]
        contents = {
            ("inspect", "--format", "{{json .State}}", name): b'{"Status":"running","OOMKilled":false}',
            ("exec", name, "tail", "-c", "4096", root + "/alpha.bin/stock.log"): b"Progress: 77.1%",
            ("exec", name, "tail", "-c", "4096", root + "/beta.bin/stock.log"): b"Progress: 54.3%",
            ("exec", name, "cat", root + "/state/transfer-budget.json"): json.dumps({
                "Scope": SHARED["scope"], "MaximumBytes": SHARED["payload_limit"],
                "ReservedBytes": 4194304, "AttemptedOps": 2,
            }).encode(),
            ("exec", name, "cat", "/sys/fs/cgroup/memory.events"): b"max 0\noom 0\noom_kill 0\n",
            ("exec", name, "cat", "/sys/fs/cgroup/memory.current"): b"198000000\n",
            ("exec", name, "find", root + "/journal/.", "-maxdepth", "1", "-type", "f", "-printf", "%f\\0"):
                b"first.upload-owned\0second.upload-owned\0third.pending\0binding.json\0",
        }

        with TemporaryDirectory() as tmp:
            action_path = Path(tmp) / "action.json"
            action_path.write_text(json.dumps(SHARED), encoding="utf-8")
            with patch.object(monitor, "docker", side_effect=lambda *args: contents[args]):
                report = monitor.monitor(action_path)
            self.assertEqual(report["transmission_progress_pct_by_client"], {"alpha.bin": 77.1, "beta.bin": 54.3})
            self.assertEqual(report["source_or_final_upload_receipts"], 2)
            self.assertEqual(report["sdk_pending_markers"], 1)

    def test_running_status_reads_only_fixed_metadata(self):
        with TemporaryDirectory() as tmp:
            action = Path(tmp) / "action.json"
            action.write_text(json.dumps(ACTION), encoding="utf-8")
            (Path(tmp) / "stock.log").write_bytes(b"=== RUN   TestLargeOrdinaryStock1GiBRealProvider")
            def fake_docker(*args):
                if args[:2] == ("inspect", "--format"):
                    return json.dumps({"Status": "running", "OOMKilled": False}).encode()
                if args[:3] == ("exec", NAME, "cat"):
                    path = args[3]
                    if path.endswith("transfer-budget.json"):
                        return json.dumps({"Scope": SCOPE, "MaximumBytes": 24_000_000_000,
                                           "ReservedBytes": 20_971_520, "AttemptedOps": 10}).encode()
                    if path.endswith("memory.events"):
                        return b"max 0\noom 0\noom_kill 0\n"
                    if path.endswith("memory.current"):
                        return b"200000000\n"
                if args[:3] == ("exec", NAME, "tail"):
                    return b"Progress: 19.9%\rProgress: 20.4%"
                if args[:4] == ("exec", NAME, "find", "/data/large-ordinary/journal/."):
                    return b"a.upload-owned\0b.upload-owned\0c.upload-owned\0d.pending\0"
                raise AssertionError(f"unexpected Docker command: {args}")
            with patch.object(monitor, "docker", side_effect=fake_docker):
                report = monitor.monitor(action)
            self.assertEqual(report["ledger"]["reserved_bytes"], 20_971_520)
            self.assertEqual(report["transmission_progress_pct"], 20.4)
            self.assertEqual(report["source_or_final_upload_receipts"], 3)
            self.assertEqual(report["sdk_pending_markers"], 1)
            self.assertEqual(report["memory_events"]["oom_kill"], 0)

            def missing_journal(*args):
                if args[:3] == ("exec", NAME, "find"):
                    raise RuntimeError("required journal path unavailable")
                return fake_docker(*args)

            with patch.object(monitor, "docker", side_effect=missing_journal):
                with self.assertRaisesRegex(RuntimeError, "journal path unavailable"):
                    monitor.monitor(action)

    def test_finished_status_never_claims_pass_without_result(self):
        with TemporaryDirectory() as tmp:
            action = Path(tmp) / "action.json"
            action.write_text(json.dumps(ACTION), encoding="utf-8")
            with patch.object(monitor, "docker", return_value=b'{"Status":"exited","OOMKilled":false}'):
                report = monitor.monitor(action)
            self.assertNotIn("finished_controller_pass", report)
            for malformed in (b'{"Status":"exited"}', b'{"Status":"exited","OOMKilled":0}'):
                with patch.object(monitor, "docker", return_value=malformed):
                    with self.assertRaisesRegex(ValueError, "OOM status"):
                        monitor.monitor(action)

    def test_finished_reads_local_snapshot_without_exec(self):
        with TemporaryDirectory() as tmp:
            work = Path(tmp)
            action = work / "action.json"
            action.write_text(json.dumps(ACTION), encoding="utf-8")
            (work / "result.json").write_text(json.dumps({
                "passed": False, "exit": 1, "snapshot_copied": True,
                "runtime": "exited", "oom": False,
                "mount_absent": True, "peak_memory_bytes": 337_166_336,
            }), encoding="utf-8")
            snapshot = work / "state"
            for child in ("stock", "state", "journal"):
                (snapshot / child).mkdir(parents=True)
            (snapshot / "stock/stock.log").write_bytes(b"Progress: 49.9%\rProgress: 50.8%")
            ledger = snapshot / "state/transfer-budget.json"
            row = {"Scope": SCOPE, "MaximumBytes": 24_000_000_000,
                   "ReservedBytes": 1_652_555_776, "AttemptedOps": 788}
            ledger.write_text(json.dumps(row), encoding="utf-8")
            for name in ("abc.upload-owned", "def.upload-owned", "def.pending", "binding.json"):
                (snapshot / "journal" / name).touch()
            with patch.object(monitor, "docker", return_value=b'{"Status":"exited","OOMKilled":false}') as docker:
                report = monitor.monitor(action)
                docker.assert_called_once_with("inspect", "--format", "{{json .State}}", NAME)
            with patch.object(monitor, "docker", side_effect=RuntimeError):
                retained = monitor.monitor(action)
                self.assertEqual(retained, dict(report, runtime_source="retained_controller"))
                ledger.write_text(json.dumps(dict(row, Scope=SCOPE + "foreign")), encoding="utf-8")
                with self.assertRaises(ValueError):
                    monitor.monitor(action)
            self.assertFalse(report["finished_controller_pass"])
            self.assertEqual(report["test_exit"], 1)
            self.assertEqual(report["transmission_progress_pct"], 50.8)
            self.assertEqual(report["ledger"]["attempted_ops"], 788)
            self.assertEqual(report["source_or_final_upload_receipts"], 2)
            self.assertEqual(report["sdk_pending_markers"], 1)
            self.assertTrue(report["mount_absent"])


if __name__ == "__main__":
    unittest.main()
