import json
from pathlib import Path, PurePosixPath
import tempfile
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

    def test_completed_quota_requires_a_bound_successful_invocation(self):
        quota = dict(available_bytes=25_000_000_000, unresolved_bytes=1073741787,
                     review_sha256="7"*64, inventory_sha256="8"*64)
        seals = (quota["review_sha256"], quota["inventory_sha256"])
        with mock.patch.object(review, "review_completed_quota", return_value=quota) as verify:
            result = review.check_quota_window(self.parent, self.action_sha, self.invocation, completed_review=seals)
            self.assertEqual(result["completed_quota"], quota)
            verify.assert_called_once_with(self.parent, self.parent/"large-automatic-lifecycle", self.plan,
                                           self.action_sha, self.invocation, *seals)
            self.controller.update(pass_result=False, test_exit=1)
            with mock.patch.object(review, "verify_terminal_unit", return_value=dict(success=False, controller_bound=True)):
                with self.assertRaisesRegex(ValueError, "separate quota disposition"):
                    review.check_quota_window(self.parent, self.action_sha, self.invocation, completed_review=seals)
            self.assertEqual(verify.call_count, 1)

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


    def test_failed_predecessor_requires_explicit_review(self):
        self.controller.update(pass_result=False, test_exit=1)
        proof = dict(success=False, controller_bound=True)
        with mock.patch.object(review, "verify_terminal_unit", return_value=proof):
            with self.assertRaisesRegex(ValueError, "separate quota disposition"):
                self.check()
            review_path = Path("quota-result.json")
            failure = dict(available_bytes=32_000_000_000, unresolved_bytes=1073741787, review_sha256="7"*64)
            with mock.patch.object(review, "review_failed_quota", return_value=failure) as verified:
                result = review.check_quota_window(self.parent, self.action_sha, self.invocation,
                                                   (review_path, failure["review_sha256"]))
                self.assertEqual(result["accounted_failure"], failure)
                verified.assert_called_once_with(self.parent, self.plan, self.controller, proof,
                                                 review_path, failure["review_sha256"])


class SharedQuotaWindowTest(unittest.TestCase):
    def setUp(self):
        self.parent = Path(self.enterContext(tempfile.TemporaryDirectory()))
        preflight = self.parent / "preflight.json"
        preflight.write_text(json.dumps(dict(available_bytes=32_000_000_000)), encoding="utf-8")
        action = self.parent / "action.json"
        action.write_text(json.dumps(dict(preflight_sha256=review.sha(preflight))), encoding="utf-8")
        self.action_sha, self.invocation = review.sha(action), "6"*32
        self.unit = "sberdav-shared-endurance-" + "7"*16 + ".service"
        self.audit = self.enterContext(mock.patch.object(review, "audit_shared_staging", return_value=dict(
            unit=self.unit, controller_result_sha256="8"*64, quota_used_delta=3_000_000_000)))
        self.writers = self.enterContext(mock.patch.object(review, "require_no_managed_writers"))

    def check(self):
        return review.check_shared_quota_window(self.parent, self.action_sha, self.invocation)

    def test_completed_shared_predecessor_supplies_expected_remaining_quota(self):
        result = self.check()
        self.assertEqual(result, dict(local_quota_window_clear=True, unit=self.unit, invocation=self.invocation,
                                      action_sha256=self.action_sha, controller_sha256="8"*64,
                                      preflight_available_bytes=32_000_000_000, retained_bytes=3_000_000_000,
                                      expected_available_bytes=29_000_000_000))
        self.audit.assert_called_once_with(self.parent, self.action_sha, self.invocation)
        self.assertEqual(self.writers.call_count, 2)

    def test_a_writer_refuses_admission_before_or_after_the_audit(self):
        err = ValueError("a managed provider writer still holds the quota window")
        self.writers.side_effect = err
        with self.assertRaisesRegex(ValueError, "still holds the quota window"):
            self.check()
        self.audit.assert_not_called()
        self.writers.side_effect = [None, err]
        with self.assertRaisesRegex(ValueError, "still holds the quota window"):
            self.check()
        self.audit.assert_called_once()

    def test_untrusted_or_changed_terminal_evidence_cannot_open_a_window(self):
        self.audit.return_value["quota_used_delta"] = 32_000_000_001
        with self.assertRaisesRegex(ValueError, "exceeds the shared predecessor quota baseline"):
            self.check()
        (self.parent / "preflight.json").write_text("{}", encoding="utf-8")
        with self.assertRaisesRegex(ValueError, "admission report SHA-256 differs"):
            self.check()


