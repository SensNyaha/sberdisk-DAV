"""Read-only acceptance auditor for retained live and offline large-file tests.

Never contacts SberDisk or Docker, never modifies original trial evidence.
Historical original sha/content is checked against immutable receipt bindings.
"""
import argparse
import codecs
import hashlib
import json
from pathlib import Path
import re
import subprocess

from audit_native_one_owner_lifecycle import (
    integer, one, owner_sha, read_sealed_report, sha as file_sha, source_map, verify_quota_snapshot, verify_upload,
)
from collect_native_one_owner_lifecycle import journal_bytes, terminal_state
from native_terminal_unit_proof import verify_terminal_unit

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


def audit_standard_three_gib(directory):
    action = read(directory / "action.json")
    case = "TestLargeOrdinaryStock3GiBFourMiBKernelOffline"
    size, block = (3 << 30) - 37, 4 << 20
    cold_full = action.get("require_full_cold", False)
    require(action["test"] == case and action["network"] == "none"
            and action["provider_calls"] == 0 and action["extended_review_only"] is True
            and action["fixture_bytes"] == size and action["block_bytes"] == block
            and action["staging_payload_ceiling"] == (768 << 20)
            and type(cold_full) is bool
            and type(action["cpu_count"]) is int and action["cpu_count"] in ((1, 2) if cold_full else (2,))
            and action["memory_limit"] == (2 << 30)
            and action["volume"] == action["container"] + "-data"
            and re.fullmatch(r"[0-9a-f]{40}", action["source_commit"]),
            "unexpected standard 3 GiB action")
    require(sha((directory / "source.tar").read_bytes()) == action["source_archive_sha256"],
            "source archive changed")
    log_bytes = (directory / "stock-test.log").read_bytes()
    log_hash = sha(log_bytes)
    log = log_bytes.decode("utf-8")
    result_path = directory / "result.json"
    if result_path.is_file():
        result = read(result_path)
        require(result["passed"] is True and result["runtime"] == "exited"
                and result["oom"] is False and result["provider_calls"] == 0
                and result["log_sha256"] == log_hash, "controller result did not complete")
    else:
        recovered = read(directory / "native-terminal-audit.json")
        runtime = recovered["runtime"]
        require(recovered["test_pass"] is True and recovered["actor"] == action["container"]
                and recovered["source"] == action["source_commit"]
                and recovered["action_sha256"] == sha((directory / "action.json").read_bytes())
                and recovered["log_sha256"] == log_hash and recovered["network"] == "none"
                and runtime["Status"] == "exited" and runtime["ExitCode"] == 0
                and runtime["OOMKilled"] is False, "native terminal audit did not complete")
    memory = {}
    for row in (directory / "memory.events").read_text(encoding="ascii").splitlines():
        key, value = row.split()
        require(key not in memory and value.isdecimal(), "malformed memory counters")
        memory[key] = int(value)
    peak = int((directory / "memory.peak").read_bytes())
    require(peak > 0 and "max" in memory and all(memory.get(k) == 0 for k in ("oom", "oom_kill", "oom_group_kill"))
            and (directory / "stock-test.exit").read_bytes().strip() == b"0"
            and re.search(rf"(?m)^--- PASS: {case} \([0-9.]+s\)$", log)
            and log.rstrip().endswith("\nPASS"), "missing successful kernel test or resource evidence")
    proof, = re.findall(
        r"LARGE_ORDINARY_STOCK_FINAL_GET_AND_COLD_RANGES_PASS bytes=(\d+) sources=(\d+) "
        r"staged_at_hook=(\d+) manifest_version=(\d+) peak_sampled_state=(\d+) real=false$",
        log, re.MULTILINE)
    final_bytes, sources, staged, version, sampled_state = map(int, proof)
    require(final_bytes == size and 0 < sources <= 8192 and 0 < staged <= 6144
            and version == 4 and sampled_state > 0, "incomplete ordinary final proof")
    actor_payload, = re.findall(
        r"CHUNKFS_NETWORK_ADMISSION_STATS active=0 peak=[1-4] admitted_application_bytes=(\d+) "
        r"rate_bytes_per_second=8388608$", log, re.MULTILINE)
    owner_bytes = int(actor_payload)
    require(owner_bytes >= final_bytes, "invalid owner payload")
    steps = ["LARGE_ORDINARY_AUTOMATIC_FINAL_COMPLETE", "CHUNKFS_NETWORK_ADMISSION_STATS",
             "LARGE_ORDINARY_INDEPENDENT_REVIEW_BEGIN", "LARGE_ORDINARY_INDEPENDENT_REVIEW_COMPLETE",
             "LARGE_ORDINARY_STOCK_FINAL_GET_AND_COLD_RANGES_PASS"]
    cold_bytes = 3 * (32 << 10)
    if cold_full:
        expected = action["expected_sha256"]
        require(HEX.fullmatch(expected) and re.findall(
            r"LARGE_ORDINARY_COLD_FULL bytes=(\d+) sha256=([0-9a-f]{64}) erofs=true$",
            log, re.MULTILINE) == [(str(size), expected)], "full cold kernel proof differs")
        steps.insert(-1, "LARGE_ORDINARY_COLD_FULL")
        cold_bytes += size
    positions = [log.find(step) for step in steps]
    require(all(log.count(step) == 1 for step in steps) and positions == sorted(positions),
            "incomplete or out-of-order publication proof")
    minimum_review = final_bytes + sources * block + cold_bytes
    projected = owner_bytes + minimum_review
    ceiling = 64_000_000_000
    return dict(passed=True, real_provider=False, live_3gib_acceptance=False,
                source_commit=action["source_commit"], final_bytes=final_bytes, source_objects=sources,
                cold_full_sha_verified=cold_full,
                owner_application_payload_bytes=owner_bytes, minimum_review_payload_bytes=minimum_review,
                projected_no_retry_application_payload_bytes=projected, live_payload_ceiling_bytes=ceiling,
                headroom_before_retries_bytes=ceiling - projected, memory_peak_bytes=peak,
                memory_limit_events=memory.get("max"), peak_sampled_state_bytes=sampled_state,
                log_sha256=log_hash)


