"""Read-only acceptance auditor for retained v148 live multifile and 4 MiB offline 1 GiB.

Never contacts SberDisk or Docker, never modifies original trial evidence.
Historical original sha/content is checked against immutable receipt bindings.
"""
import argparse
import hashlib
import json
from pathlib import Path
import re

HEX = re.compile(r"^[0-9a-f]{64}$")
FILES = {
    "files/large-bundle/alpha.bin": 167772123,
    "files/large-bundle/nested/beta.bin": 234881077,
}
SCOPE = "/_go_sberdisk_rwtest_v148multifile_1d1a018923e34d00"
CONTAINER = "go-sberdisk-fresh384-multifile-1d1a018923e34d00"


def require(value, why):
    if not value:
        raise ValueError(why)


def read(file):
    return json.loads(file.read_bytes())


def sha(raw):
    return hashlib.sha256(raw).hexdigest()


def validate_multifile(action, result, review, manifests, receipts, log):
    require(action["container"] == CONTAINER and action["scope"] == SCOPE
            and action["volume"] == CONTAINER + "-data"
            and action["build"]["commit"] == "41f1e6f176a05147d3f5fc09bc10a423fd2036a9"
            and action["only_new_scope_writes"] is True and action["delete_or_purge"] is False
            and action["exact_finals"] == FILES
            and action["payload_limit"] == 12000000000 and action["memory_limit"] == (2 << 30)
            and action["total_stage_bytes"] == (192 << 20)
            and action["block_bytes"] == (2 << 20),
            "unexpected live scope/binary/size/resource/mutation policy")
    require(result["passed"] is True and result["exit"] == 0
            and result["runtime"] == "exited" and result["oom"] is False
            and result["helpers_terminal"] is True
            and result["jwt_discarded"] is True and result["mount_absent"] is True
            and result["snapshot_copied"] is True and result["erofs"] is True
            and result["exact_finals"] is True and result["cold_ranges"] == 6
            and result["source_objects"] == 106
            and result["final_bytes"] == sum(FILES.values())
            and 0 < result["peak_memory_bytes"] <= action["memory_limit"],
            "terminal cloud/FUSE/resource gates not met")
    budget = result["ledger"]
    require(budget["Scope"] == SCOPE and budget["MaximumBytes"] == action["payload_limit"]
            and budget["ReservedBytes"] == 2541944880 and budget["AttemptedOps"] == 970,
            "transfer ledger mismatch")
    require(review["Scope"] == SCOPE and review["Backend"] == "sberdisk"
            and review["DryRun"] is True and review["MutationAuthorized"] is False
            and review["RequiresFreshReview"] is True,
            "GC plan is not read-only or wrong scope")
    require(len(manifests) == 2 and len(review["Files"]) == 2
            and len(receipts) == 108, "incomplete manifest/review/receipts")
    seen_ids, confirmed = set(), set()
    source_count, source_bytes = 0, 0
    for row in review["Files"]:
        final = row["Final"]
        key = final["Key"]
        require(key in FILES and key not in confirmed
                and final["Identity"]["Size"] == FILES[key]
                and HEX.fullmatch(final["SHA256"])
                and final["Identity"]["ID"] > 0
                and HEX.fullmatch(final["PathDigest"]), "unexpected protected final")
        confirmed.add(key)
        require(row["VolumeID"] in manifests, "missing reviewed manifest")
        manifest = manifests[row["VolumeID"]]
        require(manifest["VolumeID"] == row["VolumeID"]
                and manifest["Version"] == 4
                and manifest["Final"]["Verified"] is True
                and manifest["Final"]["Key"] == key
                and manifest["Final"]["Size"] == FILES[key]
                and manifest["Final"]["SHA256"] == final["SHA256"]
                and manifest["Pending"] is None
                and not manifest["Records"], "manifest final not verified")
        entries = [final] + row["Sources"]
        for entry in entries:
            identity = entry["Identity"]
            digest = entry["PathDigest"]
            require(HEX.fullmatch(digest) and HEX.fullmatch(entry["SHA256"])
                    and identity["ID"] not in seen_ids
                    and identity["ID"] > 0, "duplicate or malformed exact object")
            seen_ids.add(identity["ID"])
            # GC review PathDigest and SDK journal pathDigest have distinct
            # domain-separated contracts. Bind the SDK receipt to the exact
            # original cloud path using the SDK's own scoped v1 digest.
            absolute_path = SCOPE + "/" + entry["Key"]
            sdk_digest = sha(("sberdisk-sandbox-upload-v1\\0" + SCOPE +
                             "\\0" + absolute_path).replace("\\0", "\x00").encode())
            marker = f'{sdk_digest}-{identity["ID"]}.upload-owned'
            require(marker in receipts, "missing matching scoped SDK owned receipt")
            proof = receipts[marker]
            require(proof["pathDigest"] == sdk_digest
                    and proof["sourceSha256"] == entry["SHA256"]
                    and proof["fileId"] == identity["ID"]
                    and proof["fileBytes"] == identity["Size"],
                    "mismatched provider ID/size/SHA receipt")
            if entry is not final:
                require(entry["Key"].startswith("chunkfs/" + row["VolumeID"] + "/")
                        and identity["Size"] == (2 << 20),
                        "source belongs to wrong volume or has wrong size")
                source_count += 1
                source_bytes += identity["Size"]
    require(confirmed == set(FILES) and source_count == 106
            and source_bytes == 222298112 and len(seen_ids) == 108,
            "two-file provenance incomplete")
    require("LARGE_MULTIFILE_STOCK_FULL_SHA_AND_COLD_PASS bytes=402653200 sources=106" in log
            and "LARGE_MULTIFILE_STOCK_QUOTA_USED_DELTA bytes=624951312" in log
            and "--- PASS: TestLargeOrdinaryMultifileStockRealProvider" in log
            and source_bytes + sum(FILES.values()) == 624951312,
            "real provider independent SHA/cold/quota proof missing")
    return {
        "passed": True, "real_provider": True, "files": 2,
        "logical_final_bytes": sum(FILES.values()),
        "source_objects": source_count, "source_bytes": source_bytes,
        "matching_receipts": len(receipts), "cold_ro_ranges": 6,
        "cgroup_peak_bytes": result["peak_memory_bytes"],
        "cumulative_payload_bytes": budget["ReservedBytes"],
        "no_gc_or_purge_executed_by_auditor": True,
    }


