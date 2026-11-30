"""Regression coverage for retained GC review evidence and terminal proof."""

import copy
import json
from pathlib import Path
import shutil
import tempfile
import unittest
from unittest.mock import patch

import audit_retained_gc_review as gc
from audit_native_one_owner_lifecycle import BLOCK, FINAL_KEY, FINAL_SHA, SIZE, digest, owner_sha, sha
from native_terminal_unit_proof import DEACTIVATED, STARTED


class RetainedGCReviewFixture(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        base = Path(tmp.name)
        self.original = base / "original"
        self.snapshot = base / "snapshot"
        self.unit = "sberdav-test-gc-review.service"
        self.invocation = "1" * 32
        scope = "/_go_sberdisk_rwtest_v151lifecycle_" + "1" * 16
        infohash, ident, volume = "2" * 40, "3" * 32, "4" * 32

        def obj(key, sha256, size, file_id):
            return dict(Key=key, PathDigest=digest(scope + "\0" + key), SHA256=sha256,
                        Identity=dict(ID=file_id, Size=size))

        final = obj(FINAL_KEY, FINAL_SHA, SIZE, 7)
        source = obj(f"chunkfs/{volume}/block-{0:012d}-gen-{1:020d}", "5" * 64, BLOCK, 8)
        file = FINAL_KEY.removeprefix("files/")
        final_record = dict(Key=FINAL_KEY, SHA256=FINAL_SHA, Size=SIZE, Verified=True,
                            Pruning=False, GCDone=False, GCKey="")
        manifest = self.write(self.original / f"state/volumes/{ident}/manifest.json",
                              dict(VolumeID=volume, Blocks={"0": source}, Retired=None, Final=final_record))
        self.write(self.original / "state/tree.json", dict(CompletionQueue="/base/queue",
                   CompletionQueueID="6" * 32, PublicationPrefix="files"))
        self.write(self.original / "queue/binding.json", dict(State="/base/state", PublicationPrefix="files", GCProtocol=3))
        self.write(self.original / "queue/history" / (infohash + ".job"), dict(State="complete", InfoHash=infohash,
                   Entries=[dict(ID=ident, File=file, Size=SIZE, SHA256=FINAL_SHA)]))
        path_digest = digest(f"sberdisk-sandbox-upload-v1\0{scope}\0{scope}/{FINAL_KEY}")
        self.write(self.original / "journal" / f"{path_digest}-7.upload-owned",
                   dict(version=2, pathDigest=path_digest, fileId=7, fileBytes=SIZE,
                        sourceSha256=FINAL_SHA, ownerSha256=owner_sha(volume)))
        self.source_digest = digest(f"sberdisk-sandbox-upload-v1\0{scope}\0{scope}/{source['Key']}")
        self.write(self.original / "journal" / f"{self.source_digest}-8.upload-owned",
                   dict(version=1, pathDigest=self.source_digest, fileId=8, fileBytes=BLOCK,
                        sourceSha256=source["SHA256"]))
        ledger = dict(Version=1, Scope=scope, MaximumBytes=64_000_000_000, ReservedBytes=200, AttemptedOps=4)
        self.write(self.original / gc.LEDGER, ledger)
        proof = self.write(self.original / "retained-lifecycle-resume-01/source-proof.json",
                           dict(scope=scope, info_hash=infohash, final_key=FINAL_KEY,
                                final_sha256=FINAL_SHA, sources=[source]))
        shutil.copytree(self.original, self.snapshot)
        self.write(self.snapshot / gc.LEDGER, dict(ledger, ReservedBytes=200 + SIZE + BLOCK, AttemptedOps=10))
        self.seal = self.write(self.snapshot / "copy-review.json",
                               dict(version=1, authorization="preparation-only", scope=scope,
                                    copy=str(self.snapshot), original=str(self.original), ledger=ledger,
                                    inventory=gc.inventory(self.original), source_proof_sha256=sha(proof),
                                    source_objects=[source], source_bytes=BLOCK,
                                    final=dict(key=FINAL_KEY, sha256=FINAL_SHA, id=7, size=SIZE)))
        self.plan = dict(Version=1, DryRun=True, MutationAuthorized=False, RequiresFreshReview=True,
                         Backend="sberdisk", Scope=scope, InfoHash=infohash, State="/base/state", Queue="/base/queue",
                         QueueID="6" * 32, PublicationProtocol=1, PublicationPrefix="files", SourceObjects=1,
                         SourceBytes=BLOCK, FinalBytes=SIZE, QueueSHA256="a" * 64, NamespaceSHA256="b" * 64,
                         Manifests={ident: digest(manifest.read_text() + "\n")},
                         Files=[dict(ID=ident, VolumeID=volume, File=file, Final=final, Sources=[source],
                                     PublicationOwnerSHA256=owner_sha(volume))])
        self.state = dict(LoadState="not-found", ActiveState="inactive", MainPID="0", InvocationID="",
                          Result="success", ExecMainStatus="0", NRestarts="0")

    @staticmethod
    def write(path, obj):
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_bytes(json.dumps(obj, separators=(",", ":")).encode())
        return path


class RetainedGCReviewTest(RetainedGCReviewFixture):
    def audit(self, marker_sha=None, uid_offset=0):
        plan_sha = sha(self.write(self.snapshot / gc.PLAN, self.plan))
        manager = dict(UNIT=self.unit, _SYSTEMD_UNIT="init.scope", _PID="1",
                       INVOCATION_ID=self.invocation, _BOOT_ID="9" * 32)
        ledger = (self.snapshot / gc.LEDGER).stat()
        rows = [dict(manager, MESSAGE_ID=STARTED, MESSAGE="Started " + self.unit),
                dict(_SYSTEMD_UNIT=self.unit, _SYSTEMD_INVOCATION_ID=self.invocation, _BOOT_ID="9" * 32,
                     _UID=str(ledger.st_uid + uid_offset), _GID=str(ledger.st_gid),
                     MESSAGE=f"{gc.MARKER} files=1 source_objects=1 source_bytes={BLOCK} final_bytes={SIZE} "
                             f"plan_sha256={marker_sha or plan_sha} mutation_authorized=false"),
                dict(manager, MESSAGE_ID=DEACTIVATED, MESSAGE=self.unit + ": Deactivated successfully.")]
        journal = b"\n".join(json.dumps(row).encode() for row in rows)
        with patch.object(gc, "props", return_value=self.state), patch.object(gc, "journal_bytes", return_value=journal):
            return gc.audit(self.snapshot, sha(self.seal), self.unit, self.invocation)

    def test_exact_plan_and_ledger(self):
        report = self.audit()
        self.assertTrue(report["original_evidence_exact"])
        self.assertFalse(report["mutation_authorized"])
        self.assertEqual(report["source_objects"], 1)

    def test_changed_sources_and_final(self):
        base = copy.deepcopy(self.plan)
        for field, replacement in (("Sources", []), ("Final", dict(base["Files"][0]["Final"], SHA256="e" * 64))):
            with self.subTest(field=field), self.assertRaises(ValueError):
                self.plan = copy.deepcopy(base)
                self.plan["Files"][0][field] = replacement
                self.audit()
        self.plan = copy.deepcopy(base)
        self.plan["Files"][0]["Sources"][0]["Identity"]["ID"] += 1
        with self.assertRaisesRegex(ValueError, "original source identities differ"):
            self.audit()

    def test_evidence_changed(self):
        self.write(self.snapshot / "queue/binding.json", {})
        with self.assertRaisesRegex(ValueError, "copied evidence changed"):
            self.audit()

    def test_ledger_owner_differs_from_exact_invocation(self):
        with self.assertRaisesRegex(ValueError, "copied evidence changed"):
            self.audit(uid_offset=1)

    def test_ledger_does_not_cover_reads(self):
        ledger = json.loads((self.snapshot / gc.LEDGER).read_bytes())
        self.write(self.snapshot / gc.LEDGER, dict(ledger, ReservedBytes=201))
        with self.assertRaisesRegex(ValueError, "ledger lacks"):
            self.audit()

    def test_other_plan_digest_and_live_unit(self):
        with self.assertRaisesRegex(ValueError, "marker differs"):
            self.audit(marker_sha="0" * 64)
        self.state.update(LoadState="loaded", ActiveState="active", MainPID="31", InvocationID=self.invocation)
        with self.assertRaisesRegex(ValueError, "unit not terminal"):
            self.audit()


if __name__ == "__main__":
    unittest.main()