NATIVE_TIERS = {
    "native-real-stock-112MiB": (
        (112 << 20) + 37, 16 << 20, 2_000_000_000, 4140, "v137", "large",
        "TestLargeOrdinaryStockRealProvider",
    ),
    "native-real-stock-256MiB": (
        (256 << 20) - 37, 32 << 20, 6_000_000_000, 11040, "v142", "stock256",
        "TestLargeOrdinaryStock256MiBRealProvider",
    ),
    "native-real-stock-512MiB": (
        (512 << 20) - 37, 64 << 20, 12_000_000_000, 20040, "v145", "stock512",
        "TestLargeOrdinaryStock512MiBRealProvider",
    ),
}


def audit_native_live(action_path, terminal_path):
    action_bytes = action_path.read_bytes()
    log_bytes = terminal_path.read_bytes()
    action = json.loads(action_bytes)
    size, stage, limit, deadline, scope_tag, unit_tag, test = NATIVE_TIERS[action["phase"]]
    block = 2 << 20
    scope = re.fullmatch(rf"/_go_sberdisk_rwtest_{scope_tag}large_([0-9a-f]{{16}})", action["scope"])
    require(scope and action["unit"] == f"sberdav-v1-{unit_tag}-{scope[1]}-live"
            and re.fullmatch(r"[0-9a-f]{40}", action["source_commit"])
            and all(HEX.fullmatch(action[field]) for field in ("owner_sha256", "test_sha256"))
            and action["file_bytes"] == size and action["runtime_seconds"] == deadline
            and action["stage_bytes"] == stage and action["total_stage_bytes"] == stage + block
            and action["block_bytes"] == block and action["max_application_payload_bytes"] == limit
            and action["cpu"] == 1 and action["memory_limit_bytes"] == (2 << 30)
            and action["delete_posts"] == 0 and action["purge_posts"] == 0,
            "unexpected native test plan")
    encoding = "utf-16" if log_bytes.startswith((codecs.BOM_UTF16_LE, codecs.BOM_UTF16_BE)) else "utf-8-sig"
    # Match the controller's complete, ordered footer. The controller emits
    # this summary only after the stock, ownership and cold FUSE checks.
    log = "\n".join(log_bytes.decode(encoding).splitlines())
    footer = re.search(
        r"(?m)^TEST_EXIT=0\n[ \t]+backend_large_ordinary_test\.go:\d+: "
        r"LARGE_ORDINARY_STOCK_FINAL_GET_AND_COLD_RANGES_PASS bytes=(?P<size>\d+) sources=(?P<sources>\d+) "
        r"staged_at_hook=(?P<staged>\d+) manifest_version=4 peak_sampled_state=(?P<disk>\d+) real=true\n"
        rf"--- PASS: {test} \((?P<seconds>\d+\.\d+)s\)\n"
        r"LARGE_LIVE_MOUNT_ABSENT\nSERVICE_CGROUP_PEAK_BYTES=(?P<peak>\d+)\n"
        r"low 0\nhigh 0\nmax 0\noom 0\noom_kill 0\noom_group_kill 0\n"
        r"(?P<result>\{[^\n]+\})\nLEDGER (?P<reserved>\d+) (?P<ceiling>\d+) (?P<ops>\d+)\n"
        r"NATIVE_LARGE_STOCK_LIVE_OK\nUNIT_EXIT=0\nMainPID=[1-9]\d*\n"
        r"NRestarts=0\nActiveState=active\n/mnt/sberdisk[ \t]+\S+[ \t]+fuse\.rclone[ \t]+(?P<options>[^\n]+)\Z",
        log,
    )
    require(footer and log.count("TEST_EXIT=") == 1 and log.count("UNIT_EXIT=") == 1
            and "ro" in footer["options"].split(","), "native test did not reach a clean terminal state")
    final_bytes, sources, staged, disk = map(int, footer.group("size", "sources", "staged", "disk"))
    seconds, peak = float(footer["seconds"]), int(footer["peak"])
    result = json.loads(footer["result"])
    reserved, ceiling, ops = map(int, footer.group("reserved", "ceiling", "ops"))
    source_bytes = sources * block
    require(final_bytes == result["size"] == size
            and 0 < sources <= 8192 and 0 < staged <= 6144 and result["source_objects"] == sources
            and result["source_bytes"] == source_bytes and result["cold_ro_ranges"] == 3
            and HEX.fullmatch(result["metadata_sha256"])
            and result["quota_used_delta"] == size + source_bytes
            and 0 < disk <= 2 * stage and disk == result["sampled_state_peak_allocated"]
            and 0 < peak <= action["memory_limit_bytes"] and 0 < int(result["memory_peak_bytes"]) <= peak
            and 0 < seconds <= deadline and size + source_bytes <= reserved <= ceiling == limit
            and 0 < ops <= 50000, "native final, resource or ledger summary differs from plan")
    return dict(verified_terminal_evidence=True, final_bytes=size, final_sha256=result["metadata_sha256"],
                source_objects=sources, source_bytes=source_bytes, cold_ro_ranges=3,
                peak_memory_bytes=peak, peak_sampled_state_bytes=disk, reserved_payload_bytes=reserved,
                max_payload_bytes=limit, attempted_ops=ops, test_seconds=seconds,
                action_sha256=sha(action_bytes), terminal_sha256=sha(log_bytes))


