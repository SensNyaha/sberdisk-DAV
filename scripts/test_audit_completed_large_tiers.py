"""Synthetic, cloud-free refusal tests for completed large-tier evidence."""
import copy
import hashlib
import json
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch

import audit_completed_large_tiers as a
import native_terminal_unit_proof as unit_proof


def fixture():
    action = dict(
        container=a.CONTAINER, scope=a.SCOPE,
        volume=a.CONTAINER + "-data",
        build={"commit": "41f1e6f176a05147d3f5fc09bc10a423fd2036a9"},
        only_new_scope_writes=True, delete_or_purge=False,
        exact_finals=a.FILES.copy(), payload_limit=12000000000,
        memory_limit=2 << 30, total_stage_bytes=192 << 20, block_bytes=2 << 20,
    )
    result = dict(
        passed=True, exit=0, runtime="exited", oom=False,
        helpers_terminal=True, jwt_discarded=True, mount_absent=True,
        snapshot_copied=True, erofs=True, exact_finals=True, cold_ranges=6,
        source_objects=106, final_bytes=402653200,
        peak_memory_bytes=362409984,
        ledger={"Scope": a.SCOPE, "MaximumBytes": 12000000000,
                "ReservedBytes": 2541944880, "AttemptedOps": 970},
    )
    review = dict(
        Scope=a.SCOPE, Backend="sberdisk", DryRun=True,
        MutationAuthorized=False, RequiresFreshReview=True, Files=[],
    )
    manifests, receipts = {}, {}
    next_id = 1500000000
    files = list(a.FILES.items())
    for j, (key, size) in enumerate(files):
        volume = "f" * 31 + str(j)
        final_sha = hashlib.sha256(key.encode()).hexdigest()
        entries = []
        final = dict(
            Key=key, PathDigest="1" * 64, SHA256=final_sha,
            Identity={"ID": next_id, "Size": size},
        )
        entries.append(final)
        next_id += 1
        for n in range((41, 65)[j]):
            source_key = f"chunkfs/{volume}/block-{n:012d}-gen-{100+n:020d}"
            entries.append(dict(
                Key=source_key, PathDigest="2" * 64,
                SHA256=hashlib.sha256(source_key.encode()).hexdigest(),
                Identity={"ID": next_id, "Size": 2 << 20},
            ))
            next_id += 1
        for item in entries:
            ident = item["Identity"]
            h = a.sha(("sberdisk-sandbox-upload-v1\0" + a.SCOPE + "\0" + a.SCOPE + "/" + item["Key"]).encode())
            name = f'{h}-{ident["ID"]}.upload-owned'
            receipts[name] = dict(pathDigest=h, sourceSha256=item["SHA256"],
                                  fileId=ident["ID"], fileBytes=ident["Size"])
        review["Files"].append(dict(VolumeID=volume, Final=final, Sources=entries[1:]))
        manifests[volume] = dict(
            VolumeID=volume, Version=4, Pending=None, Records=None,
            Final={"Verified": True, "Key": key, "Size": size,
                   "SHA256": final_sha},
        )
    log = (
        "LARGE_MULTIFILE_STOCK_QUOTA_USED_DELTA bytes=624951312\n"
        "LARGE_MULTIFILE_STOCK_FULL_SHA_AND_COLD_PASS bytes=402653200 sources=106\n"
        "--- PASS: TestLargeOrdinaryMultifileStockRealProvider (3864.86s)\n"
    )
    return action, result, review, manifests, receipts, log


