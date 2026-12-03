"""Mutation tests for the terminal one-owner acceptance auditor; no API."""
import copy
import json
from pathlib import Path, PurePosixPath
import tempfile
import unittest
from unittest.mock import patch

import audit_native_one_owner_lifecycle as a
import audit_native_lifecycle_quota_drift as drift
import collect_native_one_owner_lifecycle as c
import native_terminal_unit_proof as j
import seal_native_one_owner_action as sealer
from audit_purge_receipt_chain import expected_sdk_purge_records


class NativeMountAbsenceTest(unittest.TestCase):
    root = b"10 1 8:1 / / rw,relatime - ext4 /dev/sda1 rw\n"
    target = PurePosixPath("/var/lib/isolated-test/mnt")

    def mount(self, path):
        return b"20 10 0:42 / " + path + b" rw,relatime - fuse.chunkfs none rw\n"

    def test_absence_does_not_depend_on_the_mount_directory_existing(self):
        c.verify_mount_absent(self.target, self.root + self.mount(b"/var/lib/isolated-test/mnt-old"))

    def test_exact_and_nested_mounts_are_refused(self):
        for path in (b"/var/lib/isolated-test/mnt", b"/var/lib/isolated-test/mnt/nested"):
            with self.subTest(path=path), self.assertRaisesRegex(ValueError, "test mount remains"):
                c.verify_mount_absent(self.target, self.root + self.mount(path))

    def test_escaped_mount_path_is_matched(self):
        target = PurePosixPath("/var/lib/a b\tline\nname\\file/mnt")
        with self.assertRaisesRegex(ValueError, "test mount remains"):
            c.verify_mount_absent(target, self.root + self.mount(br"/var/lib/a\040b\011line\012name\134file/mnt"))

    def test_missing_or_malformed_namespace_evidence_is_refused(self):
        for evidence in (b"", self.root + b"incomplete mountinfo row\n"):
            with self.subTest(evidence=evidence), self.assertRaisesRegex(ValueError, "mount namespace evidence"):
                c.verify_mount_absent(self.target, evidence)
        with self.assertRaisesRegex(ValueError, "invalid test mount path"):
            c.verify_mount_absent(PurePosixPath("relative/mnt"), self.root)


class NativeRuntimeInputLayoutTest(unittest.TestCase):
    def test_hashes_actual_tools_runner_and_preserves_old_layout(self):
        with tempfile.TemporaryDirectory() as temp:
            root = Path(temp)
            parent, tools = root/"state", root/"tools"
            parent.mkdir()
            tools.mkdir()
            old_runner, runner = parent/"live-run.py", tools/"live-run.py"
            runner.write_bytes(b"sealed controller")
            preflight = parent/"preflight-v3.json"
            preflight.write_bytes(b"sealed provider preflight")
            for name in ("owner", "lifecycle.test"):
                (tools/name).write_bytes(name.encode())
            plan = dict(runner_sha256=c.sha(runner), preflight_sha256=c.sha(preflight),
                        binary_hashes={name: c.sha(tools/name) for name in ("owner", "lifecycle.test")})
            c.verify_sealed_inputs(parent, tools, plan)
            runner.rename(old_runner)
            c.verify_sealed_inputs(parent, tools, plan)
            runner.write_bytes(b"changed controller")
            with self.assertRaisesRegex(ValueError, "sealed runtime input differs"):
                c.verify_sealed_inputs(parent, tools, plan)