def audit_native_three_gib_quota(action_path, action_sha, result_sha, base):
    """Reconcile the 3 GiB quota window against separately sealed run evidence."""
    action = read_sealed_report(action_path, action_sha)
    scope = action["scope"]
    size, block = (3 << 30) - 37, 4 << 20
    expected_sha = "68da13963bd6e56002bb4fb8c2612d68e245a7dd40bc51046cb65e8e468ff41b"
    require(re.fullmatch(r"/_go_sberdisk_rwtest_v150large_[0-9a-f]{16}", scope)
            and integer(action["file_bytes"], size, size) and integer(action["block_bytes"], block, block)
            and integer(action["delete_posts"], 0, 0) and integer(action["purge_posts"], 0, 0),
            "wrong 3 GiB retained-source action")
    preflight = read_sealed_report(action_path.with_name("preflight.json"), action["preflight_sha256"])
    admitted = action["admitted_available_bytes"]
    require(preflight["scope"] == scope and preflight["scope_absent"] is True
            and preflight["profile_reachable"] is True and integer(preflight["cloud_mutations"], 0, 0)
            and integer(admitted, 4 * size, (1 << 63)-1)
            and integer(preflight["available_bytes"], admitted, admitted), "quota preflight differs from admission")
    admission = {}
    if "repeat_preflight_sha256" in action or "predecessor_handoff_sha256" in action:
        repeated = read_sealed_report(action_path.with_name("preflight-repeat.json"), action["repeat_preflight_sha256"])
        handoff = read_sealed_report(action_path.with_name("handoff.json"), action["predecessor_handoff_sha256"])
        predecessor = handoff["readback"]
        require(repeated == preflight and handoff["local_quota_window_clear"] is True
                and handoff["original_actor_passed"] is False
                and integer(handoff["unresolved_bytes"], (1 << 30)-37, (1 << 30)-37)
                and admitted >= 4 * size + handoff["unresolved_bytes"]
                and re.fullmatch(r"sberdav-one-owner-live1g-[0-9a-f]{16}\.service", handoff["unit"])
                and re.fullmatch(r"[a-f0-9]{64}", handoff["action_sha256"])
                and re.fullmatch(r"[a-f0-9]{32}", handoff["invocation"])
                and predecessor["original_actor_passed"] is False
                and predecessor["original_inventory_verified"] is True and predecessor["passed"] is True
                and integer(predecessor["cloud_mutations"], 0, 0)
                and integer(predecessor["provider_id"], 1, (1 << 63)-1)
                and predecessor["file_bytes"] == handoff["unresolved_bytes"]
                and re.fullmatch(r"[a-f0-9]{64}", predecessor["file_sha256"]),
                "repeated quota preflight or retained predecessor differs")
        admission = dict(repeated_preflight_verified=True, predecessor_original_actor_passed=False)
    result = read_sealed_report(base / "result.json", result_sha)
    require(all(result[name] is True for name in ("real_provider", "stock", "automatic_final",
            "independent_full_final_sha", "cold_full_sha", "quota_window_recorded"))
            and result["size"] == size and result["metadata_sha256"] == expected_sha
            and result["ledger"]["Scope"] == scope, "3 GiB final and quota result differs")
    review = read_sealed_report(base / "retained-plan.json", result["retained_plan_sha256"])
    require(review["Scope"] == scope and review["Backend"] == "sberdisk" and review["DryRun"] is True
            and review["MutationAuthorized"] is False and review["RequiresFreshReview"] is True
            and review["Version"] == 2 and review["PublicationProtocol"] == 1
            and review["FinalBytes"] == size and len(review["Files"]) == 1, "wrong retained-source review")
    file, = review["Files"]
    final = file["Final"]
    require(final["Key"] == "files/large-ordinary.bin" and final["SHA256"] == expected_sha
            and final["Identity"]["Size"] == size
            and integer(final["Identity"]["ID"], 1, (1 << 63)-1)
            and final["PathDigest"] == sha((scope + "\0" + final["Key"]).encode())
            and re.fullmatch(r"[a-f0-9]{32}", file["VolumeID"]), "wrong final in retained-source review")
    retained = source_map(file["Sources"], file["VolumeID"], scope, max_sources=8192)
    require(all(row["Identity"]["ID"] != final["Identity"]["ID"] for row in retained.values()),
            "retained source uses the final ID")
    sources = len(retained)
    source_bytes = sources * block
    require(sources == review["SourceObjects"] == result["source_objects"]
            and source_bytes == review["SourceBytes"] == result["source_bytes"], "retained source bytes differ")
    before = read_sealed_report(base / "quota-before.json", result["quota_before_sha256"])
    after = read_sealed_report(base / "quota-after.json", result["quota_after_sha256"])
    verify_quota_snapshot(before)
    verify_quota_snapshot(after)
    require(before["AvailableBytes"] == admitted and before["TotalBytes"] == after["TotalBytes"]
            and after["UsedBytes"] - before["UsedBytes"] == size + source_bytes == result["quota_used_delta"],
            "quota snapshots differ from sealed admission or retained bytes")
    return dict(**admission, quota_window_verified=True, action_sha256=action_sha, result_sha256=result_sha,
                final_provider_id=final["Identity"]["ID"], final_bytes=size, final_sha256=expected_sha,
                source_objects=sources, source_bytes=source_bytes,
                quota_used_delta=size + source_bytes, final_available_bytes=after["AvailableBytes"])


