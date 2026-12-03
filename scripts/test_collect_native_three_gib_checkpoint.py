import hashlib
import json
import os
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch

import collect_native_three_gib_checkpoint as checkpoint
from collect_native_one_owner_lifecycle import checkpoint_inventory, sha
from native_terminal_unit_proof import STARTED, UNIT_FAILED


class NativeThreeGiBCheckpointTest(unittest.TestCase):
    def setUp(self):
        root = Path(self.enterContext(tempfile.TemporaryDirectory())).resolve()
        self.parent, self.output = root/"actor", root/"report"
        self.output.mkdir()
        self.base = self.parent/"large-ordinary"
        scope = "/_go_sberdisk_rwtest_v150large_" + "1"*16
        volume = "2"*32
        self.action = dict(scope=scope, unit="sberdav-v1-stock3gib-" + "1"*16 + "-live",
                           source_commit="3"*40, block_bytes=4<<20, file_bytes=(3<<30)-37,
                           maximum_payload_bytes=64_000_000_000, stage_bytes=768<<20)
        action_path = self.parent/"action.json"
        self.put(action_path, self.action)
        self.action_sha = sha(action_path)
        self.invocation, self.boot = "4"*32, "5"*32
        self.controller = dict(action_sha256=self.action_sha, source_commit=self.action["source_commit"],
                               pass_result=False, test_exit=1)
        self.put(self.parent/"controller-result.json", self.controller)
        self.put(self.base/"state/transfer-budget.json", dict(Version=1, Scope=scope,
                 MaximumBytes=self.action["maximum_payload_bytes"], ReservedBytes=8<<20, AttemptedOps=2))

        payload = b"staged-by-stock"
        local = self.base/"state/volumes"/volume
        self.stage = local/"stage/record-00000000000000000009.bin"
        self.stage.parent.mkdir(parents=True)
        self.stage.write_bytes(payload)
        source = f"chunkfs/{volume}/block-000000000000-gen-00000000000000000007"
        pd = checkpoint.digest("sberdisk-sandbox-upload-v1\0" + scope + "\0" + scope + "/" + source)
        self.receipt = self.base/"journal"/f"{pd}-17.upload-owned"
        self.put(self.receipt, dict(version=1, pathDigest=pd, fileId=17, fileBytes=4<<20, sourceSha256="a"*64))
        self.put(self.base/"journal"/("b"*64 + ".pending"), {"version": 4})
        self.put(local/"manifest.json", dict(VolumeID=volume, Version=1, BlockBytes=4<<20, Size=8<<20, Seq=9,
                 Blocks={"0": dict(Key=source, SHA256="a"*64)}, Retired=None,
                 Records=[dict(Seq=9, Block=1, Offset=0, Length=len(payload),
                               SHA256=hashlib.sha256(payload).hexdigest())],
                 Pending=dict(Block=1), Final=None))

        unit = self.action["unit"] + ".service"
        manager = dict(UNIT=unit, _SYSTEMD_UNIT="init.scope", _PID="1",
                       INVOCATION_ID=self.invocation, _BOOT_ID=self.boot)
        raw = "\n".join(json.dumps(row) for row in (
            dict(manager, MESSAGE_ID=STARTED, MESSAGE="Started " + unit),
            dict(_SYSTEMD_UNIT=unit, _SYSTEMD_INVOCATION_ID=self.invocation, _BOOT_ID=self.boot,
                 MESSAGE=json.dumps(self.controller)),
            dict(manager, MESSAGE_ID=UNIT_FAILED, MESSAGE=unit + ": Failed with result 'exit-code'."),
        )).encode()
        state = dict(MainPID="0", NRestarts="0", ActiveState="failed", LoadState="loaded",
                     InvocationID=self.invocation, Result="exit-code", ExecMainStatus="1")
        self.enterContext(patch.object(checkpoint, "native_three_gib_paths",
                                       return_value=(self.action, self.base, root/"tools")))
        self.enterContext(patch.object(checkpoint, "verify_native_three_gib_build"))
        self.state = self.enterContext(patch.object(checkpoint, "terminal_state", return_value=state))
        self.journal = self.enterContext(patch.object(checkpoint, "journal_bytes", return_value=raw))

    def put(self, path, value):
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_text(json.dumps(value), encoding="utf-8")

    def verify(self):
        return checkpoint.verify_checkpoint(self.parent, self.base, self.action, checkpoint_inventory(self.parent))

    def test_partial_checkpoint_matches_staging_and_source_receipt(self):
        report = self.verify()
        self.assertEqual(report["staged_payload_bytes"], len(b"staged-by-stock"))
        self.assertEqual(report["source_receipts_verified"], 1)
        self.assertEqual(report["sdk_pending"], 1)
        self.assertTrue(report["volume_pending"])
        self.assertFalse(report["final_present"])
        self.put(self.receipt, dict(json.loads(self.receipt.read_bytes()), sourceSha256="c"*64))
        with self.assertRaisesRegex(ValueError, "receipt binding differs"):
            self.verify()

    def test_active_actor_refuses_before_creating_output(self):
        self.state.side_effect = ValueError("unit is active or identity differs")
        with self.assertRaisesRegex(ValueError, "unit is active"):
            checkpoint.collect(self.parent, self.output, self.action_sha, self.invocation)
        self.assertEqual(list(self.output.iterdir()), [])

    @unittest.skipUnless(hasattr(os, "O_DIRECTORY"), "native Linux checkpoint directory sync")
    def test_damaged_failure_preserves_evidence_without_acceptance(self):
        self.stage.write_bytes(b"corrupted-stock")
        original = checkpoint_inventory(self.parent)
        raw = self.journal.return_value
        reordered = "\n".join(json.dumps(json.loads(line), sort_keys=True) for line in raw.splitlines()).encode()
        self.assertNotEqual(raw, reordered)
        self.journal.side_effect = [raw, reordered]
        summary = checkpoint.collect(self.parent, self.output, self.action_sha, self.invocation)
        self.assertFalse(summary["terminal_success"])
        self.assertFalse(summary["acceptance_proved"])
        self.assertFalse(summary["local_checkpoint_verified"])
        self.assertEqual(sha(self.output/"inventory.json"), summary["inventory_sha256"])
        report = json.loads((self.output/"checkpoint.json").read_bytes())
        self.assertIn("staged payload differs", report["checkpoint_error"])
        self.assertEqual(original, checkpoint_inventory(self.parent))
        with self.assertRaisesRegex(ValueError, "already exists"):
            checkpoint.collect(self.parent, self.output, self.action_sha, self.invocation)

    def test_changed_terminal_rows_cannot_seal_a_checkpoint(self):
        raw = self.journal.return_value
        self.journal.side_effect = [raw, raw.replace(b"Started", b"Restarted")]
        with self.assertRaisesRegex(ValueError, "terminal journal changed"):
            checkpoint.collect(self.parent, self.output, self.action_sha, self.invocation)
        self.assertEqual(list(self.output.iterdir()), [])
