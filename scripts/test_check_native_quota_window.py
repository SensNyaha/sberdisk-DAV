from fnmatch import fnmatchcase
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


class ThreeGiBQuotaWindowTest(unittest.TestCase):
    def setUp(self):
        self.parent = Path(self.enterContext(tempfile.TemporaryDirectory()))
        self.unit = "sberdav-v1-stock3gib-" + "7"*16 + "-live.service"
        action = self.parent / "action.json"
        action.write_text(json.dumps(dict(unit=self.unit.removesuffix(".service"),
                                          admitted_available_bytes=32_000_000_000)), encoding="utf-8")
        self.action_sha, self.invocation = review.sha(action), "6"*32
        self.proof = dict(unit=self.unit, invocation=self.invocation, action_sha256=self.action_sha,
                          controller_sha256="8"*64, success=True, passed=True, quota_window_verified=True,
                          quota_used_delta=7_000_000_000, final_available_bytes=25_000_000_000)
        self.audit = self.enterContext(mock.patch.object(review, "audit_native_three_gib", return_value=self.proof))

    def check(self):
        return review.check_three_gib_quota_window(self.parent, self.action_sha, self.invocation)

    def test_running_three_gib_writer_holds_the_quota_window(self):
        def systemctl(command, **_):
            return self.unit if any(fnmatchcase(self.unit, pattern) for pattern in command) else ""

        with mock.patch.object(review.subprocess, "check_output", side_effect=systemctl):
            with self.assertRaisesRegex(ValueError, "still holds the quota window"):
                self.check()
        self.audit.assert_not_called()

    def test_successful_terminal_audit_supplies_exact_remaining_quota(self):
        with mock.patch.object(review, "require_no_managed_writers") as writers:
            self.assertEqual(self.check(), dict(local_quota_window_clear=True, unit=self.unit,
                invocation=self.invocation, action_sha256=self.action_sha, controller_sha256="8"*64,
                preflight_available_bytes=32_000_000_000, retained_bytes=7_000_000_000,
                expected_available_bytes=25_000_000_000))
        self.assertEqual(writers.call_count, 2)
        self.audit.assert_called_once_with(self.parent, self.action_sha, self.invocation)

    def test_refuses_failed_or_changed_quota_audit(self):
        with mock.patch.object(review, "require_no_managed_writers"):
            for name, value in (("success", False), ("invocation", "0"*32),
                                ("final_available_bytes", 25_000_000_001)):
                with self.subTest(field=name), mock.patch.dict(self.proof, {name: value}):
                    with self.assertRaisesRegex(ValueError, "3 GiB quota differs"):
                        self.check()

    def test_explicit_failed_review_uses_separate_terminal_evidence(self):
        reports = (self.parent / "provider.json", "a"*64)
        expected = {"retained_quota_review_sha256": reports[1]}
        with mock.patch.object(review, "require_no_managed_writers") as writers, \
                mock.patch.object(review, "review_failed_three_gib", return_value=expected) as verify:
            self.assertEqual(review.check_three_gib_quota_window(self.parent, self.action_sha,
                                                                 self.invocation, reports), expected)
        self.assertEqual(writers.call_count, 2)
        verify.assert_called_once_with(self.parent, self.action_sha, self.invocation, *reports)
        self.audit.assert_not_called()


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
                reserve = review.SIZE + review.BLOCK
                args = (parent, base, dict(unresolved_predecessor_bytes=reserve), "2"*64, "3"*32, "4"*64, inv_sha)
                result = review.review_completed_quota(*args)
                self.assertEqual(result["available_bytes"], available)
                self.assertEqual(result["unresolved_bytes"], reserve)
                audit.assert_called_once_with(parent, action_sha="2"*64, invocation="3"*32,
                                              review_sha="4"*64, inventory_sha=inv_sha)
                oversized = (parent, base, dict(unresolved_predecessor_bytes=reserve+1), *args[3:])
                with self.assertRaisesRegex(ValueError, "invalid older unresolved quota reserve"):
                    review.review_completed_quota(*oversized)
                after.write_bytes(b"{}")
                with self.assertRaisesRegex(ValueError, "SHA-256 differs"):
                    review.review_completed_quota(*args)
                audit.return_value["quota_window_verified"] = False
                with self.assertRaisesRegex(ValueError, "no verified quota"):
                    review.review_completed_quota(*args)