def verify_three_gib_retained_files(base, scope, result):
    review = read_sealed_report(base / "retained-plan.json", result["retained_plan_sha256"])
    row, = review["Files"]
    final = row["Final"]
    volume = row["VolumeID"]
    manifest = read(one((base / "state/volumes").glob("*/manifest.json"), "manifest missing or ambiguous"))
    publication = manifest["Final"]
    require(manifest["Version"] == 4 and manifest["VolumeID"] == volume
            and manifest["Size"] == result["size"] and manifest["BlockBytes"] == 4 << 20
            and manifest["PublicationKey"] == final["Key"]
            and not any(manifest.get(name) for name in ("Pending", "Records", "Superseded"))
            and publication["Verified"] is True and not publication["GCDone"] and not publication["Pruning"]
            and publication["Key"] == final["Key"] and publication["Size"] == result["size"]
            and publication["SHA256"] == final["SHA256"], "retained final manifest differs")
    sources = source_map(row["Sources"], volume, scope, max_sources=8192)
    refs = [*(manifest["Blocks"] or {}).values(), *(manifest["Retired"] or [])]
    original = {ref["Key"]: ref["SHA256"] for ref in refs}
    require(len(original) == len(refs)
            and original == {key: obj["SHA256"] for key, obj in sources.items()}, "retained source references differ")
    journal, queue = base / "journal", base / "queue"
    receipts = {verify_upload(journal, scope, obj, require_trash=False)[0] for obj in sources.values()}
    owner = owner_sha(volume, key=final["Key"], size=result["size"], checksum=final["SHA256"])
    require(row["PublicationOwnerSHA256"] == owner, "retained publisher ownership differs")
    receipts.add(verify_upload(journal, scope, final, final_owner=owner)[0])
    require({path.name for path in journal.glob("*.upload-owned")} == receipts
            and not any(journal.glob("*.pending")) and not any(journal.glob("*.trash-owned"))
            and not any(queue.glob("gc-tx-*.json")) and not any(queue.glob("purge-tx-*.json")),
            "unexpected upload, pending or cleanup journal evidence")
    return len(receipts)


