import copy
import json
from pathlib import Path
import shutil
import tempfile
import unittest
from unittest import mock

import audit_native_shared_staging as audit
import seal_native_shared_action as sealer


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


class SharedStagingAdmissionTest(unittest.TestCase):
    def setUp(self):
        root = Path(self.enterContext(tempfile.TemporaryDirectory()))
        self.parent = root / "state"
        self.parent.mkdir()
        self.tools = root / "tools"
        self.tools.mkdir()
        self.review_path = root / "artifact-review.json"
        binaries = {}
        for name in ("owner", "lifecycle.test"):
            path = self.tools / name
            path.write_bytes(name.encode())
            binaries[name] = audit.sha(path)
        self.scope = "/_go_sberdisk_rwtest_shareden_" + "1"*16
        self.put(self.review_path, dict(prepared_only=True, preflight_pending=True,
                 dispatch_authorized=False, controller_sha256=audit.QUOTA_HANDOFF_CONTROLLER,
                 parent=str(self.parent), scope=self.scope, quota_minimum_bytes=24_000_000_000,
                 binary_hashes=binaries))
        self.attempt = root / "preflight-attempt-q9AiVh31"
        self.attempt.mkdir()
        (self.attempt / "exit").write_bytes(b"0\n")
        self.preflight = self.attempt / "provider-preflight.json"
        self.handoff = self.attempt / "handoff.json"
        self.receipt = self.attempt / "receipt.json"
        self.put(self.preflight, dict(scope=self.scope, scope_absent=True, profile_reachable=True,
                                      cloud_mutations=0, available_bytes=24_000_000_000))
        self.unit = "sberdav-one-owner-live1g-" + "2"*16 + ".service"
        self.invocation, self.action_sha = "3"*32, "4"*64
        self.put(self.handoff, dict(unit=self.unit, invocation=self.invocation, action_sha256=self.action_sha,
                                    controller_sha256="5"*64, local_quota_window_clear=True))
        self.record_receipt()
        self.args = dict(review_sha=audit.sha(self.review_path), receipt_sha=audit.sha(self.receipt),
                         predecessor_unit=self.unit, predecessor_invocation=self.invocation,
                         predecessor_action_sha=self.action_sha)

    def put(self, path, value):
        path.write_text(json.dumps(value), encoding="utf-8")

    def record_receipt(self):
        self.put(self.receipt, dict(attempt=self.attempt.name, preflight_sha256=audit.sha(self.preflight),
                                    handoff_sha256=audit.sha(self.handoff)))

    def seal(self, **overrides):
        return sealer.seal(self.review_path, self.attempt, **dict(self.args, **overrides))

    def test_exact_attempt_is_required_by_the_terminal_auditor(self):
        action = self.seal()
        self.assertNotIn("prepared_only", action)
        self.assertEqual(action["quota_admission_sha256"], self.args["receipt_sha"])
        shutil.copyfile(self.preflight, self.parent / "preflight.json")
        shutil.copyfile(self.handoff, self.parent / "quota-handoff.json")
        shutil.copyfile(self.receipt, self.parent / "quota-admission.json")
        runner = {"verify_action": mock.Mock()}
        with mock.patch.object(audit, "load_controller", return_value=runner):
            self.assertIs(audit.verify_inputs(self.parent, self.tools, action), runner)
            (self.parent / "quota-handoff.json").unlink()
            with self.assertRaisesRegex(ValueError, "missing or unsafe admission report"):
                audit.verify_inputs(self.parent, self.tools, action)

    def test_rejects_valid_provider_report_from_different_attempt(self):
        preflight = audit.read(self.preflight)
        self.put(self.preflight, dict(preflight, available_bytes=preflight["available_bytes"]+1))
        with self.assertRaisesRegex(ValueError, "admission report SHA-256 differs"):
            self.seal()

    def test_retained_quota_controller_binds_the_original_review(self):
        quota = self.parent / "prior-quota.json"
        self.put(quota, {"available_bytes": 24_000_000_000})
        shutil.copyfile(self.preflight, self.parent / "preflight.json")
        action = audit.read(self.review_path)
        for field in ("prepared_only", "preflight_pending", "dispatch_authorized"):
            del action[field]
        action.update(controller_sha256=audit.RETAINED_QUOTA_CONTROLLER,
                      prior_quota_sha256=audit.sha(quota), preflight_sha256=audit.sha(self.preflight))
        runner = {"verify_action": mock.Mock(), "verify_prior_quota": mock.Mock()}
        with (mock.patch.object(audit, "load_controller", return_value=runner),
              mock.patch.object(audit, "RETAINED_QUOTA_REVIEW", audit.sha(quota))):
            self.assertIs(audit.verify_inputs(self.parent, self.tools, action), runner)
            runner["verify_prior_quota"].assert_called_once_with(audit.read(self.preflight), audit.read(quota))
            with self.assertRaisesRegex(ValueError, "prior quota review seal differs"):
                audit.verify_inputs(self.parent, self.tools, dict(action, prior_quota_sha256="b"*64))
            self.put(quota, {"available_bytes": 24_000_000_001})
            with self.assertRaisesRegex(ValueError, "admission report SHA-256 differs"):
                audit.verify_inputs(self.parent, self.tools, action)

    def test_rejects_another_predecessor_and_unsuccessful_preflight(self):
        with self.assertRaisesRegex(ValueError, "another predecessor"):
            self.seal(predecessor_invocation="6"*32)
        (self.attempt / "exit").write_bytes(b"1\n")
        with self.assertRaisesRegex(ValueError, "did not finish successfully"):
            self.seal()

    def test_receipt_must_be_for_this_directory(self):
        receipt = audit.read(self.receipt)
        self.put(self.receipt, dict(receipt, attempt="preflight-attempt-B2sPjLsj"))
        with self.assertRaisesRegex(ValueError, "from another attempt"):
            self.seal(receipt_sha=audit.sha(self.receipt))

    def test_rejects_quota_below_the_reviewed_minimum(self):
        self.put(self.preflight, dict(audit.read(self.preflight), available_bytes=23_999_999_999))
        self.record_receipt()
        with self.assertRaisesRegex(ValueError, "live scope or quota proof differs"):
            self.seal(receipt_sha=audit.sha(self.receipt))

    def test_accounted_failure_requires_a_matching_fresh_quote_with_headroom(self):
        baseline = 25_073_741_787
        handoff = audit.read(self.handoff)
        handoff["accounted_failure"] = dict(available_bytes=baseline, unresolved_bytes=1073741787,
                                            review_sha256="7"*64)
        self.put(self.handoff, handoff)
        preflight = audit.read(self.preflight)
        self.put(self.preflight, dict(preflight, available_bytes=baseline))
        self.record_receipt()
        self.seal(receipt_sha=audit.sha(self.receipt))
        self.put(self.preflight, dict(preflight, available_bytes=baseline+1))
        self.record_receipt()
        with self.assertRaisesRegex(ValueError, "fresh quota differs or lacks headroom"):
            self.seal(receipt_sha=audit.sha(self.receipt))
        handoff["accounted_failure"]["available_bytes"] = baseline - 1
        self.put(self.handoff, handoff)
        self.put(self.preflight, dict(preflight, available_bytes=baseline-1))
        self.record_receipt()
        with self.assertRaisesRegex(ValueError, "fresh quota differs or lacks headroom"):
            self.seal(receipt_sha=audit.sha(self.receipt))


if __name__ == "__main__":
    unittest.main()
