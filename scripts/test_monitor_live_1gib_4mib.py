"""Cloud-free rejection tests for the exact pinned 1 GiB four-MiB tier."""
import hashlib
import json
from pathlib import Path
from tempfile import TemporaryDirectory
import unittest
from unittest.mock import patch

import monitor_live_1gib_4mib as m

NONCE="0aba11e510ad4e94"
NAME="go-sberdisk-fresh1024-"+NONCE
SCOPE="/_go_sberdisk_rwtest_v147large_"+NONCE

def action():
    return {
        "container":NAME,"scope":SCOPE,"volume":NAME+"-data",
        "pinned_commit":m.COMMIT,"source_archive_sha256":m.SOURCE_SHA,
        "live_helper_sha256":m.HELPER_SHA,"owner_sha256":m.OWNER_SHA,
        "live_test_fixture_sha256":m.WRAPPER_SHA,
        "parent_384_controller_sha256":m.PARENT_384_SHA,
        "original_offline_1gib_fixture_sha256":m.OFFLINE_GIB_SHA,
        "expected_bytes":m.SIZE,"block_bytes":m.BLOCK,
        "per_file_staging_ceiling_bytes":m.STAGE,
        "aggregate_stage_ceiling_bytes":m.AGGREGATE,
        "cumulative_payload_limit_bytes":m.CAP,
        "memory_limit_bytes":m.MEM,"cpus":2,
        "cloud_mutations":m.POLICY,
        "test_name":"TestLiveLargeStockOneGiBFourMiBReducedStage",
        "live_provider":True,"stock_transmission":True,
        "new_scope_no_prior_uploads":True,
        "original_uncertain_post_not_replayed":True,
        "full_pass_not_yet_established":True,
    }

def progress(state="running",mem=300_000_000,pending=1):
    return {
        "container":NAME,"status":state,"expected_bytes":m.SIZE,
        "oom_killed":False,"transmission_progress_pct":42.5,
        "sdk_pending_markers":pending,"source_or_final_upload_receipts":35,
        "current_cgroup_memory_bytes":mem,
        "memory_events":{"oom":0,"oom_kill":0},
        "ledger":{"maximum_bytes":m.CAP,"reserved_bytes":300_000_000,
                  "attempted_ops":81,"remaining_bytes":m.CAP-300_000_000},
    }

def publication():
    return {
        "real_provider":True,"stock":True,"size":m.SIZE,
        "automatic_final":True,"independent_full_final_sha":True,
        "cold_ro_ranges":3,"final_manifest_version":4,
        "per_file_stage_ceiling_bytes":m.STAGE,
        "total_stage_ceiling_bytes":m.AGGREGATE,
        "source_objects":257,"staged_records_at_hook":1257,
    }

def terminal():
    return {
        "passed":True,"exit":0,"phase":"stock-transmission-cloud-final",
        "runtime":"exited","oom":False,
        "helpers_terminal":True,"mount_absent":True,
        "jwt_discarded":True,"snapshot_copied":True,
        "peak_memory_bytes":1_200_000_000,
        "memory_events":{"oom":0,"oom_kill":0},
        "publication":publication(),
    }