class FailedQuotaReviewTest(unittest.TestCase):
    def setUp(self):
        self.parent = Path(self.enterContext(tempfile.TemporaryDirectory()))
        base = self.parent / "large-automatic-lifecycle"
        base.mkdir()
        self.plan = dict(scope="/_go_sberdisk_rwtest_v151lifecycle_"+"1"*16, block_bytes=4<<20,
                         file_bytes=1073741787, max_source_objects=1024, expected_sha256="2"*64)
        self.controller = dict(ledger={"ReservedBytes": 15100000000}, action_sha256="3"*64)
        (base / "state").mkdir()
        self.put(base / "state" / "transfer-budget.json", self.controller["ledger"])
        self.proof = dict(success=False, controller_bound=True)
        self.source_bytes = 2 * self.plan["block_bytes"]
        source_proof = base / "prepublication-sources.json"
        self.put(source_proof, dict(sources=[{}, {}], source_bytes=self.source_bytes,
                                    sha256=self.plan["expected_sha256"]))
        self.put(self.parent / "terminal-review.json", dict(
            journal_proof=self.proof, controller_result=self.controller, mount_absent=True,
            cgroup_absent=True, source_refs=2, source_receipts_proved_locally=2,
            sdk_upload_receipts=2, sdk_pending=1, final_present=True, gc_transactions=0,
            purge_transactions=0, action_sha256=self.controller["action_sha256"],
            ledger=self.controller["ledger"], scope=self.plan["scope"]))
        available = 32_000_000_000
        prior = available + self.source_bytes
        self.put(self.parent / "preflight-v3.json", dict(scope=self.plan["scope"], available_bytes=prior))
        quota = dict(AvailableBytes=available, TotalBytes=prior, UsedBytes=self.source_bytes)
        self.path = self.parent / "provider-result.json"
        self.observation = dict(scope=self.plan["scope"], terminal_source_proof_sha256=review.sha(source_proof),
                                sources_identity_size_matched=2, retained_source_bytes=self.source_bytes,
                                whole_empty_final_listings=2, final_folder_id=10, unresolved_final_bytes=self.plan["file_bytes"],
                                unknown_post_replay=False, logical_metadata_gets=7, mutations=0, payload_bytes=0,
                                quota_before=quota, quota_after=quota, quota_stable=True,
                                source_bytes_explain_initial_drift=True, prior_available_bytes=prior,
                                prior_available_decrease=self.source_bytes)

    def put(self, path, value):
        path.write_text(json.dumps(value), encoding="utf-8")

    def verify(self, **overrides):
        self.put(self.path, dict(self.observation, **overrides))
        return review.review_failed_quota(self.parent, self.plan, self.controller, self.proof,
                                          self.path, review.sha(self.path))

    def test_requires_exact_retained_bytes_and_no_changes(self):
        self.assertEqual(self.verify()["available_bytes"], 32_000_000_000)
        for overrides in (dict(prior_available_decrease=0), dict(quota_stable=False),
                          dict(whole_empty_final_listings=1), dict(payload_bytes=1),
                          dict(terminal_source_proof_sha256="5"*64)):
            with self.subTest(**overrides), self.assertRaisesRegex(ValueError, "retained sources"):
                self.verify(**overrides)

    def test_keeps_the_older_unresolved_reserve_after_a_second_failure(self):
        self.plan["unresolved_predecessor_bytes"] = 1073741787
        self.assertEqual(self.verify()["unresolved_bytes"], 2 * self.plan["file_bytes"])


class CompletedQuotaReviewTest(unittest.TestCase):
    def test_uses_only_the_exact_snapshot_from_the_audited_inventory(self):
        with tempfile.TemporaryDirectory() as root:
            parent = Path(root)
            base = parent / "large-automatic-lifecycle"
            base.mkdir()
            after = base / "quota-after.json"
            available = 32_000_000_000
            after.write_text(json.dumps(dict(TotalBytes=available+1, UsedBytes=1, AvailableBytes=available)),
                             encoding="utf-8")
            inventory = parent / "terminal-inventory.json"
            inventory.write_text(json.dumps({"large-automatic-lifecycle/quota-after.json": dict(
                sha256=review.sha(after), bytes=after.stat().st_size)}), encoding="utf-8")
            inv_sha = review.sha(inventory)
            with mock.patch.object(review, "audit_one_owner", return_value=dict(
                    passed=True, quota_window_verified=True)) as audit:
                reserve = 1073741787
                args = (parent, base, dict(unresolved_predecessor_bytes=reserve), "2"*64, "3"*32, "4"*64, inv_sha)
                result = review.review_completed_quota(*args)
                self.assertEqual(result["available_bytes"], available)
                self.assertEqual(result["unresolved_bytes"], reserve)
                audit.assert_called_once_with(parent, action_sha="2"*64, invocation="3"*32,
                                              review_sha="4"*64, inventory_sha=inv_sha)
                after.write_bytes(b"{}")
                with self.assertRaisesRegex(ValueError, "SHA-256 differs"):
                    review.review_completed_quota(*args)
                audit.return_value["quota_window_verified"] = False
                with self.assertRaisesRegex(ValueError, "no verified quota"):
                    review.review_completed_quota(*args)


