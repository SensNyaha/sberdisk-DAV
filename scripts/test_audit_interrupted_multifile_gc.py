"""Hermetic mutation tests for read-only interrupted 106-source GC audit."""
import copy
import hashlib
import json
from pathlib import Path
import tempfile
import unittest

from audit_interrupted_multifile_gc import AuditError, verify


def save(path, obj):
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(json.dumps(obj, indent=2) + "\n", encoding="utf-8")


def fixture(root: Path):
    scope = "/_test_scoped_source_only"
    files = []
    for index, count in enumerate((34, 72)):
        volume = "a" * 32 if index == 0 else "b" * 32
        sources = []
        for n in range(count):
            sources.append({
                "Key": f"chunkfs/{volume}/block-{n:012d}-gen-{n+1000:020d}",
                "PathDigest": f"{10000+n+index*100:064x}",
                "SHA256": f"{20000+n+index*100:064x}",
                "Identity": {"ID": 1000000+index*1000+n, "Size": 2097152},
            })
        name = ["alpha.bin", "nested/beta.bin"][index]
        final = {"Key": "files/"+name, "PathDigest": f"{30000+index:064x}",
                 "SHA256": f"{40000+index:064x}",
                 "Identity": {"ID": 500000+index,
                              "Size": [167772123, 234881077][index]}}
        files.append({"File": name, "ID": volume, "VolumeID": volume,
                      "Sources": sources, "Final": final,
                      "PublicationOwnerSHA256": f"{60000+index:064x}"})
    plan = {
        "Version": 1, "Backend": "sberdisk", "Scope": scope,
        "DryRun": True, "MutationAuthorized": False,
        "RequiresFreshReview": True, "SourceObjects": 106,
        "SourceBytes": 222298112, "FinalBytes": 402653200,
        "Files": files,
    }
    plan_path = root / "snapshot" / "review.json"
    save(plan_path, plan)
    digest = hashlib.sha256(plan_path.read_bytes()).hexdigest()
    sources = [s for f in files for s in f["Sources"]]
    keys = [s["Key"] for s in sources]
    # Reproduce SDK domain-separated ownership and pre-delete receipts.
    journal = root / "snapshot" / "journal"
    for obj in [*sources, *(f["Final"] for f in files)]:
        full = scope + "/" + obj["Key"]
        sdk_digest = hashlib.sha256(("sberdisk-sandbox-upload-v1" +
                                     chr(0) + scope + chr(0) + full).encode()).hexdigest()
        identity = obj["Identity"]
        upload = {
            "version": 2 if obj["Key"].startswith("files/") else 1,
            "pathDigest": sdk_digest, "fileId": identity["ID"],
            "fileBytes": identity["Size"], "sourceSha256": obj["SHA256"],
        }
        if upload["version"] == 2:
            upload["ownerSha256"] = next(
                file["PublicationOwnerSHA256"] for file in files
                if file["Final"]["Key"] == obj["Key"])
        save(journal / f'{sdk_digest}-{identity["ID"]}.upload-owned', upload)
        if obj["Key"] in keys[:48]:
            save(journal / (sdk_digest + ".trash-owned"), {
                "version": 1, "pathDigest": sdk_digest,
                "fileId": identity["ID"], "fileBytes": identity["Size"],
            })
    for file in files:
        remain = {str(index): {"Key": source["Key"], "SHA256": source["SHA256"]}
                  for index, source in enumerate(file["Sources"])
                  if source["Key"] not in keys[:48]}
        expected = file["Final"]
        save(root / "snapshot/state/volumes" / file["ID"] / "manifest.json", {
            "Version": 4, "VolumeID": file["VolumeID"],
            "BlockBytes": 2097152, "Size": expected["Identity"]["Size"],
            "Blocks": remain, "Retired": None, "Records": None, "Pending": None,
            "Final": {
                "Key": expected["Key"], "SHA256": expected["SHA256"],
                "Size": expected["Identity"]["Size"],
                "Verified": True, "Pruning": True,
                "GCDone": len(remain) == 0, "GCKey": "",
            },
        })
    groups = [keys[i:i+24] for i in range(0, 106, 24)]
    action = {
        "gc_plan_sha256": digest, "scope": scope,
        "max_upload_posts": 0, "max_purge_posts": 0,
        "no_replay_after_unknown": True,
        "max_sources_per_pass": 24, "per_pass_limits": [24,24,24,24,10],
        "max_soft_delete_posts": 106,
        "exact_soft_delete_targets": sources,
        "protected_finals": {f["Final"]["Key"]: f["Final"] for f in files},
        "expected_delete_keys_per_pass": groups,
    }
    save(root / "action.json", action)
    q = root / "snapshot" / "queue"
    save(q / "gc-active.json", {"Version": 1, "PlanSHA256": digest})
    last = None
    for idx, count in enumerate((24, 48), 1):
        attempts = {k: "confirmed" for k in keys[:count]}
        last = {
            "Version": 1, "Phase": "paused", "PlanSHA256": digest,
            "MaxSourcesPerPass": 24, "Plan": plan, "Attempts": attempts,
            "ExecutionQueueSHA256": "f" * 64,
        }
        save(root / f"pass-{idx}-tx.json", last)
        (root / f"pass-{idx}.log").write_text(
            "CHUNKFS_GC_EXECUTION_LOCAL_COMMIT phase=paused "
            f"confirmed_objects={count} approval_sha256={digest}\n",
            encoding="utf-8")
    current = copy.deepcopy(last)
    current["Phase"] = "blocked"
    save(q / f"gc-tx-{digest}.json", current)
    save(root / "result.json", {
        "passed": False, "phase": "soft-delete-pass-3",
        "runtime": "exited", "oom": False,
        "jwt_discarded": True, "snapshot_copied": True,
        "pass_1": {"confirmed_total": 24},
        "pass_2": {"confirmed_total": 48},
    })
    (root / "pass-3.log").write_text(
        "CHUNKFS_PROVIDER_FAILURE http=502 uncertain=true stage=metadata cause=http\n"
        "GC execution/recovery stopped; never replay uncertain POST\n",
        encoding="utf-8")
    return digest