class StockQuotaAdmissionTest(unittest.TestCase):
    def setUp(self):
        self.root = Path(self.enterContext(tempfile.TemporaryDirectory()))
        self.attempt = self.root / "preflight-attempt"
        self.attempt.mkdir()
        (self.attempt / "exit").write_bytes(b"0\n")
        self.scope = "/_go_sberdisk_rwtest_v151lifecycle_" + "1"*16
        self.binding = dict(predecessor_unit="sberdav-shared-endurance-"+"2"*16+".service",
                            predecessor_action_sha256="3"*64, predecessor_invocation="4"*32)
        self.handoff = dict(local_quota_window_clear=True, unit=self.binding["predecessor_unit"],
            invocation=self.binding["predecessor_invocation"], action_sha256=self.binding["predecessor_action_sha256"],
            controller_sha256="5"*64, preflight_available_bytes=32_000_000_000,
            retained_bytes=3_000_000_000, expected_available_bytes=29_000_000_000)
        self.preflight = dict(scope=self.scope, scope_absent=True, profile_reachable=True,
                              cloud_mutations=0, available_bytes=29_000_000_000)
        self.prepaid = dict(scope=self.scope, maximum_https_connections=32, reserved_payload_bytes=0,
                           reserved_logical_operations=32, cloud_mutations_authorized=False)

    def seal(self):
        receipt = {}
        for name in ("handoff", "preflight", "prepaid"):
            path = self.attempt / (name+".json")
            path.write_bytes(c.json_bytes(getattr(self, name)))
            receipt[name+"_sha256"] = a.sha(path)
        path = self.attempt / "receipt.json"
        path.write_bytes(c.json_bytes(receipt))
        return dict(self.binding, receipt_sha256=a.sha(path)), receipt

    def verify(self):
        binding, _ = self.seal()
        return a.verify_stock_quota_admission(self.attempt, binding, self.scope, 6_442_450_870)

    def test_completed_three_gib_quota_binds_the_exact_stock_unit(self):
        unit = "sberdav-v1-stock3gib-" + "2"*16 + "-live.service"
        self.binding["predecessor_unit"] = self.handoff["unit"] = unit
        self.assertEqual(self.verify()[0], 29_000_000_000)
        self.binding["predecessor_unit"] = self.handoff["unit"] = "sberdav-stock3gib-preflight-first.service"
        with self.assertRaisesRegex(ValueError, "invalid stock predecessor"):
            self.verify()

    def test_pending_one_owner_carries_forward_the_old_reserve_and_one_block(self):
        unit = "sberdav-one-owner-live1g-" + "2"*16 + ".service"
        self.binding["predecessor_unit"] = self.handoff["unit"] = unit
        held = a.SIZE + a.BLOCK
        self.handoff["accounted_failure"] = dict(review_sha256="7"*64, pending_block_bytes=a.BLOCK,
            inherited_unresolved_bytes=a.SIZE, unresolved_bytes=held, retained_bytes=2*a.BLOCK,
            preflight_available_bytes=32_000_000_000, available_bytes=32_000_000_000-2*a.BLOCK)
        self.preflight["available_bytes"] = self.handoff["accounted_failure"]["available_bytes"]

        def verify(reserve):
            binding, _ = self.seal()
            return a.verify_stock_quota_admission(self.attempt, binding, self.scope, 5_368_709_083+reserve,
                                                   unresolved_predecessor_bytes=reserve)

        self.assertEqual(verify(held)[0], self.preflight["available_bytes"])
        for value in (0, a.SIZE, held+1):
            with self.subTest(reserve=value), self.assertRaisesRegex(ValueError, "reserve is missing or differs"):
                verify(value)
        self.handoff["accounted_failure"]["retained_bytes"] += 1
        with self.assertRaisesRegex(ValueError, "retained block quota is invalid"):
            verify(held)

    def test_exact_receipt_and_live_copy_are_required(self):
        binding, receipt = self.seal()
        live_copy = self.root / "preflight-v3.json"
        live_copy.write_bytes(c.json_bytes(self.preflight))
        action = dict(scope=self.scope, quota_admission=binding, preflight_sha256=receipt["preflight_sha256"],
                      read_only_quota_minimum_bytes=5_368_709_083, unresolved_predecessor_bytes=a.SIZE)
        self.assertEqual(a.verify_one_owner_quota_admission(self.root, action), 29_000_000_000)
        live_copy.write_bytes(b"{}")
        with self.assertRaisesRegex(ValueError, "admission report SHA-256 differs"):
            a.verify_one_owner_quota_admission(self.root, action)

    def test_refuses_a_resealed_mixed_or_unaccounted_attempt(self):
        for record, field, wrong, message in (
            (self.handoff, "invocation", "7"*32, "bound to another predecessor"),
            (self.handoff, "retained_bytes", 3_000_000_001, "quota arithmetic differs"),
            (self.preflight, "available_bytes", 29_000_000_001, "fresh quota preflight differs"),
            (self.prepaid, "reserved_logical_operations", 31, "preflight reservation differs"),
        ):
            with self.subTest(field=field):
                initial = record[field]
                record[field] = wrong
                with self.assertRaisesRegex(ValueError, message):
                    self.verify()
                record[field] = initial
        (self.attempt / "exit").write_bytes(b"1\n")
        with self.assertRaisesRegex(ValueError, "did not finish successfully"):
            self.verify()

    def test_sealer_joins_prepared_artifacts_and_one_completed_attempt(self):
        binding, receipt = self.seal()
        hashes = {}
        for name in ("source.tar", "owner", "lifecycle.test", "preflight", "live-run.py"):
            path = self.root / name
            path.write_bytes(name.encode())
            hashes[name] = a.sha(path)
        limits = dict(file_bytes=a.SIZE, expected_sha256=a.FINAL_SHA, block_bytes=a.BLOCK,
                      stage_bytes=192 << 20, total_stage_bytes=196 << 20,
                      max_lifetime_jobs=1, max_source_objects=1024, max_source_bytes=4 << 30,
                      max_soft_delete_posts=1024, max_selective_purge_posts=1024,
                      payload_ceiling=a.BUDGET, maximum_transfer_operations=50000,
                      read_only_quota_minimum_bytes=5_368_709_083, unresolved_predecessor_bytes=a.SIZE,
                      cpu=1, memory_max=2 << 30, memory_swap_max=0, hard_runtime_seconds=44100)
        review = self.root / "artifact-review.json"
        review.write_bytes(c.json_bytes(dict(scope=self.scope, limits=limits, source_commit="6"*40,
                              hashes=hashes, prepared_only=True, preflight_pending=True,
                              dispatch_authorized=False)))
        args = dict(review_sha=a.sha(review), receipt_sha=binding["receipt_sha256"],
                    predecessor_unit=binding["predecessor_unit"],
                    predecessor_invocation=binding["predecessor_invocation"],
                    predecessor_action_sha=binding["predecessor_action_sha256"])
        action = sealer.seal(review, self.attempt, **args)
        self.assertEqual(action["quota_admission"], binding)
        self.assertEqual(action["preflight_sha256"], receipt["preflight_sha256"])
        self.assertEqual(action["binary_hashes"]["owner"], hashes["owner"])
        self.assertEqual(action["source_commit_full"], "6"*40)
        (self.root / "owner").write_bytes(b"substituted bytes")
        with self.assertRaisesRegex(ValueError, "native build artifact differs"):
            sealer.seal(review, self.attempt, **args)