def native_three_gib_paths(parent, action_sha):
    action_path = parent / "action.json"
    action = read_sealed_report(action_path, action_sha)
    scope = re.fullmatch(r"/_go_sberdisk_rwtest_v150large_([0-9a-f]{16})", action["scope"])
    commit = action["source_commit"]
    require(scope and re.fullmatch(r"[a-f0-9]{40}", commit) and parent.resolve() == parent
            and action["parent"] == str(parent)
            and parent == Path(f"/var/lib/sberdav-v1-stock3gib-{scope[1]}-live")
            and action["unit"] == f"sberdav-v1-stock3gib-{scope[1]}-live"
            and action["phase"] == "native-real-stock-3GiB-retained"
            and integer(action["file_bytes"], (3 << 30)-37, (3 << 30)-37)
            and integer(action["block_bytes"], 4 << 20, 4 << 20)
            and integer(action["delete_posts"], 0, 0) and integer(action["purge_posts"], 0, 0)
            and action["cpu"] == 1 and action["memory_bytes"] == 2 << 30 and action["swap_bytes"] == 0
            and action["stage_bytes"] == 768 << 20 and action["total_stage_bytes"] == 772 << 20,
            "wrong native 3 GiB state or resource profile")
    tools = Path(f"/var/lib/sberdav-stock3gib-tools-{commit[:7]}-{scope[1]}")
    if "repeat_preflight_sha256" in action:
        tools = Path(f"/var/lib/sberdav-stock3gib-retained-{scope[1]}")
    return action, parent / "large-ordinary", tools