class FailedSharedQuotaReviewTest(unittest.TestCase):
    def test_terminal_failure_and_exact_read_only_observation_open_the_window(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            parent, observation = root / "state", root / "observation"
            base = parent / "shared-staging-stock"
            (base / "state").mkdir(parents=True)
            (observation / "request").mkdir(parents=True)
            (observation / "request/exit").write_bytes(b"0\n")
            suffix, invocation = "7"*16, "8"*32
            scope = "/_go_sberdisk_rwtest_shareden_" + suffix
            unit = "sberdav-shared-endurance-" + suffix + ".service"
            available, retained = 32_000_000_000, 4 << 20

            def put(path, data):
                path.write_bytes(json.dumps(data, sort_keys=True).encode())
                return review.sha(path)

            ledger = dict(Scope=scope, ReservedBytes=100, AttemptedOps=40)
            put(base / "state/transfer-budget.json", ledger)
            preflight_sha = put(parent / "preflight.json", dict(available_bytes=available))
            plan = dict(scope=scope, block_bytes=2<<20, source_commit="abc1234",
                        payload_ceiling=24_000_000_000, maximum_transfer_operations=50_000,
                        preflight_sha256=preflight_sha)
            action_sha = put(parent / "action.json", plan)
            controller = dict(pass_result=False, test_exit=1, mount_absent=True,
                              action_sha256=action_sha, source_commit=plan["source_commit"])
            controller_sha = put(parent / "controller-result.json", controller)
            inventory = {p.relative_to(parent).as_posix(): [p.stat().st_size, review.sha(p)]
                         for p in parent.rglob("*") if p.is_file()}
            inventory_sha = put(observation / "inventory.json", inventory)
            proof = dict(controller_bound=True, success=False)
            quota = dict(scope=scope, original_available_bytes=available, retained_bytes=retained)
            local_sha = put(observation / "local-audit.json", dict(
                quota, invocation=invocation, action_sha256=action_sha, terminal=proof,
                controller=controller, controller_sha256=controller_sha, local_inventory_files=len(inventory),
                inventory_sha256=inventory_sha, ledger=ledger, sdk_receipts=2, sdk_pending=0,
                expected_available_bytes=available-retained))
            objects_sha = put(observation / "objects.json", dict(
                quota, ids={"volume1": {"block1": 1}, "volume2": {"block2": 2}},
                inventory_sha256=inventory_sha))
            prepaid_sha = put(observation / "request/prepaid.json", dict(
                scope=scope, action_sha256=action_sha, invocation=invocation,
                retained_inventory_sha256=inventory_sha, cumulative_operations=72,
                cumulative_reserved_payload_bytes=100, objects_sha256=objects_sha,
                retained_ids=2, retained_bytes=retained, prepaid_metadata_operations=32,
                max_https_connections=32, prepaid_payload_bytes=0, unknown_post_replay=False,
                cloud_mutations_authorized=False))
            provider = dict(quota, retained_ids=2, recorded_available_bytes=available-retained,
                            quota_stable=True, no_final=True, plan_sha256=objects_sha,
                            listing_pages=4, verified_tls_connections=6, payload_bytes=0, cloud_mutations=0)
            proof_path = observation / "review.json"

            def check(**overrides):
                provider_sha = put(observation / "provider-result.json", dict(provider, **overrides))
                receipt_sha = put(proof_path, {"inventory.json": inventory_sha, "local-audit.json": local_sha,
                                               "objects.json": objects_sha, "request/prepaid.json": prepaid_sha,
                                               "provider-result.json": provider_sha})
                return review.check_shared_quota_window(parent, action_sha, invocation, (proof_path, receipt_sha))

            with mock.patch.object(review, "Path", side_effect=lambda p: parent if p.endswith("-live") else Path(p)), \
                    mock.patch.object(review, "terminal_state", return_value={"ActiveState": "inactive"}), \
                    mock.patch.object(review, "verify_shared_inputs"), mock.patch.object(review, "journal_bytes"), \
                    mock.patch.object(review, "verify_terminal_unit", return_value=proof), \
                    mock.patch.object(review, "require_no_managed_writers"):
                result = check()
                self.assertEqual(result["unit"], unit)
                self.assertEqual(result["expected_available_bytes"], available-retained)
                self.assertEqual(result["retained_quota_review_sha256"], review.sha(proof_path))
                for overrides in (dict(retained_ids=1), dict(payload_bytes=1), dict(no_final=False),
                                  dict(recorded_available_bytes=available), dict(listing_pages=2)):
                    with self.subTest(**overrides), self.assertRaisesRegex(ValueError, "provider observation"):
                        check(**overrides)
                (parent / "unexpected.json").write_bytes(b"{}")
                with self.assertRaisesRegex(ValueError, "inventory"):
                    check()


if __name__ == "__main__":
    unittest.main()