class NativeOneOwnerAuditTest(unittest.TestCase):
    def setUp(self):
        self.temp = tempfile.TemporaryDirectory()
        self.addCleanup(self.temp.cleanup)
        self.root = Path(self.temp.name)
        self.base = self.root/a.BASE
        self.journal = self.base/"journal"
        self.queue = self.base/"queue"
        self.volume = "1"*32
        self.scope = "/_go_sberdisk_rwtest_v151lifecycle_"+"2"*16
        self.invocation = "3"*32
        self.action = dict(phase="fresh-native-one-owner-stock-final-gc-purge-cold",
            source_commit="3486f84", scope=self.scope, file_bytes=a.SIZE,
            expected_sha256=a.FINAL_SHA, block_bytes=a.BLOCK, stage_bytes=192<<20,
            max_source_objects=1024, max_soft_delete_posts=1024,
            max_selective_purge_posts=1024, max_source_bytes=4<<30,
            max_lifetime_jobs=1, payload_ceiling=a.BUDGET, maximum_transfer_operations=50000,
            prepaid_external_observer_bytes=a.PREPAY, prepaid_external_observer_ops=a.PREOPS,
            cpu=1, memory_max=2<<30, memory_swap_max=0, final_retained=True,
            unknown_post_replay=False, preexisting_object_mutation=False)
        self.put(self.root/"action.json", self.action)
        self.action_sha = a.sha(self.root/"action.json")
        self.sources = [self.obj(f"chunkfs/{self.volume}/block-{i:012d}-gen-{i:020d}",
                                 i+10, a.BLOCK, str(i+4)*64) for i in range(2)]
        self.final = self.obj(a.FINAL_KEY, 20, a.SIZE, a.FINAL_SHA)
        self.budget = dict(Version=1, Scope=self.scope, MaximumBytes=a.BUDGET,
                           ReservedBytes=a.PREPAY+8*a.BLOCK, AttemptedOps=a.PREOPS+100)
        self.put(self.base/"state"/"transfer-budget.json", self.budget)
        self.manifest_path = self.base/"state"/"volumes"/self.volume/"manifest.json"
        self.put(self.manifest_path, dict(VolumeID=self.volume, Version=4,
            BlockBytes=a.BLOCK, Size=a.SIZE, Blocks={}, Retired=None, Records=None,
            Pending=None, PublicationKey=a.FINAL_KEY, Final=dict(Key=a.FINAL_KEY,
                SHA256=a.FINAL_SHA, Size=a.SIZE, Verified=True, Pruning=True, GCDone=True, GCKey="")))
        self.pre_path = self.base/"prepublication-sources.json"
        self.put(self.pre_path, dict(sources=self.sources, source_bytes=2*a.BLOCK,
            sha256=a.FINAL_SHA, source_manifest_sha256="7"*64, staged_records=100))
        self.result = dict(real_provider=True, stock=True, uninterrupted_rw_owners=1,
            file_bytes=a.SIZE, sha256=a.FINAL_SHA, source_objects=2, source_bytes=2*a.BLOCK,
            gc_confirmed=2, purge_confirmed=2, quota_net_used_bytes=a.SIZE,
            normal_sdk_full_sha=True, cold_full_kernel_sha=True, cold_erofs=True, old_fd=True,
            seed_disk_bytes=0, prepaid_observer_bytes=a.PREPAY, prepaid_observer_ops=a.PREOPS,
            ledger=self.budget, sampled_state_peak=10*a.BLOCK, memory_peak_bytes=100000000)
        self.result_path = self.base/"result.json"
        self.put(self.result_path, self.result)
        self.controller = dict(pass_result=True, test_exit=0, action_sha256=self.action_sha,
            source_commit=self.action["source_commit"], unknown_post_replay=False,
            result=self.result, ledger=self.budget, mount_absent=True,
            memory_peak_bytes=100000000, memory_events=dict.fromkeys(a.EVENTS,0))
        self.controller_path = self.root/"controller-result.json"
        self.put(self.controller_path, self.controller)
        self.review = dict(unit=dict(InvocationID=self.invocation, ActiveState="inactive",
            MainPID="0", Result="success", ExecMainStatus="0", NRestarts="0", LoadState="loaded"),
            action_sha256=self.action_sha, scope=self.scope, ledger=self.budget,
            controller_result=self.controller, staged_records=0, verified_staged_bytes=0,
            source_refs=0, source_receipts_proved_locally=0, sdk_upload_receipts=3,
            sdk_pending=0, final_present=True, gc_transactions=1, purge_transactions=1)
        fields = dict(Scope=self.scope, SourceObjects=2, SourceBytes=2*a.BLOCK,
                      FinalBytes=a.SIZE)
        attempts = {row["Key"]: "confirmed" for row in self.sources}
        file = dict(VolumeID=self.volume, Sources=self.sources, Final=self.final,
                    PublicationOwnerSHA256=a.owner_sha(self.volume))
        self.gc = dict(Phase="complete", PlanSHA256="8"*64, ExecutionQueueSHA256="9"*64,
                       Attempts=attempts, Plan=dict(fields, Files=[file], PublicationProtocol=1, PublicationPrefix="files"))
        self.gc["PlanSHA256"] = a.plan_sha(self.gc["Plan"])
        self.gc_path = self.queue/("gc-tx-"+self.gc["PlanSHA256"]+".json")
        self.put(self.gc_path, self.gc)
        quota = 1<<40
        self.purge = dict(Phase="complete", PlanSHA256="a"*64, ExecutionQueueSHA256="b"*64,
            Attempts=attempts, Plan=dict(fields, Sources=self.sources,
                Contexts=[dict(Scope=self.scope, Files=[dict(file, Sources=None)], PublicationProtocol=1, PublicationPrefix="files")]),
            QuotaObserved=True, QuotaBefore=dict(TotalBytes=quota, UsedBytes=a.SIZE+2*a.BLOCK,
                AvailableBytes=quota-a.SIZE-2*a.BLOCK),
            QuotaAfter=dict(TotalBytes=quota, UsedBytes=a.SIZE, AvailableBytes=quota-a.SIZE))
        self.purge["PlanSHA256"] = a.plan_sha(self.purge["Plan"])
        self.purge_path = self.queue/("purge-tx-"+self.purge["PlanSHA256"]+".json")
        self.put(self.purge_path, self.purge)
        for obj in self.sources+[self.final]:
            path = a.digest("sberdisk-sandbox-upload-v1\0"+self.scope+"\0"+self.scope+"/"+obj["Key"])
            identity = obj["Identity"]
            row = dict(version=1, pathDigest=path, fileId=identity["ID"], fileBytes=identity["Size"])
            self.put(self.journal/(path+f'-{identity["ID"]}.upload-owned'),
                     dict(row, sourceSha256=obj["SHA256"], **(
                         {'version': 2, 'ownerSha256': a.owner_sha(self.volume)} if obj == self.final else {})))
            if obj != self.final:
                self.put(self.journal/(path+".trash-owned"), row)
        for name, row in expected_sdk_purge_records(self.scope, self.sources).items():
            self.put(self.journal/name, row)
        unit = "sberdav-one-owner-live1g-"+self.scope.rsplit("_",1)[1]+".service"
        manager = dict(UNIT=unit, _SYSTEMD_UNIT="init.scope", _PID="1",
                       INVOCATION_ID=self.invocation, _BOOT_ID="f"*32)
        rows = [dict(manager, MESSAGE_ID=j.STARTED, MESSAGE="Started "+unit+" - test."),
            dict(_SYSTEMD_UNIT=unit, _SYSTEMD_INVOCATION_ID=self.invocation,
                 _BOOT_ID="f"*32, MESSAGE=json.dumps(self.controller)),
            dict(manager, MESSAGE_ID=j.DEACTIVATED, MESSAGE=unit+": Deactivated successfully.")]
        path = self.root/"terminal-journal.jsonl"
        path.write_text("\n".join(json.dumps(r) for r in rows)+"\n", encoding="utf-8")
        self.review.update(terminal_journal_sha256=a.sha(path), cgroup_absent=True,
                           mount_absent=True, journal_proof=j.verify_terminal_unit(
                           self.review["unit"], path.read_bytes(), unit, self.invocation, self.controller))
        self.seal()

    def obj(self, key, ident, size, sha):
        return dict(Key=key, PathDigest=a.digest(self.scope+"\0"+key), SHA256=sha,
                    Identity=dict(ID=ident, Size=size))

    def put(self, path, value):
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_text(json.dumps(value), encoding="utf-8")

    def seal(self):
        inventory = {}
        for path in self.root.rglob("*"):
            rel = path.relative_to(self.root).as_posix()
            if rel in ("terminal-inventory.json", "terminal-review.json"):
                continue
            inventory[rel] = dict(directory=True) if path.is_dir() else dict(
                bytes=path.stat().st_size, sha256=a.sha(path))
        self.put(self.root/"terminal-inventory.json", inventory)
        self.review["files"] = len(inventory)
        self.put(self.root/"terminal-review.json", self.review)
        self.review_sha = a.sha(self.root/"terminal-review.json")
        self.inventory_sha = a.sha(self.root/"terminal-inventory.json")

    def check(self):
        return a.audit(self.root, action_sha=self.action_sha, invocation=self.invocation,
                       review_sha=self.review_sha, inventory_sha=self.inventory_sha)

    def rejected(self):
        self.seal()
        with self.assertRaises((ValueError, KeyError)):
            self.check()

    def rewrite_purge(self):
        self.purge_path.unlink()
        self.purge["PlanSHA256"] = a.plan_sha(self.purge["Plan"])
        self.purge_path = self.queue/("purge-tx-"+self.purge["PlanSHA256"]+".json")
        self.put(self.purge_path, self.purge)

    def test_invalid_pruning(self):
        row = a.read(self.manifest_path)
        row["Final"]["Pruning"] = False
        self.put(self.manifest_path, row)
        self.rejected()

    def test_wrong_publication_owner(self):
        for path in self.journal.glob("*.upload-owned"):
            row = a.read(path)
            if row["fileId"] == self.final["Identity"]["ID"]:
                row["ownerSha256"] = "0"*64
                self.put(path, row)
                break
        self.rejected()

    def test_plan_seal_differs(self):
        self.purge["Plan"]["Extra"] = "unsealed"
        self.put(self.purge_path, self.purge)
        self.rejected()

    def test_unloaded_terminal_success(self):
        self.review["unit"].update(LoadState="not-found", InvocationID="")
        self.seal()
        self.assertTrue(self.check()["passed"])
    def test_pass(self):
        result = self.check()
        self.assertTrue(result["passed"])
        self.assertEqual(result["source_objects"], 2)
        self.assertEqual(result["sdk_purge_records"], 4)
        self.assertEqual(result["final_provider_id"], self.final["Identity"]["ID"])
        self.assertEqual(result["final_sha256"], self.final["SHA256"])
        self.assertEqual(result["terminal_review_sha256"], self.review_sha)
        self.assertEqual(result["terminal_inventory_sha256"], self.inventory_sha)
        self.assertFalse(result["quota_window_verified"])
        self.assertFalse(result["prepublication_manifest_verified"])
        self.assertFalse(result["production_accepted"])
        self.assertFalse(result["mutation_authorized"])

    def test_exact_prepublication_manifest(self):
        manifest_path = self.base / "prepublication-manifest.json"
        refs = [dict(Key=obj["Key"], SHA256=obj["SHA256"]) for obj in self.sources]
        source_manifest = dict(VolumeID=self.volume, Size=a.SIZE, BlockBytes=a.BLOCK,
                               Blocks={"0": refs[0]}, Retired=[refs[1]], Records=[],
                               Pending=None, Final=None)
        proof = a.read(self.pre_path)
        proof["staged_records"] = 0
        result = dict(self.result, prepublication_manifest_recorded=True)

        def verify():
            return a.verify_lifecycle_files(self.base, self.scope, self.sources, result)

        def seal_source_manifest(manifest):
            self.put(manifest_path, manifest)
            proof["source_manifest_sha256"] = a.sha(manifest_path)
            self.put(self.pre_path, proof)

        with self.assertRaisesRegex(ValueError, "missing or unsafe admission report"):
            verify()
        seal_source_manifest(source_manifest)
        self.assertTrue(verify()["prepublication_manifest_verified"])
        self.put(manifest_path, dict(source_manifest, Size=a.SIZE-1))
        with self.assertRaisesRegex(ValueError, "admission report SHA-256 differs"):
            verify()
        for manifest, reason in (
            (dict(source_manifest, VolumeID="a"*32), "identity or staging differs"),
            (dict(source_manifest, Records=[{"Seq": 1}]), "identity or staging differs"),
            (dict(source_manifest, Retired=[refs[0]]), "sources differ from cleanup"),
            (dict(source_manifest, Retired=[dict(refs[1], SHA256="a"*64)]), "sources differ from cleanup"),
        ):
            with self.subTest(reason=reason, manifest=manifest):
                seal_source_manifest(manifest)
                with self.assertRaisesRegex(ValueError, reason):
                    verify()

    def test_running_unit(self):
        self.review["unit"]["ActiveState"] = "active"
        self.rejected()

    def test_wrong_invocation(self):
        self.review["unit"]["InvocationID"] = "0"*32
        self.rejected()

    def test_failed_controller(self):
        self.controller["pass_result"] = False
        self.put(self.controller_path, self.controller)
        self.rejected()

    def test_oom(self):
        self.controller["memory_events"]["oom"] = 1
        self.put(self.controller_path, self.controller)
        self.rejected()

    def test_unsealed_edit(self):
        self.put(self.gc_path, dict(self.gc, Phase="paused"))
        with self.assertRaisesRegex(ValueError, "inventory"):
            self.check()

    def test_same_count_wrong_key(self):
        self.gc["Attempts"] = dict.fromkeys(["foreign", self.sources[1]["Key"]], "confirmed")
        self.put(self.gc_path, self.gc)
        self.rejected()

    def test_same_count_wrong_id(self):
        self.purge["Plan"]["Sources"] = copy.deepcopy(self.sources)
        self.purge["Plan"]["Sources"][0]["Identity"]["ID"] = 99
        self.rewrite_purge()
        self.rejected()

    def test_duplicate_source(self):
        pre = a.read(self.pre_path)
        pre["sources"][1] = pre["sources"][0]
        self.put(self.pre_path, pre)
        self.rejected()

    def test_wrong_quota(self):
        self.purge["QuotaAfter"]["AvailableBytes"] -= 1
        self.purge["QuotaAfter"]["UsedBytes"] += 1
        self.put(self.purge_path, self.purge)
        self.rejected()

    def test_persisted_quota_window_requires_exact_baseline_and_terminal_observation(self):
        first, last = self.base/"quota-before.json", self.base/"quota-after.json"
        terminal = self.purge["QuotaAfter"]
        initial = dict(terminal, UsedBytes=0, AvailableBytes=terminal["TotalBytes"])
        self.result["quota_window_recorded"] = True
        self.put(first, initial)
        self.put(last, terminal)

        def verify():
            return a.verify_lifecycle_files(self.base, self.scope, self.sources, self.result)

        self.assertTrue(verify()["quota_window_verified"])
        for path, wrong in ((first, dict(initial, UsedBytes=1, AvailableBytes=initial["TotalBytes"]-1)),
                            (last, dict(terminal, TotalBytes=terminal["TotalBytes"]+1,
                                        AvailableBytes=terminal["AvailableBytes"]+1))):
            with self.subTest(path=path.name):
                original = a.read(path)
                self.put(path, wrong)
                with self.assertRaisesRegex(ValueError, "whole lifecycle quota differs"):
                    verify()
                self.put(path, original)
        last.unlink()
        with self.assertRaisesRegex(ValueError, "missing or unsafe evidence file"):
            verify()
        del self.result["quota_window_recorded"]
        with self.assertRaisesRegex(ValueError, "not bound to the controller"):
            verify()

    def test_missing_native_absence(self):
        next(self.journal.glob("*.trash-purge-absent")).unlink()
        self.rejected()

    def test_quota_capacity_increase_outside_purge_requires_exact_disclosure(self):
        terminal = self.purge["QuotaAfter"]
        initial_total = terminal["TotalBytes"] - (15 << 30)
        self.put(self.base/"quota-before.json", dict(TotalBytes=initial_total, UsedBytes=0, AvailableBytes=initial_total))
        self.put(self.base/"quota-after.json", terminal)
        self.result["quota_window_recorded"] = True
        with self.assertRaisesRegex(ValueError, "whole lifecycle quota differs"):
            a.verify_lifecycle_files(self.base, self.scope, self.sources, self.result)
        self.result["quota_capacity_delta_bytes"] = 15 << 30
        proof = a.verify_lifecycle_files(self.base, self.scope, self.sources, self.result)
        self.assertTrue(proof["quota_window_verified"])
        self.assertEqual(proof["quota_capacity_delta_bytes"], 15 << 30)

    def test_terminal_capacity_failure_keeps_original_disposition(self):
        self.result_path.unlink()
        terminal = self.purge["QuotaAfter"]
        initial_total = terminal["TotalBytes"] - (15 << 30)
        self.put(self.base/"quota-before.json", dict(TotalBytes=initial_total, UsedBytes=0, AvailableBytes=initial_total))
        self.put(self.base/"quota-after.json", terminal)
        gc_policy, purge_policy = self.base/"gc-policy.json", self.base/"purge-policy.json"
        self.put(gc_policy, dict(Version=4))
        gc = dict(self.gc, OwnedPolicySHA256=a.sha(gc_policy))
        self.put(self.gc_path, gc)
        self.put(purge_policy, dict(Version=2, GCPolicySHA256=gc["OwnedPolicySHA256"]))
        self.put(self.purge_path, dict(self.purge, Scoped=dict(
            Version=1, GCPlanSHA256=gc["PlanSHA256"], PolicySHA256=a.sha(purge_policy))))
        source_manifest = self.base/"prepublication-manifest.json"
        refs = [dict(Key=obj["Key"], SHA256=obj["SHA256"]) for obj in self.sources]
        self.put(source_manifest, dict(VolumeID=self.volume, Size=a.SIZE, BlockBytes=a.BLOCK,
                                       Blocks={"0": refs[0]}, Retired=[refs[1]], Records=[], Pending=None, Final=None))
        self.put(self.pre_path, dict(a.read(self.pre_path), staged_records=0, source_manifest_sha256=a.sha(source_manifest)))

        self.controller.update(pass_result=False, test_exit=1)
        self.controller.pop("result")
        self.put(self.root/"controller-result.json", self.controller)
        journal = self.root/"terminal-journal.jsonl"
        rows = [json.loads(line) for line in journal.read_bytes().splitlines()]
        unit = rows[0]["UNIT"]
        rows[1]["MESSAGE"] = json.dumps(self.controller)
        rows[2].update(MESSAGE_ID=j.UNIT_FAILED, MESSAGE=unit+": Failed with result 'exit-code'.")
        raw = "\n".join(map(json.dumps, rows)).encode()
        journal.write_bytes(raw)
        state = self.review["unit"]
        state.update(LoadState="loaded", ActiveState="failed", InvocationID=self.invocation,
                     Result="exit-code", ExecMainStatus="1")
        self.review.update(controller_result=self.controller, terminal_journal_sha256=a.sha(journal),
                           journal_proof=j.verify_terminal_unit(state, raw, unit, self.invocation, self.controller))
        test_log = self.root/"live.log"
        content = (f"    large_automatic_lifecycle_test.go:359: LARGE_LIFECYCLE_SPEND phase=cold_complete "
                   f"reserved={self.budget['ReservedBytes']} attempts={self.budget['AttemptedOps']}\n"
                   "    large_automatic_lifecycle_test.go:820: whole lifecycle quota must retain only final\n"
                   "--- FAIL: TestLargeOrdinaryAutomaticLifecycle1GiBRealProvider (9123.45s)\nFAIL\n")

        def verify(log, delta=15 << 30):
            test_log.write_text(log, encoding="utf-8")
            self.seal()
            return drift.audit(self.root, action_sha=self.action_sha, invocation=self.invocation,
                               review_sha=self.review_sha, inventory_sha=self.inventory_sha, capacity_delta=delta)

        with patch.object(drift, "verify_one_owner_quota_admission", return_value=initial_total):
            proof = verify(content)
            self.assertFalse(proof["original_actor_passed"])
            self.assertTrue(proof["disposition_verified"])
            self.assertFalse(proof["mutation_authorized"])
            self.assertEqual(proof["available_bytes"], terminal["AvailableBytes"])
            with self.assertRaisesRegex(ValueError, "cold checkpoint or quota failure missing"):
                verify(content.replace("cold_complete", "purge_complete"))
            with self.assertRaisesRegex(ValueError, "capacity drift or net-used quota differs"):
                verify(content, delta=(15 << 30) + 1)

    def test_substituted_native_receipt(self):
        path = next(self.journal.glob("*.trash-purge-attempted"))
        row = a.read(path)
        row["FileID"] = 999
        self.put(path, row)
        self.rejected()

    def test_pending_marker(self):
        self.put(self.journal/("c"*64+".pending"), {})
        self.rejected()

    def test_gc_fence(self):
        self.put(self.queue/"gc-active.json", {})
        self.rejected()

    def test_superseded_intent(self):
        row = a.read(self.manifest_path)
        row["Superseded"] = [{"Key": "unresolved"}]
        self.put(self.manifest_path, row)
        self.rejected()

    def test_ledger_reset(self):
        self.budget["ReservedBytes"] = 0
        self.put(self.base/"state"/"transfer-budget.json", self.budget)
        self.put(self.result_path, self.result)
        self.put(self.controller_path, self.controller)
        self.rejected()

    def test_changed_final_after_purge(self):
        self.purge["Plan"]["Contexts"][0]["Files"][0]["Final"] = dict(self.final,
            Identity={"ID": 999, "Size": a.SIZE})
        self.rewrite_purge()
        self.rejected()


if __name__ == "__main__":
    unittest.main()