def verify_native_three_gib_build(tools, action):
    prepared = read_sealed_report(tools / "prepared-review.json", action["prepared_review_sha256"])
    hashes = prepared["hashes"]
    require(prepared["scope"] == action["scope"] and prepared["source_commit"] == action["source_commit"]
            and set(hashes) == {"owner", "stock.test", "preflight", "run-quota-preflight.sh"}
            and all(not (tools / name).is_symlink() and file_sha(tools / name) == digest
                    for name, digest in hashes.items())
            and not (tools / "run-native.py").is_symlink()
            and file_sha(tools / "run-native.py") == action["controller_sha256"], "runtime input seals differ")


def audit_native_three_gib(parent, action_sha, invocation):
    action_path = parent / "action.json"
    action, base, tools = native_three_gib_paths(parent, action_sha)
    unit = action["unit"] + ".service"
    state = terminal_state(unit, base, invocation)
    verify_native_three_gib_build(tools, action)
    controller_path = parent / "controller-result.json"
    controller_sha = file_sha(controller_path)
    controller = read_sealed_report(controller_path, controller_sha)
    events = controller["memory_events"]
    peak = controller["memory_peak_bytes"]
    require(controller["pass_result"] is True and controller["mount_absent"] is True
            and controller["action_sha256"] == action_sha and controller["source_commit"] == action["source_commit"]
            and integer(controller["test_exit"], 0, 0) and integer(peak, 1, action["memory_bytes"])
            and set(events) == {"low", "high", "max", "oom", "oom_kill", "oom_group_kill"}
            and all(integer(value, 0, (1 << 63)-1) for value in events.values())
            and all(events[key] == 0 for key in ("oom", "oom_kill", "oom_group_kill")),
            "native controller did not prove success and resource bounds")
    raw_journal = journal_bytes(unit)
    terminal = verify_terminal_unit(state, raw_journal, unit, invocation, controller)
    require(terminal["success"] is True, "native test did not succeed")
    result_sha = controller["result_sha256"]
    quota = audit_native_three_gib_quota(action_path, action_sha, result_sha, base)
    result = read_sealed_report(base / "result.json", result_sha)
    require(integer(result.get("seed_disk_bytes"), 0, 0)
            and result.get("per_file_stage_ceiling_bytes") == action["stage_bytes"]
            and result.get("total_stage_ceiling_bytes") == action["total_stage_bytes"],
            "native test storage profile differs from its action")
    ledger = read(base / "state/transfer-budget.json")
    require(ledger == result["ledger"] and ledger["Scope"] == action["scope"]
            and ledger["Version"] == 1 and ledger["MaximumBytes"] == action["maximum_payload_bytes"] == 64_000_000_000
            and integer(ledger["ReservedBytes"], result["size"] + result["source_bytes"], ledger["MaximumBytes"])
            and integer(ledger["AttemptedOps"], 1, 50_000)
            and integer(int(result["memory_peak_bytes"]), 1, peak)
            and integer(result["sampled_state_peak_allocated"], 1, 2 * action["stage_bytes"]),
            "terminal ledger or resource measurements differ")
    receipts = verify_three_gib_retained_files(base, action["scope"], result)
    cold = f"LARGE_ORDINARY_COLD_FULL bytes={quota['final_bytes']} sha256={quota['final_sha256']} erofs=true".encode()
    log_path = parent / "live.log"
    require(log_path.is_file() and not log_path.is_symlink(), "native test log missing or unsafe")
    with log_path.open("rb") as stream:
        require(sum(line.rstrip().endswith(cold) for line in stream) == 1, "full cold kernel proof missing")
    require(terminal_state(unit, base, invocation) == state and file_sha(controller_path) == controller_sha
            and file_sha(action_path) == action_sha, "terminal evidence changed during audit")
    return dict(**quota, **terminal, passed=True, ownership_receipts=receipts,
                ledger=ledger, memory_peak_bytes=peak, memory_events=events,
                seed_disk_bytes=result["seed_disk_bytes"], stage_bytes=action["stage_bytes"],
                total_stage_bytes=action["total_stage_bytes"],
                sampled_state_peak_allocated=result["sampled_state_peak_allocated"],
                controller_sha256=controller_sha, journal_sha256=sha(raw_journal))