class SourceOnlyQuotaReviewTest(unittest.TestCase):
    def setUp(self):
        self.root = Path(self.enterContext(tempfile.TemporaryDirectory())).resolve()
        self.parent = self.root / "original"
        self.base = self.parent / "large-automatic-lifecycle"
        self.attempt = self.root / "observer/attempt"
        self.result = self.attempt / "result.json"
        volume, scope = "1" * 32, "/_go_sberdisk_rwtest_v151lifecycle_" + "2" * 16
        self.reserve, block, available = 1073741787, 4 << 20, 32_000_000_000
        self.actor = dict(scope=scope, file_bytes=self.reserve, block_bytes=block, max_source_objects=1024,
                          unresolved_predecessor_bytes=self.reserve)
        self.proof = dict(success=False, invocation="3" * 32)
        ledger = dict(ReservedBytes=16_000_000_000, AttemptedOps=5702)
        self.controller = dict(ledger=ledger, action_sha256="4"*64, unknown_post_replay=False)
        self.put(self.base / "state/transfer-budget.json", ledger)
        self.put(self.base / "queue" / ("5"*40 + ".job"), dict(State="registered", Attempts=0))
        for name in ("cleanup-owned-policy.json", "owner-purge-policy.json"):
            self.put(self.base / "queue" / name, dict(Admissions=[]))
        (self.base / "stock").mkdir()
        for name in ("hook.entered", "hook.stopped", "hook.abort"):
            (self.base / "stock" / name).touch()
        self.journal = self.parent / "terminal-journal.jsonl"
        self.journal.write_bytes(b"synthetic terminal journal\n")
        sources, refs = [], []
        for file_id in (101, 102):
            key = f"chunkfs/{volume}/block-{file_id:012d}-gen-{file_id:020d}"
            sha = f"{file_id:064x}"
            path_digest = review.digest("sberdisk-sandbox-upload-v1\0" + scope + "\0" + scope + "/" + key)
            receipt = self.base / "journal" / f"{path_digest}-{file_id}.upload-owned"
            self.put(receipt, dict(version=1, pathDigest=path_digest, fileId=file_id,
                                   fileBytes=block, sourceSha256=sha))
            sources.append(dict(key=key, id=file_id, bytes=block, sha256=sha,
                                receipt_sha256=review.sha(receipt)))
            refs.append(dict(Key=key, SHA256=sha))
        self.manifest = self.base / "state/volumes" / volume / "manifest.json"
        self.put(self.manifest, dict(VolumeID=volume, BlockBytes=block, Size=self.actor["file_bytes"],
                                     Pending=None, Final=None, Blocks={"0": refs[0]}, Retired=[refs[1]], Records=[]))
        before = dict(TotalBytes=available+2*block, UsedBytes=0, AvailableBytes=available+2*block)
        quota = dict(TotalBytes=before["TotalBytes"], UsedBytes=2*block, AvailableBytes=available)
        self.put(self.base / "quota-before.json", before)
        front = self.parent / "preflight-v3.json"
        self.put(front, dict(scope=scope, available_bytes=before["AvailableBytes"]))
        self.actor["preflight_sha256"] = review.sha(front)
        inventory = self.parent / "terminal-inventory.json"
        self.put(inventory, {path.relative_to(self.parent).as_posix():
                             (dict(directory=True) if path.is_dir() else
                              dict(bytes=path.stat().st_size, sha256=review.sha(path)))
                             for path in self.parent.rglob("*")})
        terminal = self.parent / "terminal-review.json"
        self.put(terminal, dict(scope=scope, source_refs=2, source_receipts_proved_locally=2,
                                sdk_upload_receipts=2, sdk_pending=0, final_present=False, gc_transactions=0,
                                purge_transactions=0, action_sha256=self.controller["action_sha256"],
                                journal_proof=self.proof, controller_result=self.controller, mount_absent=True,
                                cgroup_absent=True, files=len(review.read(inventory)), ledger=ledger,
                                staged_records=0, terminal_journal_sha256=review.sha(self.journal)))
        self.plan = dict(version=1, scope=scope, volume=volume, invocation=self.proof["invocation"],
                         action_sha256=self.controller["action_sha256"], terminal_review_sha256=review.sha(terminal),
                         terminal_inventory_sha256=review.sha(inventory), manifest_sha256=review.sha(self.manifest),
                         sources=sources, source_bytes=2*block, original_quota=before, unresolved_predecessor_bytes=self.reserve,
                         maximum_logical_metadata_gets=16, maximum_https_connections=32, reserved_payload_bytes=0,
                         current_scope_mutations=0, new_mutations_allowed=False)
        self.put(self.attempt.parent / "metadata-only-plan.json", self.plan)
        seal = review.sha(self.attempt.parent / "metadata-only-plan.json")
        self.put(self.attempt / "prepaid.json", dict(scope=scope, reserved_payload_bytes=0, reserved_logical_operations=16,
                                                   maximum_https_connections=32, mutation_authorized=False, plan_sha256=seal))
        (self.attempt / "exit").write_bytes(b"0\n")
        self.observed = dict(scope=scope, source_only_plan_sha256=seal, source_parent_id=4, chunkfs_folder_id=3,
                             quota_before=quota, quota_after=quota, final_folder_id=0, root_observations=2,
                             final_listings_empty_or_absent=True, logical_metadata_gets=6, https_connections_attempted=1,
                             unknown_post_replay=False, mutations=0, payload_bytes=0,
                             sources=[dict(name=row["key"].rsplit("/", 1)[1], id=row["id"], bytes=row["bytes"])
                                      for row in sources])

    def put(self, path, value):
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_text(json.dumps(value), encoding="utf-8")

    def verify(self, **overrides):
        self.put(self.result, dict(self.observed, **overrides))
        return review.review_failed_quota(self.parent, self.actor, self.controller, self.proof,
                                          self.result, review.sha(self.result))

    def test_exact_source_only_proof_preserves_the_inherited_reserve(self):
        result = self.verify()
        self.assertEqual(result["available_bytes"], self.observed["quota_after"]["AvailableBytes"])
        self.assertEqual(result["unresolved_bytes"], self.reserve)
        self.assertEqual(self.verify(final_folder_id=25, logical_metadata_gets=8)["unresolved_bytes"], self.reserve)

    def test_refuses_changed_provider_sources_quota_and_limits(self):
        wrong_size = dict(self.observed["sources"][0], bytes=1)
        first = self.observed["quota_before"]
        second = dict(first, UsedBytes=first["UsedBytes"]+1, AvailableBytes=first["AvailableBytes"]-1)
        for overrides in (dict(sources=[wrong_size, self.observed["sources"][1]]),
                          dict(quota_after=second), dict(quota_before=second, quota_after=second),
                          dict(root_observations=1), dict(payload_bytes=1), dict(mutations=1),
                          dict(https_connections_attempted=33), dict(final_folder_id=25)):
            with self.subTest(**overrides), self.assertRaisesRegex(ValueError, "provider quota or observed sources differ"):
                self.verify(**overrides)

    def test_refuses_changes_to_sealed_actor_or_payment(self):
        prepaid = self.attempt / "prepaid.json"
        self.put(prepaid, dict(review.read(prepaid), reserved_logical_operations=17))
        with self.assertRaisesRegex(ValueError, "provider quota or observed sources differ"):
            self.verify()
        self.put(self.manifest, dict(review.read(self.manifest), Pending=dict(Key="unknown")))
        with self.assertRaisesRegex(ValueError, "snapshot inventory differs"):
            self.verify()

    def pending_block_fixture(self):
        scope, block = self.actor["scope"], self.actor["block_bytes"]
        self.actor["maximum_transfer_operations"] = 50000
        ledger = dict(self.controller["ledger"], Scope=scope, Version=1, MaximumBytes=64_000_000_000)
        self.controller["ledger"] = ledger
        self.put(self.base / "state/transfer-budget.json", ledger)
        carried = dict(ledger, ReservedBytes=ledger["ReservedBytes"]+2*(block+1), AttemptedOps=ledger["AttemptedOps"]+32)
        self.put(self.attempt / "budget/transfer-budget.json", carried)
        predecessor = self.attempt / "budget/predecessor.bin"
        predecessor.write_bytes(bytes(block))
        checksum = review.sha(predecessor)
        manifest = review.read(self.manifest)
        ref = manifest["Blocks"]["0"]
        ref["SHA256"] = checksum
        for path in (self.base / "journal").glob("*-101.upload-owned"):
            self.put(path, dict(review.read(path), sourceSha256=checksum))
        key = f"chunkfs/{manifest['VolumeID']}/block-{0:012d}-gen-{9:020d}"
        pending = dict(Block=0, Key=key, SHA256="c"*64)
        self.put(self.manifest, dict(manifest, Seq=8, Pending=pending, Records=[dict(Block=0, Length=64)]))
        pd = review.digest("sberdisk-sandbox-upload-v1\0"+scope+"\0"+scope+"/"+key)
        marker = self.base / "journal" / (pd+".pending")
        self.put(marker, dict(version=4, pathDigest=pd, expectedSize=block, sourceSha256=pending["SHA256"]))
        terminal = dict(review.read(self.parent/"terminal-review.json"), sdk_pending=1, ledger=ledger)
        self.enterContext(mock.patch.object(review, "verify_lifecycle_snapshot", return_value=(
            self.actor, terminal, self.controller, self.proof)))
        self.observed = dict(scope=scope, multipart_acknowledged=False, complete_absence_listings=2,
            pending_block=0, pending_observation=dict(status="not_visible", expectedSize=block, sourceSha256=pending["SHA256"]),
            ordinary_final_absent=True, retained_source_ids_matched_twice=2, reconstructed_sha256=pending["SHA256"],
            quota=self.observed["quota_after"], quota_stable=True, mutations=0, https_connections=19,
            predecessor_id=101, predecessor_sha256=checksum, staged_records=1, staged_bytes=64,
            inventory_sha256=review.sha(self.parent/"terminal-inventory.json"),
            ledger=dict({k:v for k,v in carried.items() if k != "Version"},
                        RemainingBytes=carried["MaximumBytes"]-carried["ReservedBytes"]))
        return marker

    def test_pending_block_quota_counts_only_confirmed_sources_and_reserves_unknown_block(self):
        self.pending_block_fixture()
        disposition = self.verify()
        self.assertEqual(disposition["available_bytes"], self.observed["quota"]["AvailableBytes"])
        self.assertEqual(disposition["retained_bytes"], 2*self.actor["block_bytes"])
        self.assertEqual(disposition["unresolved_bytes"], self.reserve+self.actor["block_bytes"])

    def test_pending_block_quota_refuses_acknowledgment_or_changed_observation(self):
        marker = self.pending_block_fixture()
        for override in (dict(complete_absence_listings=1), dict(predecessor_id=102), dict(mutations=1),
                         dict(ledger=dict(self.observed["ledger"], AttemptedOps=1)), dict(quota_stable=False)):
            with self.subTest(override=override), self.assertRaisesRegex(ValueError, "pending block .* differs|pending block observation does not match"):
                self.verify(**override)
        self.put(marker, dict(review.read(marker), multipartAcknowledged=True))
        with self.assertRaisesRegex(ValueError, "original unacknowledged upload"):
            self.verify()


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