class PinnedLiveMonitorTests(unittest.TestCase):
    def setUp(self):
        self.tmp=TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.folder=Path(self.tmp.name)/("fresh1gib-4mib-live-20261123-"+NONCE)
        self.folder.mkdir()
        self.file=self.folder/"action.json"
        self.file.write_text(json.dumps(action()),encoding="utf-8")

    def test_scope_and_binary_parameters_are_exact(self):
        m.validate_action(action(),self.folder.name)
        changes=(
            ("scope","/_go_sberdisk_rwtest_v147large_ffffffffffffffff"),
            ("volume","invalid"),("owner_sha256","0"*64),
            ("live_helper_sha256","0"*64),
            ("source_archive_sha256","0"*64),
            ("live_test_fixture_sha256","0"*64),
            ("original_offline_1gib_fixture_sha256","0"*64),
            ("parent_384_controller_sha256","0"*64),
            ("pinned_commit","not-reviewed"),("block_bytes",2<<20),
            ("per_file_staging_ceiling_bytes",256<<20),
            ("aggregate_stage_ceiling_bytes",200<<20),
            ("cumulative_payload_limit_bytes",m.CAP+1),
            ("memory_limit_bytes",4<<30),
            ("cpus",4),("cloud_mutations","purge"),
            ("live_provider",False),("stock_transmission",False),
            ("original_uncertain_post_not_replayed",False),
            ("full_pass_not_yet_established",False),
        )
        for field,wrong in changes:
            with self.subTest(field=field):
                a=action()
                a[field]=wrong
                with self.assertRaises(ValueError):
                    m.validate_action(a,self.folder.name)

    def test_fresh_visibility_profile_cannot_reuse_original_proof(self):
        prefix = "fresh1gib-4mib-visibility-fixed-live-20261124-"
        updated = dict(action(), **m.PROFILES[prefix])
        directory = prefix + NONCE
        m.validate_action(updated, directory)
        for field, wrong in (
            ("source_archive_base", m.COMMIT), ("owner_sha256", m.OWNER_SHA),
            ("original_offline_1gib_fixture_sha256", m.OFFLINE_GIB_SHA),
            ("timeout_seconds", 28891), ("image", "wrong-image"),
        ):
            with self.subTest(field=field), self.assertRaises(ValueError):
                m.validate_action(dict(updated, **{field: wrong}), directory)
        with self.assertRaises(ValueError):
            m.validate_action(updated, self.folder.name)
        with self.assertRaises(ValueError):
            m.validate_action(action(), directory)

    def test_canonical_native_profile_cannot_reuse_prior_archive_or_log(self):
        prior = m.PROFILES[m.NATIVE_PREFIX]
        current = dict(action(), **m.PROFILES[m.CANONICAL_PREFIX])
        directory = m.CANONICAL_PREFIX + NONCE
        m.validate_action(current, directory)
        for field in ("source_archive_sha256", "sealed_regression_log_sha256", "live_helper_sha256"):
            with self.subTest(field=field), self.assertRaisesRegex(ValueError, field):
                m.validate_action(dict(current, **{field: prior[field]}), directory)

    def test_running_never_claims_success(self):
        with patch.object(m.baseline,"monitor",return_value=progress()):
            report=m.observe(self.file)
        self.assertFalse(report["accepted"])
        self.assertEqual(report["provider_1gib_gate"],"IN_PROGRESS")
        self.assertEqual(report["torrent_progress_pct"],42.5)
        self.assertEqual(report["sdk_pending_markers"],1)

    def test_live_memory_oom_or_unknown_quarantine_fail_closed(self):
        for bad in (progress(mem=m.MEM+1),progress(pending=3),
                    dict(progress(),oom_killed=True),
                    dict(progress(),memory_events={"oom":1,"oom_kill":0})):
            with self.subTest(bad=bad):
                with patch.object(m.baseline,"monitor",return_value=bad):
                    with self.assertRaises(ValueError):
                        m.observe(self.file)

    def test_terminal_full_evidence_accepts_only_clean_retained_snapshot(self):
        saved=terminal()
        (self.folder/"result.json").write_text(json.dumps(saved),encoding="utf-8")
        snap=self.folder/"state"
        (snap/"state").mkdir(parents=True)
        (snap/"journal").mkdir()
        (snap/"queue").mkdir()
        (snap/"result.json").write_text(json.dumps(publication()),encoding="utf-8")
        (snap/"state/transfer-budget.json").write_text(
            json.dumps({"Scope":SCOPE,"MaximumBytes":m.CAP,"ReservedBytes":300000000,
                        "AttemptedOps":81}),encoding="utf-8")
        for n in range(258):
            (snap/"journal"/f"{n}.upload-owned").touch()
        finished=dict(progress(state="exited",pending=0),
                      source_or_final_upload_receipts=258)
        with patch.object(m.baseline,"monitor",return_value=finished):
            report=m.observe(self.file)
            self.assertTrue(report["accepted"])
            self.assertEqual(report["provider_1gib_gate"],"ACCEPTED")
        (snap/"journal"/"uncertain.pending").touch()
        with patch.object(m.baseline,"monitor",return_value=finished):
            with self.assertRaises(ValueError):
                m.observe(self.file)

    def test_final_missing_independent_sha_or_excess_memory_is_rejected(self):
        a=terminal()
        for kind in ("sha","memory","cold","oom","stage","source"):
            with self.subTest(kind=kind):
                row=json.loads(json.dumps(a))
                if kind=="sha": row["publication"]["independent_full_final_sha"]=False
                if kind=="memory": row["peak_memory_bytes"]=m.MEM+1
                if kind=="cold": row["publication"]["cold_ro_ranges"]=2
                if kind=="oom": row["memory_events"]["oom_kill"]=1
                if kind=="stage": row["publication"]["total_stage_ceiling_bytes"]=m.AGGREGATE+1
                if kind=="source": row["publication"]["source_objects"]=0
                with self.assertRaises(ValueError):
                    m.accepted_final(row,progress(state="exited",pending=0),
                                     self.folder/"state")

    def test_staged_terminal_proves_ext4_and_exact_sources_without_forcing_block_uploads(self):
        folder = self.folder.parent / (m.STAGED_PREFIX + NONCE)
        snapshot = folder / "state"
        journal = snapshot / "journal"
        journal.mkdir(parents=True)
        (snapshot / "queue").mkdir()
        mid, vid, owner = "a" * 32, "b" * 32, "e" * 64
        manifest_path = snapshot / "state/volumes" / mid / "manifest.json"
        manifest_path.parent.mkdir(parents=True)

        def write(path, data):
            path.write_text(json.dumps(data), encoding="utf-8")

        def entry(key, object_id, size):
            return {"Key": key, "Identity": {"ID": object_id, "Size": size},
                    "SHA256": f"{object_id:064x}",
                    "PathDigest": hashlib.sha256((SCOPE + "\0" + key).encode()).hexdigest()}

        final = entry("files/large-ordinary.bin", 1, m.SIZE)
        sources = [entry(f"chunkfs/{vid}/block-{n:012}-gen-00000000000000000001", n + 2, m.BLOCK)
                   for n in range(221)]
        plan = dict(Version=1, PublicationProtocol=1, Scope=SCOPE, Backend="sberdisk", DryRun=True,
                    MutationAuthorized=False, RequiresFreshReview=True, FinalBytes=m.SIZE,
                    SourceBytes=len(sources) * m.BLOCK, SourceObjects=len(sources),
                    Files=[dict(ID=mid, VolumeID=vid, Final=final, Sources=sources, PublicationOwnerSHA256=owner)])
        plan_path = snapshot / "retained-plan.json"
        write(plan_path, plan)
        plan_sha = hashlib.sha256(plan_path.read_bytes()).hexdigest()
        plan_log = snapshot / "retained-plan.log"
        plan_log.write_text(f"CHUNKFS_GC_PLAN_READONLY_PASS plan_sha256={plan_sha}\n", encoding="utf-8")
        final_receipt = None
        for obj in [final, *sources]:
            key = obj["Key"]
            path_sha = hashlib.sha256(f"sberdisk-sandbox-upload-v1\0{SCOPE}\0{SCOPE}/{key}".encode()).hexdigest()
            receipt = dict(pathDigest=path_sha, fileId=obj["Identity"]["ID"], fileBytes=obj["Identity"]["Size"],
                           sourceSha256=obj["SHA256"], version=2 if obj is final else 1)
            path = journal / f'{path_sha}-{receipt["fileId"]}.upload-owned'
            if obj is final:
                receipt["ownerSha256"] = owner
                final_receipt = path
            write(path, receipt)
        manifest = dict(Version=4, VolumeID=vid, BlockBytes=m.BLOCK, Size=m.SIZE, Pending=None, Records=[],
                        PublicationKey=final["Key"],
                        Final=dict(Verified=True, Key=final["Key"], Size=m.SIZE, SHA256=final["SHA256"]),
                        Blocks={str(n): {"Key": s["Key"], "SHA256": s["SHA256"]} for n, s in enumerate(sources[:-1])},
                        Retired=[{"Key": sources[-1]["Key"], "SHA256": sources[-1]["SHA256"]}])
        write(manifest_path, manifest)
        ledger = {"Scope": SCOPE, "MaximumBytes": m.CAP, "ReservedBytes": 300000000, "AttemptedOps": 81}
        write(snapshot / "state/transfer-budget.json", ledger)
        result = terminal()
        result["native_filesystem"] = "ext4"
        result["publication"].update(metadata_sha256=final["SHA256"], source_bytes=plan["SourceBytes"],
                                     source_objects=len(sources), ledger=ledger)
        write(snapshot / "result.json", result["publication"])
        write(folder / "result.json", result)
        action_file = folder / "action.json"
        write(action_file, dict(action(), **m.PROFILES[m.STAGED_PREFIX]))
        finished = dict(progress(state="exited", pending=0), source_or_final_upload_receipts=len(sources) + 1)
        with patch.object(m.baseline, "monitor", return_value=finished):
            report = m.observe(action_file)
            self.assertEqual(report["provider_1gib_gate"], "ACCEPTED")
            self.assertEqual(report["retained_plan_sha256"], plan_sha)
            self.assertEqual(report["exact_owned_receipts"], len(sources) + 1)
            write(folder / "result.json", dict(result, native_filesystem="overlay"))
            with self.assertRaisesRegex(ValueError, "native ext4"):
                m.observe(action_file)
            write(folder / "result.json", result)
            original = final_receipt.read_bytes()
            wrong_owner = json.loads(original)
            wrong_owner["ownerSha256"] = "0" * 64
            write(final_receipt, wrong_owner)
            with self.assertRaisesRegex(ValueError, "ownership receipt differs"):
                m.observe(action_file)
            final_receipt.write_bytes(original)
            manifest["Retired"] = []
            write(manifest_path, manifest)
            with self.assertRaisesRegex(ValueError, "retained source references differ"):
                m.observe(action_file)
            manifest["Retired"] = [{"Key": sources[-1]["Key"], "SHA256": sources[-1]["SHA256"]}]
            write(manifest_path, manifest)

            native = folder.rename(folder.parent / (m.NATIVE_PREFIX + NONCE))
            profile = m.PROFILES[m.NATIVE_PREFIX]
            native_action = native / "action.json"
            updated = dict(action(), **profile)
            with self.assertRaisesRegex(ValueError, "sealed_regression_log_sha256"):
                m.validate_action(dict(updated, sealed_regression_log_sha256="0" * 64), native.name)
            write(native_action, updated)
            with self.assertRaisesRegex(ValueError, "missing native terminal stock proof"):
                m.observe(native_action)
            log = b"terminal stock evidence\n"
            (native / "stock.log").write_bytes(log)
            (native / "stock.exit").write_bytes(b"0\n")
            write(native / "result.json", dict(result, native_evidence_copied=True,
                                               native_log_sha256=hashlib.sha256(log).hexdigest()))
            self.assertEqual(m.observe(native_action)["provider_1gib_gate"], "ACCEPTED")
            (native / "stock.log").write_bytes(log + b"changed\n")
            with self.assertRaisesRegex(ValueError, "native stock log differs"):
                m.observe(native_action)

if __name__=="__main__":
    unittest.main()