NATIVE_ENDURANCE_FINALS = {
    335544337: "188163e8d0d3404c80e981819531734826e86f288eda695c5bca099bdeee7b11",
    301989859: "3c99b488dae0dd2a255bd9bd007281f4c1df1dfd58221faa364f5f864ad4881f",
}
NATIVE_ENDURANCE_TEST = "TestOrdinaryStockEnduranceSharedStagingOnNativeExt4"


def audit_native_endurance(action_path, terminal_path):
    action_bytes, log_bytes = action_path.read_bytes(), terminal_path.read_bytes()
    action = json.loads(action_bytes)
    commit = action["source_commit"]
    unit = f"sberdav-v1-endurance-{commit[:7]}"
    stage, max_stage = 32 << 20, 48 << 20
    require(re.fullmatch(r"[a-f0-9]{40}", commit) and HEX.fullmatch(action["bundle_sha256"])
            and action["profile"] == "native-offline-two-stock-608MiB"
            and action["unit"] == unit and action["base"] == f"/var/lib/{unit}"
            and re.fullmatch(r"sberdav-v1-stock512-[a-f0-9]{16}-live", action["live_unit_to_finish"])
            and action["cpu"] == 1 and action["memory_limit_bytes"] == (2 << 30)
            and action["swap_limit_bytes"] == 0 and action["runtime_seconds"] == 5100
            and action["network"] == "loopback only" and action["credentials"] == "inaccessible"
            and action["cloud_calls"] == 0 and action["retain_failed_state"] is True
            and action["stage_bytes"] == stage and action["sampled_stage_limit_bytes"] == max_stage
            and action["final_bytes"] == list(NATIVE_ENDURANCE_FINALS), "unexpected native endurance plan")
    encoding = "utf-16" if log_bytes.startswith((codecs.BOM_UTF16_LE, codecs.BOM_UTF16_BE)) else "utf-8-sig"
    log = "\n".join(log_bytes.decode(encoding).splitlines())
    terminal = re.search(
        r"(?m)^VPS_OFFLINE_ENDURANCE_STARTING\n"
        rf"KERNEL_PREFLIGHT_PASS {NATIVE_ENDURANCE_TEST}\nOFFLINE_VPS_SHARED_STAGING_ENDURANCE_PASS\n"
        r"VPS_OFFLINE_ENDURANCE_UNIT_EXIT=0\nMainPID=[1-9]\d*\nNRestarts=0\nActiveState=active\n"
        r"/mnt/sberdisk[ \t]+\S+[ \t]+fuse\.rclone[ \t]+(?P<options>[^\n]+)\n"
        r"VPS_OFFLINE_ENDURANCE_MEMORY_PEAK_BYTES=(?P<peak>\d+)\n"
        r"low \d+\nhigh \d+\nmax (?P<max_events>\d+)\noom 0\noom_kill 0\noom_group_kill 0\n",
        log,
    )
    require(terminal and log.count("VPS_OFFLINE_ENDURANCE_UNIT_EXIT=") == 1
            and "ro" in terminal["options"].split(","), "native endurance terminal state is incomplete")
    proof = log[terminal.end():]
    overlap = re.search(r"(?m)SHARED_STAGING_BOTH_STOCKS_ADVANCED blocks=\[(\d+) (\d+)\] peak_physical_bytes=(\d+)$", proof)
    finals = re.findall(r"(?m)SHARED_STAGING_FINAL_VERIFIED bytes=(\d+) sha256=([a-f0-9]{64}) sources=(\d+)$", proof)
    totals = re.search(r"(?m)SHARED_STAGING_NATIVE_FINALS_PASS bytes=(\d+) sources=(\d+) staged_payload_limit=(\d+) "
                       r"peak_physical_bytes=(\d+) initial_free_bytes=0$", proof)
    passed = re.search(rf"(?m)^--- PASS: {NATIVE_ENDURANCE_TEST} \((\d+\.\d+)s\)\Z", proof)
    require(overlap and totals and passed and len(finals) == 2, "native endurance final evidence is incomplete")
    final_bytes, source_count, stage_limit, stage_peak = map(int, totals.groups())
    first, second, simultaneous_peak = map(int, overlap.groups())
    seconds, memory_peak = float(passed[1]), int(terminal["peak"])
    require({int(size): digest for size, digest, _ in finals} == NATIVE_ENDURANCE_FINALS
            and sum(int(n) for _, _, n in finals) == source_count and all(int(n) > 0 for _, _, n in finals)
            and final_bytes == sum(NATIVE_ENDURANCE_FINALS) and stage_limit == stage
            and min(first, second) >= 16 and stage // 2 <= simultaneous_peak <= stage_peak <= max_stage
            and 0 < seconds <= 80 * 60 and memory_peak > 0, "native endurance resource or final evidence differs")
    return dict(verified_terminal_evidence=True, cloud_calls=0, final_bytes=final_bytes,
                finals={size: digest for size, digest, _ in finals}, source_objects=source_count,
                peak_sampled_state_bytes=stage_peak, peak_memory_bytes=memory_peak,
                memory_limit_events=int(terminal["max_events"]), test_seconds=seconds,
                action_sha256=sha(action_bytes), terminal_sha256=sha(log_bytes))


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--live", type=Path)
    parser.add_argument("--offline", type=Path)
    parser.add_argument("--standard-three-gib", type=Path)
    parser.add_argument("--native-live", nargs=2, type=Path, metavar=("ACTION", "TERMINAL"))
    parser.add_argument("--native-three-gib-quota", nargs=4,
                        metavar=("ACTION", "ACTION_SHA256", "RESULT_SHA256", "ARTIFACTS"))
    parser.add_argument("--native-three-gib", nargs=3, metavar=("PARENT", "ACTION_SHA256", "INVOCATION"))
    parser.add_argument("--native-endurance", nargs=2, type=Path, metavar=("ACTION", "TERMINAL"))
    args = parser.parse_args()
    if bool(args.live) != bool(args.offline) or not (
            args.live or args.standard_three_gib or args.native_live or args.native_endurance
            or args.native_three_gib or args.native_three_gib_quota):
        parser.error("provide a large-tier evidence input and use --live with --offline")
    try:
        out = {}
        if args.live:
            out.update(multifile=audit_live(args.live), one_gib_four_mib=audit_offline(args.offline))
        if args.standard_three_gib:
            out["three_gib_four_mib"] = audit_standard_three_gib(args.standard_three_gib)
        if args.native_live:
            out["native_live"] = audit_native_live(*args.native_live)
        if args.native_three_gib_quota:
            action, action_sha, result_sha, artifacts = args.native_three_gib_quota
            out["native_three_gib_quota"] = audit_native_three_gib_quota(
                Path(action), action_sha, result_sha, Path(artifacts))
        if args.native_three_gib:
            parent, action_sha, invocation = args.native_three_gib
            out["native_three_gib"] = audit_native_three_gib(Path(parent), action_sha, invocation)
        if args.native_endurance:
            out["native_endurance"] = audit_native_endurance(*args.native_endurance)
    except (KeyError, TypeError, ValueError, OSError, subprocess.SubprocessError) as e:
        print("TIER_EVIDENCE_AUDIT_STOP " + type(e).__name__)
        raise SystemExit(1)
    print(json.dumps(out, indent=2, sort_keys=True))


if __name__ == "__main__":
    main()
