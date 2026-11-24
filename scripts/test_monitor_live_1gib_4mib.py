"""Cloud-free rejection tests for the exact pinned 1 GiB four-MiB tier."""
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

if __name__=="__main__":
    unittest.main()