class PausedGCAuditTest(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.root = Path(self.tmp.name)
        self.digest = fixture(self.root)

    def read(self, rel):
        return json.loads((self.root / rel).read_bytes())

    def update(self, rel, fn):
        obj = self.read(rel)
        fn(obj)
        save(self.root / rel, obj)

    def test_exact_blocked_chain_is_safe_but_not_accepted(self):
        before = (self.root / "pass-2-tx.json").read_bytes()
        out = verify(self.root, self.digest)
        self.assertEqual(out["audit"], "PASS")
        self.assertEqual(out["confirmed_receipt_objects"], 48)
        self.assertEqual(out["unconfirmed_remaining"], 58)
        self.assertEqual(out["provider_cleanup"], "BLOCKED_REVIEW_REQUIRED")
        self.assertEqual(out["third_pass_attempts_added"], 0)
        self.assertFalse(out["resume_authorized"])
        self.assertFalse(out["permanent_purge_authorized"])
        self.assertEqual((self.root / "pass-2-tx.json").read_bytes(), before)

    def test_refuse_wrong_external_approval(self):
        with self.assertRaises(AuditError):
            verify(self.root, "0" * 64)

    def test_refuse_missing_fence(self):
        (self.root / "snapshot/queue/gc-active.json").unlink()
        with self.assertRaises(FileNotFoundError):
            verify(self.root, self.digest)

    def test_refuse_new_attempt_after_second_checkpoint(self):
        rel = "snapshot/queue/gc-tx-"+self.digest+".json"
        third = self.read("action.json")["expected_delete_keys_per_pass"][2][0]
        self.update(rel, lambda obj: obj["Attempts"].update({third: "intent"}))
        with self.assertRaises(AuditError):
            verify(self.root, self.digest)

    def test_refuse_controller_false_success(self):
        self.update("result.json", lambda obj: obj.update({"passed": True}))
        with self.assertRaises(AuditError):
            verify(self.root, self.digest)

    def test_refuse_protected_final_in_delete_schedule(self):
        self.update("action.json", lambda obj: obj["expected_delete_keys_per_pass"][0].__setitem__(0, "files/alpha.bin"))
        with self.assertRaises(AuditError):
            verify(self.root, self.digest)

    def test_refuse_receipt_regression(self):
        self.update("pass-2-tx.json", lambda obj: obj["Attempts"].pop(next(iter(obj["Attempts"]))))
        with self.assertRaises(AuditError):
            verify(self.root, self.digest)

    def test_refuse_invalid_failed_log(self):
        (self.root / "pass-3.log").write_text(
            "CHUNKFS_GC_EXECUTION_LOCAL_COMMIT phase=complete\n", encoding="utf-8")
        with self.assertRaises(AuditError):
            verify(self.root, self.digest)

    def test_refuse_permission_escalation(self):
        self.update("action.json", lambda obj: obj.update({"max_purge_posts": 1}))
        with self.assertRaises(AuditError):
            verify(self.root, self.digest)

    def test_refuse_changed_source_identity(self):
        self.update("action.json", lambda obj: obj["exact_soft_delete_targets"][0]["Identity"].update({"ID": 6}))
        with self.assertRaises(AuditError):
            verify(self.root, self.digest)

    def test_refuse_queue_switch_between_passes(self):
        self.update("pass-2-tx.json", lambda obj: obj.update({"ExecutionQueueSHA256": "e" * 64}))
        with self.assertRaises(AuditError):
            verify(self.root, self.digest)

    def test_refuse_edit_of_sealed_review(self):
        self.update("snapshot/review.json", lambda obj: obj.update({"SourceObjects": 105}))
        with self.assertRaises(AuditError):
            verify(self.root, self.digest)

    def first_receipt(self, glob):
        return "snapshot/journal/" + next(
            (self.root / "snapshot/journal").glob(glob)).name

    def test_refuse_missing_confirmed_soft_delete_receipt(self):
        (self.root / self.first_receipt("*.trash-owned")).unlink()
        with self.assertRaises(AuditError):
            verify(self.root, self.digest)

    def test_refuse_unknown_extra_soft_delete_receipt(self):
        save(self.root / "snapshot/journal/extra.trash-owned", {
            "version": 1, "pathDigest": "f" * 64,
            "fileId": 987654, "fileBytes": 2097152,
        })
        with self.assertRaises(AuditError):
            verify(self.root, self.digest)

    def test_refuse_changed_exact_soft_delete_id(self):
        self.update(self.first_receipt("*.trash-owned"),
                    lambda obj: obj.update({"fileId": obj["fileId"] + 1}))
        with self.assertRaises(AuditError):
            verify(self.root, self.digest)

    def test_refuse_changed_soft_delete_size(self):
        self.update(self.first_receipt("*.trash-owned"),
                    lambda obj: obj.update({"fileBytes": 0}))
        with self.assertRaises(AuditError):
            verify(self.root, self.digest)

    def test_refuse_missing_original_upload_receipt(self):
        (self.root / self.first_receipt("*.upload-owned")).unlink()
        with self.assertRaises(AuditError):
            verify(self.root, self.digest)

    def test_refuse_changed_upload_source_sha(self):
        self.update(self.first_receipt("*.upload-owned"),
                    lambda obj: obj.update({"sourceSha256": "0" * 64}))
        with self.assertRaises(AuditError):
            verify(self.root, self.digest)

    def test_refuse_downgraded_final_ownership_receipt(self):
        upload = next(p for p in (self.root / "snapshot/journal").glob("*.upload-owned")
                      if json.loads(p.read_bytes())["version"] == 2)
        self.update("snapshot/journal/" + upload.name,
                    lambda obj: obj.update({"version": 1}))
        with self.assertRaises(AuditError):
            verify(self.root, self.digest)

    def test_refuse_changed_final_owner_receipt(self):
        upload = next(p for p in (self.root / "snapshot/journal").glob("*.upload-owned")
                      if json.loads(p.read_bytes())["version"] == 2)
        self.update("snapshot/journal/" + upload.name,
                    lambda obj: obj.update({"ownerSha256": "0" * 64}))
        with self.assertRaises(AuditError):
            verify(self.root, self.digest)

    def test_refuse_pending_sdk_marker(self):
        (self.root / "snapshot/journal/unresolved.pending").write_text(
            "unknown outcome", encoding="utf-8")
        with self.assertRaises(AuditError):
            verify(self.root, self.digest)

    def test_refuse_unexpected_sdk_journal_file(self):
        (self.root / "snapshot/journal/unreviewed.receipt").write_text(
            "unexpected", encoding="utf-8")
        with self.assertRaises(AuditError):
            verify(self.root, self.digest)

    def manifest_file(self, volume):
        return "snapshot/state/volumes/" + volume * 32 + "/manifest.json"

    def test_refuse_disappeared_unconfirmed_source_reference(self):
        self.update(self.manifest_file("b"),
                    lambda obj: obj["Blocks"].pop(next(iter(obj["Blocks"]))))
        with self.assertRaises(AuditError):
            verify(self.root, self.digest)

    def test_refuse_reintroduced_confirmed_source_reference(self):
        old = self.read("snapshot/review.json")["Files"][0]["Sources"][0]
        self.update(self.manifest_file("a"),
                    lambda obj: obj["Blocks"].update({
                        "0": {"Key": old["Key"], "SHA256": old["SHA256"]}}))
        with self.assertRaises(AuditError):
            verify(self.root, self.digest)

    def test_refuse_early_complete_flag_for_partial_final(self):
        self.update(self.manifest_file("b"),
                    lambda obj: obj["Final"].update({"GCDone": True}))
        with self.assertRaises(AuditError):
            verify(self.root, self.digest)

    def test_refuse_cleared_gcdone_for_finished_first_file(self):
        self.update(self.manifest_file("a"),
                    lambda obj: obj["Final"].update({"GCDone": False}))
        with self.assertRaises(AuditError):
            verify(self.root, self.digest)

    def test_refuse_modified_retained_source_sha(self):
        def corrupt(obj):
            first = next(iter(obj["Blocks"].values()))
            first["SHA256"] = "0" * 64
        self.update(self.manifest_file("b"), corrupt)
        with self.assertRaises(AuditError):
            verify(self.root, self.digest)

    def test_refuse_new_pending_block_in_manifest(self):
        self.update(self.manifest_file("b"),
                    lambda obj: obj.update({"Pending": {"Key": "unknown"}}))
        with self.assertRaises(AuditError):
            verify(self.root, self.digest)

    def test_refuse_modified_final_metadata(self):
        self.update(self.manifest_file("a"),
                    lambda obj: obj["Final"].update({"Verified": False}))
        with self.assertRaises(AuditError):
            verify(self.root, self.digest)


if __name__ == "__main__":
    unittest.main()