class LargeTierEvidenceTest(unittest.TestCase):
    def test_consistent_synthetic_double_final_and_106_sources(self):
        self.assertEqual(a.validate_multifile(*fixture())["matching_receipts"], 108)

    def test_refuse_modified_exact_receipt_fields(self):
        for field, value in (
            ("sourceSha256", "0" * 64), ("fileBytes", 1), ("fileId", 99),
            ("pathDigest", "f" * 64),
        ):
            with self.subTest(field=field):
                q = copy.deepcopy(fixture())
                receipt = next(iter(q[4].values()))
                receipt[field] = value
                with self.assertRaisesRegex(ValueError, "receipt"):
                    a.validate_multifile(*q)

    def test_refuse_foreign_scope_or_cloud_cleanup_policy(self):
        for field, value in (("scope", "/outside"), ("delete_or_purge", True),
                             ("payload_limit", 25000000000),
                             ("memory_limit", 4 << 30)):
            with self.subTest(field=field):
                q = copy.deepcopy(fixture())
                q[0][field] = value
                with self.assertRaises(ValueError):
                    a.validate_multifile(*q)

    def test_refuse_unverified_final_or_wrong_quota(self):
        for change in ("sha", "verified", "quota", "cold"):
            with self.subTest(change=change):
                q = copy.deepcopy(fixture())
                if change == "sha":
                    next(iter(q[3].values()))["Final"]["SHA256"] = "0"*64
                elif change == "verified":
                    next(iter(q[3].values()))["Final"]["Verified"] = False
                elif change == "quota":
                    q[1]["ledger"]["ReservedBytes"] += 1
                else:
                    q[1]["cold_ranges"] = 3
                with self.assertRaises(ValueError):
                    a.validate_multifile(*q)

    def test_refuse_missing_receipt_or_changed_final_identity(self):
        for change in ("missing", "id"):
            with self.subTest(change=change):
                q = copy.deepcopy(fixture())
                if change == "missing":
                    q[4].pop(next(iter(q[4])))
                else:
                    q[2]["Files"][0]["Final"]["Identity"]["ID"] += 4
                with self.assertRaises(ValueError):
                    a.validate_multifile(*q)


class StandardThreeGiBEvidenceTest(unittest.TestCase):
    def fixture(self, *, remove_step=False, archive_changed=False, oom=False,
                cold_full=False, corrupt_cold=False):
        scratch = tempfile.TemporaryDirectory()
        self.addCleanup(scratch.cleanup)
        root = Path(scratch.name)
        case = "TestLargeOrdinaryStock3GiBFourMiBKernelOffline"
        archive = b"sealed fixture archive"
        action = dict(test=case, network="none", provider_calls=0, extended_review_only=True,
                      fixture_bytes=(3 << 30) - 37, block_bytes=4 << 20, staging_payload_ceiling=768 << 20,
                      cpu_count=2, memory_limit=2 << 30, container="three-gib-offline",
                      volume="three-gib-offline-data", source_commit="a" * 40,
                      source_archive_sha256=a.sha(archive))
        cold_proof = ""
        if cold_full:
            action.update(require_full_cold=True, cpu_count=1, expected_sha256="b" * 64)
            digest = "c" * 64 if corrupt_cold else action["expected_sha256"]
            cold_proof = f"LARGE_ORDINARY_COLD_FULL bytes=3221225435 sha256={digest} erofs=true\n"
        log = (
            "LARGE_ORDINARY_AUTOMATIC_FINAL_COMPLETE\n"
            "CHUNKFS_NETWORK_ADMISSION_STATS active=0 peak=3 admitted_application_bytes=30000000000 "
            "rate_bytes_per_second=8388608\n"
            "LARGE_ORDINARY_INDEPENDENT_REVIEW_BEGIN\n"
            "LARGE_ORDINARY_INDEPENDENT_REVIEW_COMPLETE\n"
            f"{cold_proof}"
            "LARGE_ORDINARY_STOCK_FINAL_GET_AND_COLD_RANGES_PASS bytes=3221225435 sources=1200 "
            "staged_at_hook=4401 manifest_version=4 peak_sampled_state=550001234 real=false\n"
            f"--- PASS: {case} (1000.00s)\nPASS\n"
        ).encode()
        if remove_step:
            log = log.replace(b"LARGE_ORDINARY_INDEPENDENT_REVIEW_COMPLETE\n", b"")
        result = dict(passed=True, runtime="exited", oom=False, provider_calls=0, log_sha256=a.sha(log))
        (root / "action.json").write_text(json.dumps(action), encoding="utf-8")
        (root / "result.json").write_text(json.dumps(result), encoding="utf-8")
        (root / "source.tar").write_bytes(archive if not archive_changed else archive + b"modified")
        (root / "stock-test.log").write_bytes(log)
        (root / "stock-test.exit").write_bytes(b"0\n")
        (root / "memory.peak").write_bytes(b"2147737600\n")
        (root / "memory.events").write_bytes(f"max 123\noom {int(oom)}\noom_kill 0\noom_group_kill 0\n".encode())
        return root

    def test_projection_includes_independent_final_sources_and_three_cold_ranges(self):
        got = a.audit_standard_three_gib(self.fixture())
        expected = 30000000000 + 3221225435 + 1200 * (4 << 20) + 3 * (32 << 10)
        self.assertEqual(got["projected_no_retry_application_payload_bytes"], expected)
        self.assertEqual(got["headroom_before_retries_bytes"], 64000000000 - expected)
        self.assertEqual(got["memory_limit_events"], 123)
        self.assertFalse(got["live_3gib_acceptance"])

    def test_full_cold_proof_charges_a_second_full_file(self):
        got = a.audit_standard_three_gib(self.fixture(cold_full=True))
        expected = 30000000000 + 2 * 3221225435 + 1200 * (4 << 20) + 3 * (32 << 10)
        self.assertTrue(got["cold_full_sha_verified"])
        self.assertEqual(got["projected_no_retry_application_payload_bytes"], expected)
        with self.assertRaisesRegex(ValueError, "full cold kernel proof differs"):
            a.audit_standard_three_gib(self.fixture(cold_full=True, corrupt_cold=True))

    def test_refuse_incomplete_artifacts_even_with_successful_controller(self):
        for change in ("remove_step", "archive_changed", "oom"):
            with self.subTest(change=change):
                with self.assertRaises(ValueError):
                    a.audit_standard_three_gib(self.fixture(**{change: True}))