def audit_live(directory):
    action = read(directory / "action.json")
    result = read(directory / "result.json")
    snapshot = directory / "snapshot"
    review = read(snapshot / "review.json")
    manifests = {
        read(path)["VolumeID"]: read(path)
        for path in (snapshot / "state/volumes").glob("*/manifest.json")
    }
    receipt_files = list((snapshot / "journal").glob("*.upload-owned"))
    require(not list((snapshot / "journal").glob("*.pending")), "uncertain SDK operation")
    require(not list((snapshot / "queue").glob("*.job")), "completion queue not drained")
    receipts = {file.name: read(file) for file in receipt_files}
    require(len(receipts) == len(receipt_files), "duplicate receipt filename")
    report = validate_multifile(
        action, result, review, manifests, receipts,
        (directory / "stock.log").read_text(encoding="utf-8"),
    )
    report["review_sha256"] = sha((snapshot / "review.json").read_bytes())
    report["retained_controller_sha256"] = sha((directory / "result.json").read_bytes())
    return report


def audit_offline(directory):
    result = read(directory / "fixture-result.json")
    log = (directory / "test.log").read_text(encoding="utf-8")
    require(result["real_provider"] is False and result["stock"] is True
            and result["automatic_final"] is True
            and result["independent_full_final_sha"] is True
            and result["cold_ro_ranges"] == 3
            and result["size"] == 1073741787
            and result["source_objects"] == 587
            and result["source_bytes"] == 587 * (4 << 20)
            and result["final_manifest_version"] == 2
            and result["per_file_stage_ceiling_bytes"] == (256 << 20)
            and result["total_stage_ceiling_bytes"] == (260 << 20)
            and result["seed_disk_bytes"] == 0,
            "offline GiB/four-MiB fixture evidence incomplete")
    require("--- PASS: TestOfflineLargeStockOneGiBFourMiB" in log
            and "LARGE_ORDINARY_STOCK_FINAL_GET_AND_COLD_RANGES_PASS bytes=1073741787 sources=587" in log,
            "offline tier did not pass its independent full checksum/cold-read")
    memory_peak = int(result["memory_peak_bytes"])
    cap = 2 << 30
    require(cap <= memory_peak <= cap + (1 << 20),
            "unexpected cgroup memory bound -- manually review")
    return {
        "passed": True, "real_provider": False, "block_bytes": 4 << 20,
        "logical_final_bytes": result["size"],
        "source_objects": result["source_objects"],
        "independent_full_sha": True, "cold_ro_ranges": 3,
        "reported_memory_peak_bytes": memory_peak,
        "exceeds_nominal_2gib_ceiling_by_bytes": memory_peak-cap,
        "live_1gib_acceptance": False,
        "retained_offline_result_sha256": sha((directory / "fixture-result.json").read_bytes()),
    }


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--live", type=Path, required=True)
    parser.add_argument("--offline", type=Path, required=True)
    args = parser.parse_args()
    try:
        out = {"multifile": audit_live(args.live), "one_gib_four_mib": audit_offline(args.offline)}
    except (KeyError, TypeError, ValueError, OSError, json.JSONDecodeError) as e:
        print("TIER_EVIDENCE_AUDIT_STOP " + type(e).__name__)
        raise SystemExit(1)
    print(json.dumps(out, indent=2, sort_keys=True))


if __name__ == "__main__":
    main()