class NativeLiveEvidenceTest(unittest.TestCase):
    def setUp(self):
        scratch = tempfile.TemporaryDirectory()
        self.addCleanup(scratch.cleanup)
        self.action = Path(scratch.name) / "action.json"
        self.log = Path(scratch.name) / "terminal.log"
        plan = dict(phase="native-real-stock-256MiB", scope="/_go_sberdisk_rwtest_v142large_" + "a" * 16,
                    unit="sberdav-v1-stock256-" + "a" * 16 + "-live",
                    source_commit="b" * 40, owner_sha256="c" * 64, test_sha256="d" * 64,
                    file_bytes=268435419, block_bytes=2097152, stage_bytes=33554432, total_stage_bytes=35651584,
                    max_application_payload_bytes=6000000000, cpu=1, memory_limit_bytes=2147483648,
                    runtime_seconds=11040, delete_posts=0, purge_posts=0)
        self.action.write_text(json.dumps(plan), encoding="utf-8")
        result = dict(size=268435419, source_objects=253, source_bytes=530579456, cold_ro_ranges=3,
                      sampled_state_peak_allocated=34156544, quota_used_delta=799014875,
                      metadata_sha256="e" * 64, memory_peak_bytes="194596864")
        self.footer = (
            "TEST_EXIT=0\n"
            "    backend_large_ordinary_test.go:205: LARGE_ORDINARY_STOCK_FINAL_GET_AND_COLD_RANGES_PASS "
            "bytes=268435419 sources=253 staged_at_hook=358 manifest_version=4 peak_sampled_state=34156544 real=true\n"
            "--- PASS: TestLargeOrdinaryStock256MiBRealProvider (2213.50s)\n"
            "LARGE_LIVE_MOUNT_ABSENT\nSERVICE_CGROUP_PEAK_BYTES=194596864\n"
            "low 0\nhigh 0\nmax 0\noom 0\noom_kill 0\noom_group_kill 0\n"
            f"{json.dumps(result)}\nLEDGER 3456204689 6000000000 1846\n"
            "NATIVE_LARGE_STOCK_LIVE_OK\nUNIT_EXIT=0\nMainPID=123456\n"
            "NRestarts=0\nActiveState=active\n/mnt/sberdisk sber: fuse.rclone ro,nosuid,nodev\n"
        )

    def test_native_terminal_accepts_both_shell_encodings(self):
        for encoding in ("utf-8", "utf-16"):
            with self.subTest(encoding=encoding):
                self.log.write_bytes(self.footer.replace("\n", "\r\n").encode(encoding))
                report = a.audit_native_live(self.action, self.log)
                self.assertEqual(report["final_bytes"], 268435419)
                self.assertEqual(report["source_objects"], 253)
                self.assertEqual(report["terminal_sha256"], a.sha(self.log.read_bytes()))

    def test_native_512_tier_rejects_smaller_profile_or_wrong_payload_cap(self):
        plan = json.loads(self.action.read_text(encoding="utf-8"))
        plan.update(phase="native-real-stock-512MiB", scope="/_go_sberdisk_rwtest_v145large_" + "a" * 16,
                    unit="sberdav-v1-stock512-" + "a" * 16 + "-live",
                    file_bytes=536870875, stage_bytes=67108864, total_stage_bytes=69206016,
                    max_application_payload_bytes=12000000000, runtime_seconds=20040)
        self.action.write_text(json.dumps(plan), encoding="utf-8")
        self.log.write_text(self.footer, encoding="utf-8")
        with self.assertRaises(ValueError):
            a.audit_native_live(self.action, self.log)

        footer = (self.footer.replace("268435419", "536870875").replace("799014875", "1067450331")
                  .replace("256MiBRealProvider", "512MiBRealProvider").replace(" 6000000000 ", " 12000000000 "))
        self.log.write_text(footer, encoding="utf-8")
        self.assertEqual(a.audit_native_live(self.action, self.log)["final_bytes"], 536870875)

        self.log.write_text(footer.replace(" 12000000000 ", " 6000000000 "), encoding="utf-8")
        with self.assertRaisesRegex(ValueError, "ledger summary"):
            a.audit_native_live(self.action, self.log)

    def test_native_terminal_rejects_incomplete_or_contradictory_evidence(self):
        for old, replacement in (
            ("LARGE_LIVE_MOUNT_ABSENT\n", ""), ("oom 0", "oom 1"),
            ("UNIT_EXIT=0", "UNIT_EXIT=1"), ("--- PASS:", "--- FAIL:"),
            ("fuse.rclone ro,", "fuse.rclone rw,"), ("1846\n", "50001\n"),
            ('"source_objects": 253', '"source_objects": 252'),
            ('"quota_used_delta": 799014875', '"quota_used_delta": 799014876'),
        ):
            with self.subTest(old=old):
                self.log.write_text(self.footer.replace(old, replacement), encoding="utf-8")
                with self.assertRaises(ValueError):
                    a.audit_native_live(self.action, self.log)


class NativeThreeGiBQuotaTest(unittest.TestCase):
    def setUp(self):
        scratch = tempfile.TemporaryDirectory()
        self.addCleanup(scratch.cleanup)
        self.root = Path(scratch.name)
        self.base = self.root / "large-ordinary"
        self.base.mkdir()
        self.action_path = self.root / "action.json"
        self.result_path = self.base / "result.json"
        self.scope = "/_go_sberdisk_rwtest_v150large_" + "1" * 16
        volume = "2" * 32
        final_sha = "68da13963bd6e56002bb4fb8c2612d68e245a7dd40bc51046cb65e8e468ff41b"
        self.size, self.block = (3 << 30)-37, 4 << 20
        self.count = 934
        self.delta = self.size + self.count * self.block
        self.before = dict(TotalBytes=1 << 40, UsedBytes=1 << 32, AvailableBytes=(1 << 40)-(1 << 32))
        self.after = dict(self.before, UsedBytes=self.before["UsedBytes"]+self.delta,
                          AvailableBytes=self.before["AvailableBytes"]-self.delta)
        self.action = dict(scope=self.scope, file_bytes=self.size, block_bytes=self.block,
                           delete_posts=0, purge_posts=0, admitted_available_bytes=self.before["AvailableBytes"])
        self.preflight = dict(scope=self.scope, scope_absent=True, profile_reachable=True,
                              cloud_mutations=0, available_bytes=self.action["admitted_available_bytes"])
        sources = [self.obj(f"chunkfs/{volume}/block-{i:012d}-gen-{i:020d}", i+2, self.block, "a"*64)
                   for i in range(self.count)]
        file = dict(VolumeID=volume, Final=self.obj("files/large-ordinary.bin", 1, self.size, final_sha),
                    Sources=sources)
        self.review = dict(Scope=self.scope, Backend="sberdisk", DryRun=True, MutationAuthorized=False,
                           RequiresFreshReview=True, Version=2, PublicationProtocol=1, FinalBytes=self.size,
                           SourceObjects=self.count, SourceBytes=self.count*self.block, Files=[file])
        self.result = dict(real_provider=True, stock=True, automatic_final=True, independent_full_final_sha=True,
                           cold_full_sha=True, quota_window_recorded=True, size=self.size, metadata_sha256=final_sha,
                           ledger={"Scope": self.scope}, source_objects=self.count, source_bytes=self.count*self.block,
                           quota_used_delta=self.delta)
        self.seal()

    def obj(self, key, file_id, size, digest):
        return dict(Key=key, Identity=dict(ID=file_id, Size=size),
                    SHA256=digest, PathDigest=a.sha((self.scope+"\0"+key).encode()))

    def write(self, path, value):
        raw = json.dumps(value).encode("utf-8")
        path.write_bytes(raw)
        return a.sha(raw)

    def seal(self):
        self.action["preflight_sha256"] = self.write(self.root / "preflight.json", self.preflight)
        self.action_sha = self.write(self.action_path, self.action)
        self.result["retained_plan_sha256"] = self.write(self.base / "retained-plan.json", self.review)
        self.result["quota_before_sha256"] = self.write(self.base / "quota-before.json", self.before)
        self.result["quota_after_sha256"] = self.write(self.base / "quota-after.json", self.after)
        self.result_sha = self.write(self.result_path, self.result)

    def check(self):
        return a.audit_native_three_gib_quota(self.action_path, self.action_sha, self.result_sha, self.base)

    def test_exact_retained_quota_window(self):
        proof = self.check()
        self.assertTrue(proof["quota_window_verified"])
        self.assertEqual(proof["quota_used_delta"], self.delta)
        self.assertEqual(proof["final_available_bytes"], self.after["AvailableBytes"])
        self.assertEqual(proof["source_objects"], self.count)

    def test_repeated_admission_preserves_failed_predecessor(self):
        size = (1 << 30)-37
        handoff = dict(local_quota_window_clear=True, original_actor_passed=False, unresolved_bytes=size,
                       unit="sberdav-one-owner-live1g-" + "1"*16 + ".service",
                       action_sha256="a"*64, invocation="b"*32,
                       readback=dict(original_actor_passed=False, original_inventory_verified=True,
                                     passed=True, cloud_mutations=0, provider_id=37, file_bytes=size,
                                     file_sha256="c"*64))
        repeat_path = self.root / "preflight-repeat.json"
        self.action["repeat_preflight_sha256"] = self.write(repeat_path, self.preflight)
        self.action["predecessor_handoff_sha256"] = self.write(self.root / "handoff.json", handoff)
        self.seal()
        proof = self.check()
        self.assertTrue(proof["repeated_preflight_verified"])
        self.assertFalse(proof["predecessor_original_actor_passed"])
        changed = dict(self.preflight, available_bytes=self.preflight["available_bytes"]+1)
        self.action["repeat_preflight_sha256"] = self.write(repeat_path, changed)
        self.seal()
        with self.assertRaisesRegex(ValueError, "repeated quota preflight"):
            self.check()

    def test_rejects_replaced_or_missing_snapshot(self):
        after = self.base / "quota-after.json"
        after.write_text("{}", encoding="utf-8")
        with self.assertRaisesRegex(ValueError, "SHA-256 differs"):
            self.check()
        after.unlink()
        with self.assertRaisesRegex(ValueError, "missing or unsafe admission report"):
            self.check()

    def test_rejects_drift_from_admission(self):
        self.before["UsedBytes"] += 1
        self.before["AvailableBytes"] -= 1
        self.seal()
        with self.assertRaisesRegex(ValueError, "quota snapshots differ"):
            self.check()

    def test_rejects_capacity_change_with_matching_used_delta(self):
        self.after["TotalBytes"] += 1
        self.after["AvailableBytes"] += 1
        self.seal()
        with self.assertRaisesRegex(ValueError, "quota snapshots differ"):
            self.check()

    def test_rejects_changed_usage_with_valid_quota_arithmetic(self):
        self.after["UsedBytes"] += 1
        self.after["AvailableBytes"] -= 1
        self.result["quota_used_delta"] += 1
        self.seal()
        with self.assertRaisesRegex(ValueError, "quota snapshots differ"):
            self.check()

    def test_rejects_double_counted_source(self):
        self.review["Files"][0]["Sources"][1] = self.review["Files"][0]["Sources"][0]
        self.seal()
        with self.assertRaisesRegex(ValueError, "invalid, duplicate or foreign source"):
            self.check()

    def write_retained_uploads(self):
        row, = self.review["Files"]
        volume, final = row["VolumeID"], row["Final"]
        publisher = a.owner_sha(volume, key=final["Key"], size=self.size, checksum=final["SHA256"])
        row["PublicationOwnerSHA256"] = publisher
        self.seal()
        manifest_path = self.base / "state/volumes" / volume / "manifest.json"
        manifest_path.parent.mkdir(parents=True)
        refs = {str(i): {"Key": source["Key"], "SHA256": source["SHA256"]}
                for i, source in enumerate(row["Sources"])}
        manifest = dict(VolumeID=volume, Version=4, Size=self.size, BlockBytes=self.block,
                        Blocks=refs, Retired=[], Pending=None, Records=[], PublicationKey=final["Key"],
                        Final=dict(Key=final["Key"], Size=self.size, SHA256=final["SHA256"],
                                   Verified=True, Pruning=False, GCDone=False))
        self.write(manifest_path, manifest)
        journal = self.base / "journal"
        journal.mkdir()
        for obj in [*row["Sources"], final]:
            identity = obj["Identity"]
            token = f"sberdisk-sandbox-upload-v1\0{self.scope}\0{self.scope}/{obj['Key']}"
            digest = a.sha(token.encode())
            receipt = dict(version=1, pathDigest=digest, fileId=identity["ID"], fileBytes=identity["Size"],
                           sourceSha256=obj["SHA256"])
            if obj is final:
                receipt.update(version=2, ownerSha256=publisher)
            self.write(journal / f'{digest}-{identity["ID"]}.upload-owned', receipt)
        return manifest_path, manifest, journal

    def test_exact_retained_uploads_require_manifest_and_clean_journal(self):
        manifest_path, manifest, journal = self.write_retained_uploads()
        self.assertEqual(a.verify_three_gib_retained_files(self.base, self.scope, self.result), self.count + 1)

        pending = journal / "unexpected.pending"
        self.write(pending, {})
        with self.assertRaisesRegex(ValueError, "unexpected upload, pending or cleanup journal"):
            a.verify_three_gib_retained_files(self.base, self.scope, self.result)
        pending.unlink()
        del manifest["Blocks"]["0"]
        self.write(manifest_path, manifest)
        with self.assertRaisesRegex(ValueError, "retained source references differ"):
            a.verify_three_gib_retained_files(self.base, self.scope, self.result)

    def test_native_terminal_report_binds_quota_and_cold_read(self):
        self.write_retained_uploads()
        parent = self.root.resolve()
        tools = parent / "tools"
        tools.mkdir()
        suffix, commit, invocation = "1" * 16, "b" * 40, "c" * 32
        unit = f"sberdav-v1-stock3gib-{suffix}-live"
        paths = {f"/var/lib/{unit}": parent, f"/var/lib/sberdav-stock3gib-tools-{commit[:7]}-{suffix}": tools}
        hashes = {name: self.write(tools / name, {"name": name})
                  for name in ("owner", "stock.test", "preflight", "run-quota-preflight.sh")}
        review_sha = self.write(tools / "prepared-review.json",
                                dict(scope=self.scope, source_commit=commit, hashes=hashes))
        controller_code_sha = self.write(tools / "run-native.py", {"name": "runner"})
        self.action.update(parent=str(parent), source_commit=commit, unit=unit,
                           phase="native-real-stock-3GiB-retained", cpu=1, memory_bytes=2 << 30,
                           swap_bytes=0, stage_bytes=768 << 20, total_stage_bytes=772 << 20,
                           maximum_payload_bytes=64_000_000_000,
                           prepared_review_sha256=review_sha, controller_sha256=controller_code_sha)
        ledger = dict(Version=1, Scope=self.scope, MaximumBytes=64_000_000_000,
                      ReservedBytes=15_000_000_000, AttemptedOps=9000)
        self.result.update(ledger=ledger, memory_peak_bytes="100000000", sampled_state_peak_allocated=1 << 30,
                           seed_disk_bytes=0, per_file_stage_ceiling_bytes=768 << 20,
                           total_stage_ceiling_bytes=772 << 20)
        self.write(self.base / "state/transfer-budget.json", ledger)
        self.seal()
        controller = dict(pass_result=True, mount_absent=True, test_exit=0, action_sha256=self.action_sha,
                          source_commit=commit, result_sha256=self.result_sha, memory_peak_bytes=110000000,
                          memory_events=dict.fromkeys(("low", "high", "max", "oom", "oom_kill", "oom_group_kill"), 0))
        self.write(parent / "controller-result.json", controller)
        log = parent / "live.log"
        log.write_text(f"LARGE_ORDINARY_COLD_FULL bytes={self.size} sha256={self.result['metadata_sha256']} erofs=true\n",
                       encoding="utf-8")
        service = unit + ".service"
        state = dict(MainPID="0", NRestarts="0", ActiveState="inactive", LoadState="not-found",
                     InvocationID="", Result="success", ExecMainStatus="0")
        manager = dict(UNIT=service, _SYSTEMD_UNIT="init.scope", _PID="1",
                       INVOCATION_ID=invocation, _BOOT_ID="d"*32)
        def terminal_journal(_):
            return "\n".join(json.dumps(row) for row in (
                dict(manager, MESSAGE_ID=unit_proof.STARTED, MESSAGE="Started " + service),
                dict(_SYSTEMD_UNIT=service, _SYSTEMD_INVOCATION_ID=invocation, _BOOT_ID="d"*32,
                     MESSAGE=json.dumps(controller)),
                dict(manager, MESSAGE_ID=unit_proof.DEACTIVATED, MESSAGE=service + ": Deactivated successfully."),
            )).encode()

        with patch.object(a, "Path", side_effect=lambda name: paths[name]), \
                patch.object(a, "terminal_state", return_value=state), \
                patch.object(a, "journal_bytes", side_effect=terminal_journal):
            proof = a.audit_native_three_gib(parent, self.action_sha, invocation)
            self.assertTrue(proof["controller_bound"])
            self.assertTrue(proof["quota_window_verified"])
            self.assertEqual(proof["ownership_receipts"], self.count+1)
            self.assertEqual(proof["total_stage_bytes"], 772 << 20)
            self.assertEqual(proof["sampled_state_peak_allocated"], 1 << 30)
            self.assertEqual(proof["seed_disk_bytes"], 0)
            for field, rejected in (("seed_disk_bytes", self.size),
                                    ("per_file_stage_ceiling_bytes", 769 << 20),
                                    ("total_stage_ceiling_bytes", 773 << 20)):
                with self.subTest(field=field):
                    changed = dict(self.result, **{field: rejected})
                    controller["result_sha256"] = self.write(self.result_path, changed)
                    self.write(parent / "controller-result.json", controller)
                    with self.assertRaisesRegex(ValueError, "storage profile differs"):
                        a.audit_native_three_gib(parent, self.action_sha, invocation)
            controller["result_sha256"] = self.write(self.result_path, self.result)
            self.write(parent / "controller-result.json", controller)
            log.write_text("cold read incomplete\n", encoding="utf-8")
            with self.assertRaisesRegex(ValueError, "full cold kernel proof missing"):
                a.audit_native_three_gib(parent, self.action_sha, invocation)


class NativeEnduranceEvidenceTest(unittest.TestCase):
    def setUp(self):
        scratch = tempfile.TemporaryDirectory()
        self.addCleanup(scratch.cleanup)
        self.action = Path(scratch.name) / "action.json"
        self.log = Path(scratch.name) / "terminal.log"
        self.plan = dict(profile="native-offline-two-stock-608MiB", source_commit="a" * 40, bundle_sha256="b" * 64,
                         unit="sberdav-v1-endurance-aaaaaaa", base="/var/lib/sberdav-v1-endurance-aaaaaaa",
                         live_unit_to_finish="sberdav-v1-stock512-" + "1" * 16 + "-live",
                         cpu=1, memory_limit_bytes=2 << 30, swap_limit_bytes=0, runtime_seconds=5100,
                         stage_bytes=32 << 20, sampled_stage_limit_bytes=48 << 20,
                         final_bytes=list(a.NATIVE_ENDURANCE_FINALS), network="loopback only",
                         credentials="inaccessible", cloud_calls=0, retain_failed_state=True)
        self.action.write_text(json.dumps(self.plan), encoding="utf-8")
        first, second = a.NATIVE_ENDURANCE_FINALS.values()
        self.terminal = (
            "VPS_OFFLINE_ENDURANCE_WAITING_FOR_512\n"
            "VPS_OFFLINE_ENDURANCE_STARTING\n"
            f"KERNEL_PREFLIGHT_PASS {a.NATIVE_ENDURANCE_TEST}\n"
            "OFFLINE_VPS_SHARED_STAGING_ENDURANCE_PASS\nVPS_OFFLINE_ENDURANCE_UNIT_EXIT=0\n"
            "MainPID=123456\nNRestarts=0\nActiveState=active\n/mnt/sberdisk sber: fuse.rclone ro,nosuid,nodev\n"
            "VPS_OFFLINE_ENDURANCE_MEMORY_PEAK_BYTES=2147741696\nlow 0\nhigh 0\nmax 24773\noom 0\noom_kill 0\noom_group_kill 0\n"
            "    ordinary_shared_staging_stock_test.go:293: SHARED_STAGING_BOTH_STOCKS_ADVANCED blocks=[16 27] peak_physical_bytes=34508800\n"
            f"    ordinary_shared_staging_stock_test.go:347: SHARED_STAGING_FINAL_VERIFIED bytes=335544337 sha256={first} sources=624\n"
            f"    ordinary_shared_staging_stock_test.go:347: SHARED_STAGING_FINAL_VERIFIED bytes=301989859 sha256={second} sources=617\n"
            "    ordinary_shared_staging_stock_test.go:370: SHARED_STAGING_NATIVE_FINALS_PASS bytes=637534196 sources=1241 "
            "staged_payload_limit=33554432 peak_physical_bytes=34508800 initial_free_bytes=0\n"
            f"--- PASS: {a.NATIVE_ENDURANCE_TEST} (1912.05s)\n"
        )

    def test_requires_both_checksums_overlap_and_zero_oom(self):
        self.log.write_bytes(self.terminal.replace("\n", "\r\n").encode("utf-16"))
        report = a.audit_native_endurance(self.action, self.log)
        self.assertEqual(report["final_bytes"], 637534196)
        self.assertEqual(report["memory_limit_events"], 24773)
        self.assertEqual(report["source_objects"], 1241)
        for field, change in (("oom 0", "oom 1"), ("[16 27]", "[15 27]"), ("sources=1241", "sources=1240"),
                              (a.NATIVE_ENDURANCE_FINALS[301989859], "f" * 64),
                              ("SHARED_STAGING_NATIVE_FINALS_PASS", "SHARED_STAGING_EXT4_FINALS_PASS"),
                              ("UNIT_EXIT=0", "UNIT_EXIT=1")):
            with self.subTest(field=field):
                self.log.write_text(self.terminal.replace(field, change), encoding="utf-8")
                with self.assertRaises(ValueError):
                    a.audit_native_endurance(self.action, self.log)

    def test_rejects_half_finished_run_or_changed_cpu(self):
        self.log.write_text(self.terminal.splitlines()[0], encoding="utf-8")
        with self.assertRaisesRegex(ValueError, "terminal state"):
            a.audit_native_endurance(self.action, self.log)
        self.log.write_text(self.terminal, encoding="utf-8")
        self.plan["cpu"] = 2
        self.action.write_text(json.dumps(self.plan), encoding="utf-8")
        with self.assertRaisesRegex(ValueError, "endurance plan"):
            a.audit_native_endurance(self.action, self.log)


if __name__ == "__main__":
    unittest.main()
