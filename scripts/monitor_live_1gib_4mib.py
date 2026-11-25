"""Read-only fail-closed acceptance monitor for the exact pinned 1 GiB / 4 MiB live tier.

A running test is always IN_PROGRESS, never an accepted provider final.
A finished controller is accepted only with the retained whole-SHA,
cold FUSE, immutable build, bounded resources, and clean SDK journal.
No provider access, upload, deletion, or journal release.
"""
import argparse
import hashlib
import json
from pathlib import Path
import re
import sys

import monitor_live_large_stock as baseline

SOURCE_SHA="b3814ed68c80d59213da884b668ad8fc4a273a61560f7f72322e7314b016f355"
HELPER_SHA="33b129afdee759eba7a4776a69bfa90d3287a701dcd1227fc26635a53f49af46"
OWNER_SHA="151a4903b4f8d8fe9ba3f54d9db83020a4f5a3babfb8dd406dd62ecb05342b39"
WRAPPER_SHA="daafffc39cdbf6408b6a50312838a66083ab1e39bc3fd71f4b93aa84d45e582e"
COMMIT="c2516a2dfd587053611ae4229689c7845de9567a"
PARENT_384_SHA="91144f5644ffa58ebc61d12390aa990530001f51453b8a3a594703f3a55f7350"
OFFLINE_GIB_SHA="4c3232b529a9a7b3346459eb695e232bdb874436c87a4d81baf8c5d2e544a4b4"
SIZE=(1<<30)-37
MEM=2<<30
CAP=24_000_000_000
STAGE=192<<20
AGGREGATE=196<<20
BLOCK=4<<20
POLICY="test-sandbox uploads only; no GC or permanent purge"
CURRENT_PREFIX = "fresh1gib-4mib-visibility-fixed-live-20261124-"
STAGED_PREFIX = "fresh1gib-4mib-staged-live-20261125-"
NATIVE_PREFIX = "fresh1gib-4mib-native-live-20261125-"
CANONICAL_PREFIX = "fresh1gib-4mib-canonical-live-20261125-"

PROFILES = {
    "fresh1gib-4mib-live-20261123-": {
        "pinned_commit": COMMIT,
        "source_archive_sha256": SOURCE_SHA,
        "live_helper_sha256": HELPER_SHA,
        "owner_sha256": OWNER_SHA,
        "live_test_fixture_sha256": WRAPPER_SHA,
        "original_offline_1gib_fixture_sha256": OFFLINE_GIB_SHA,
        "test_name": "TestLiveLargeStockOneGiBFourMiBReducedStage",
    },
    CURRENT_PREFIX: {
        "pinned_commit": "41aac451199cc376e35f47566bf61092b8f2fd22",
        "source_archive_base": "81510543acca7d3f10aeb7989ada51d179108cd7",
        "source_archive_sha256": "fda6d30387f9a7e361fbbcf6509d178474c0595639afae01fa1c49b2a07bb2ac",
        "live_helper_sha256": "f42402e708e87884ddaf9ac50147f93ec41869041825db566513617989879b78",
        "owner_sha256": "bcea6468eb80771a383d5ee18ee4d59da6059c3a48195360eb398f8ff1b9ab1f",
        "live_test_fixture_sha256": "24685dbc9a5724aef1fc7725eff092eece569c39681e05161f60813906c34dc8",
        "original_offline_1gib_fixture_sha256": "803588099670f629d3c8b66103ac60cab5df23704c602538046438c2b2debcb4",
        "image": "sha256:ed2039e6cf6695e9ef3b6140c8b2f384330061d0364a14898b35df3f235ca104",
        "test_name": "TestLargeOrdinaryStock1GiBFourMiBRealProvider",
        "timeout_seconds": 28890,
    },
    STAGED_PREFIX: {
        "pinned_commit": "c9494cbe9192f4c1195093f7e1c2722c12438cb8",
        "source_archive_base": "c9494cbe9192f4c1195093f7e1c2722c12438cb8",
        "source_archive_sha256": "30a379b9512f312b6a876b4583bcd1b15a1220d5c5359f143208460f19827ba4",
        "live_helper_sha256": "7f5e707c3507ebcffe002e9ecc9f0fa96f48c5ee7053115b97b1ff6973554333",
        "owner_sha256": "53a1d2c5b94e82fd025d9a6943a42b1ab53be7b8134e5d5bff8f375eca7875d3",
        "live_test_fixture_sha256": "6ce73ecdba49b5409f9af3a3a3d6291aca78150ffe20292c41c06d5ec2779fa9",
        "original_offline_1gib_fixture_sha256": "d0de7ad12cd5d1909284842dcd7ddf85a21c473360419824d2f43fbac54f3b2d",
        "image": "sha256:ed2039e6cf6695e9ef3b6140c8b2f384330061d0364a14898b35df3f235ca104",
        "test_name": "TestLargeOrdinaryStock1GiBFourMiBRealProvider",
        "expected_native_filesystem": "ext4",
        "timeout_seconds": 28890,
    },
    NATIVE_PREFIX: {
        "pinned_commit": "83cb400d60dba4b6641da93f336e7050f613d66d",
        "source_archive_base": "83cb400d60dba4b6641da93f336e7050f613d66d",
        "source_archive_sha256": "5c90f8d5374095984d33e6553bcfdc15a8af4e8e34d55fd93115129b0b00abc8",
        "live_helper_sha256": "d62893d9ba93b81ca5d20a0810e9c11a2b834fddf86c6a2d00b3db9948b2bd78",
        "owner_sha256": "e15129126fd40dd034e0ae1ff0a1fe76de947b9cf13f71fbceeb2462ad0ee49c",
        "live_test_fixture_sha256": "6ce73ecdba49b5409f9af3a3a3d6291aca78150ffe20292c41c06d5ec2779fa9",
        "original_offline_1gib_fixture_sha256": "d0de7ad12cd5d1909284842dcd7ddf85a21c473360419824d2f43fbac54f3b2d",
        "image": "sha256:ed2039e6cf6695e9ef3b6140c8b2f384330061d0364a14898b35df3f235ca104",
        "test_name": "TestLargeOrdinaryStock1GiBFourMiBRealProvider",
        "expected_native_filesystem": "ext4",
        "sealed_regression_log_sha256": "f8f8a56c176a0f7f4eb7e45edf8075dfeb0863b1d53a3c3731755a051776a291",
        "timeout_seconds": 28890,
    },
}

PROFILES[CANONICAL_PREFIX] = {
    **PROFILES[NATIVE_PREFIX],
    "pinned_commit": "6f55d4b5b298086a2832566752f3e984c40904d9",
    "source_archive_base": "6f55d4b5b298086a2832566752f3e984c40904d9",
    "source_archive_sha256": "4356b63dd12c40080a5abef53c32e21183730564c61bc47cb5de9a5fe5a72d6f",
    "live_helper_sha256": "48d110fe9d3d2f3365a6ae2211e0fbc952c92992d17b5366d93f612ab6ff7724",
    "owner_sha256": "eba9448a91bb1093bca7403506080929ff48a13cb7ae9e87ce6646e6c7dc018d",
    "sealed_regression_log_sha256": "9bb4b60381386101217676a1378f46c18c6659a6c6d615683904da0bed8f0d43",
}

def require(ok,reason):
    if not ok:
        raise ValueError(reason)

def validate_action(action,dir_name):
    name=action.get("container")
    m=re.fullmatch(r"go-sberdisk-fresh1024-([a-f0-9]{16})",name) if isinstance(name,str) else None
    require(m is not None,"wrong or malformed live container")
    nonce=m[1]
    profile = PROFILES.get(dir_name[:-len(nonce)]) if dir_name.endswith(nonce) else None
    require(profile is not None,"wrong evidence directory")
    require(action.get("scope")=="/_go_sberdisk_rwtest_v147large_"+nonce
            and action.get("volume")==name+"-data","foreign scope/volume")
    expected={
        **profile,
        "parent_384_controller_sha256":PARENT_384_SHA,
        "expected_bytes":SIZE,"block_bytes":BLOCK,
        "per_file_staging_ceiling_bytes":STAGE,
        "aggregate_stage_ceiling_bytes":AGGREGATE,
        "cumulative_payload_limit_bytes":CAP,
        "memory_limit_bytes":MEM,"cpus":2,
        "cloud_mutations":POLICY,
        "live_provider":True,"stock_transmission":True,
        "new_scope_no_prior_uploads":True,
        "original_uncertain_post_not_replayed":True,
        "full_pass_not_yet_established":True,
    }
    for key, want in expected.items():
        got=action.get(key)
        require(type(got) is type(want) and got==want,
                "unreviewed action setting: "+key)
    return baseline.validate_action(action)


def verify_current_provenance(snapshot, proof, scope, *, min_sources=(SIZE + BLOCK - 1) // BLOCK):
    plan_path = snapshot / "retained-plan.json"
    require(plan_path.is_file() and not plan_path.is_symlink() and plan_path.stat().st_size <= 4 << 20,
            "missing retained independent plan")
    raw = plan_path.read_bytes()
    plan = json.loads(raw)
    plan_sha = hashlib.sha256(raw).hexdigest()
    require(plan["Scope"] == scope and plan["Backend"] == "sberdisk" and
            plan["Version"] == 1 and plan["PublicationProtocol"] == 1 and
            plan["DryRun"] is True and plan["MutationAuthorized"] is False and
            plan["RequiresFreshReview"] is True and len(plan["Files"]) == 1,
            "unexpected retained plan scope or authority")
    row, = plan["Files"]
    final, sources = row["Final"], row["Sources"]
    require(final["Key"] == "files/large-ordinary.bin" and final["Identity"]["Size"] == SIZE and
            final["SHA256"] == proof["metadata_sha256"] and plan["FinalBytes"] == SIZE and
            len(sources) == plan["SourceObjects"] == proof["source_objects"] >= min_sources and
            plan["SourceBytes"] == proof["source_bytes"] == len(sources) * BLOCK,
            "retained plan final or source size differs")
    require(re.fullmatch(r"[a-f0-9]{32}", row["ID"]) and re.fullmatch(r"[a-f0-9]{32}", row["VolumeID"]) and
            re.fullmatch(r"[a-f0-9]{64}", row["PublicationOwnerSHA256"]), "invalid retained volume binding")
    manifest = json.loads((snapshot / "state/volumes" / row["ID"] / "manifest.json").read_bytes())
    mf = manifest["Final"]
    require(manifest["Version"] == 4 and manifest["VolumeID"] == row["VolumeID"] and
            manifest["BlockBytes"] == BLOCK and manifest["Size"] == SIZE and manifest["Pending"] is None and
            not manifest["Records"] and not manifest.get("Superseded") and
            manifest["PublicationKey"] == final["Key"] and mf["Verified"] is True and mf["Key"] == final["Key"] and
            mf["Size"] == SIZE and mf["SHA256"] == final["SHA256"], "verified final manifest differs")
    refs = list((manifest["Blocks"] or {}).values()) + (manifest.get("Retired") or [])
    references = {ref["Key"]: ref["SHA256"] for ref in refs}
    require(len(refs) == len(references) == len(sources) and
            references == {src["Key"]: src["SHA256"] for src in sources}, "retained source references differ")
    ids, expected_receipts = set(), set()
    for entry in [final, *sources]:
        key, identity = entry["Key"], entry["Identity"]
        is_final = entry is final
        require((is_final or (key.startswith("chunkfs/" + row["VolumeID"] + "/") and identity["Size"] == BLOCK)) and
                type(identity["ID"]) is int and identity["ID"] > 0 and identity["ID"] not in ids and
                re.fullmatch(r"[a-f0-9]{64}", entry["SHA256"]) and
                entry["PathDigest"] == hashlib.sha256((scope + "\0" + key).encode()).hexdigest(),
                "foreign or duplicate object in retained plan")
        ids.add(identity["ID"])
        scoped = f"sberdisk-sandbox-upload-v1\0{scope}\0{scope}/{key}"
        path_sha = hashlib.sha256(scoped.encode()).hexdigest()
        name = f'{path_sha}-{identity["ID"]}.upload-owned'
        expected_receipts.add(name)
        marker = snapshot / "journal" / name
        require(marker.is_file() and not marker.is_symlink() and marker.stat().st_size <= 2048,
                "missing SDK ownership receipt")
        receipt = json.loads(marker.read_bytes())
        require(receipt["pathDigest"] == path_sha and receipt["sourceSha256"] == entry["SHA256"] and
                receipt["fileId"] == identity["ID"] and receipt["fileBytes"] == identity["Size"] and
                receipt["version"] == (2 if is_final else 1) and
                receipt.get("ownerSha256", "") == (row["PublicationOwnerSHA256"] if is_final else ""),
                "SDK ownership receipt differs from exact provider proof")
    require({p.name for p in (snapshot / "journal").glob("*.upload-owned")} == expected_receipts,
            "unaccounted upload ownership receipt")
    require(json.loads((snapshot / "state/transfer-budget.json").read_bytes()) == proof["ledger"],
            "retained transfer ledger differs from publication")
    log = (snapshot / "retained-plan.log").read_text(encoding="utf-8")
    require("CHUNKFS_GC_PLAN_READONLY_PASS" in log and f"plan_sha256={plan_sha}" in log,
            "independent planner log does not bind these plan bytes")
    return {"retained_plan_sha256": plan_sha, "exact_owned_receipts": len(expected_receipts)}


def accepted_final(result,report,snapshot):
    require(result.get("passed") is True and result.get("exit")==0
            and result.get("phase")=="stock-transmission-cloud-final"
            and result.get("runtime")=="exited" and result.get("oom") is False
            and result.get("helpers_terminal") is True
            and result.get("mount_absent") is True
            and result.get("jwt_discarded") is True
            and result.get("snapshot_copied") is True
            and report.get("oom_killed") is False,
            "not a clean successful test controller")
    proof=result.get("publication")
    require(isinstance(proof,dict),"missing retained publication")
    expected={
        "real_provider":True,"stock":True,
        "size":SIZE,"automatic_final":True,
        "independent_full_final_sha":True,
        "cold_ro_ranges":3,
        "final_manifest_version":4,
        "per_file_stage_ceiling_bytes":STAGE,
        "total_stage_ceiling_bytes":AGGREGATE,
    }
    for key,want in expected.items():
        require(type(proof.get(key)) is type(want) and proof[key]==want,
                "failed publication verification: "+key)
    require(type(proof.get("source_objects")) is int and proof["source_objects"]>0,
            "source identity chain missing")
    require(type(proof.get("staged_records_at_hook")) is int
            and proof["staged_records_at_hook"]>0,
            "no staged stock Transmission records")
    mem=result.get("peak_memory_bytes")
    require(type(mem) is int and 0 < mem <= MEM,"unverified memory safety")
    events=result.get("memory_events")
    require(isinstance(events,dict)
            and all(events.get(k)==0 for k in ("oom","oom_kill")),
            "OOM or missing cgroup event evidence")
    ledger=report.get("ledger")
    require(isinstance(ledger,dict) and ledger["maximum_bytes"]==CAP
            and 0 < ledger["reserved_bytes"]<=CAP
            and ledger["attempted_ops"]>0,"missing bounded final ledger")
    require(report.get("sdk_pending_markers")==0,"pending SDK upload may not be replayed")
    require(snapshot.is_dir() and (snapshot/"result.json").is_file()
            and (snapshot/"state/transfer-budget.json").is_file()
            and (snapshot/"journal").is_dir(),"retained exact snapshot missing")
    persisted=json.loads((snapshot/"result.json").read_bytes())
    require(persisted==proof,"controller publication differs from saved owner proof")
    require(not list((snapshot/"journal").glob("*.pending")),
            "quarantined SDK operation in snapshot")
    require(not list((snapshot/"queue").glob("*.job")),
            "completion queue not drained")
    source=report.get("source_or_final_upload_receipts")
    require(type(source) is int and source>=proof["source_objects"]+1,
            "owned source/final upload receipts incomplete")
    return {
        "accepted":True,"final_size_bytes":SIZE,"full_sha256_verified":True,
        "cold_read_only_ranges":3,"source_objects":proof["source_objects"],
        "owned_upload_receipts":source,"cgroup_peak_bytes":mem,
        "budget_reserved_bytes":ledger["reserved_bytes"],
        "no_oom":True,"no_pending":True,"all_helpers_exited":True,
    }

def observe(action_path):
    action=json.loads(action_path.read_bytes())
    validate_action(action,action_path.parent.name)
    profile=baseline.monitor(action_path)
    status=profile["status"]
    require(status in ("running","exited"),"unrecognized live state")
    require(profile["expected_bytes"]==SIZE
            and profile["container"]==action["container"],"monitor profile mismatch")
    out={
        "container":action["container"],"scope":action["scope"],
        "runtime_status":status,"accepted":False,
        "provider_1gib_gate":"IN_PROGRESS" if status=="running" else "NOT_ACCEPTED",
        "expected_final_bytes":SIZE,"block_bytes":BLOCK,
        "staging_budget_bytes":STAGE,
        "cumulative_limit_bytes":CAP,
        "torrent_progress_pct":profile.get("transmission_progress_pct"),
        "sdk_pending_markers":profile.get("sdk_pending_markers"),
        "owned_receipts":profile.get("source_or_final_upload_receipts"),
        "cgroup_memory_current_bytes":profile.get("current_cgroup_memory_bytes"),
        "oom_killed":profile.get("oom_killed"),
    }
    if status=="running":
        require(profile.get("oom_killed") is False,"OOM during live tier")
        mem=profile.get("current_cgroup_memory_bytes")
        require(type(mem) is int and 0<=mem<=MEM,"memory safety limit")
        events=profile.get("memory_events",{})
        require(events.get("oom")==0 and events.get("oom_kill")==0,
                "OOM memory event")
        require(type(profile.get("sdk_pending_markers")) is int
                and 0<=profile["sdk_pending_markers"]<=1,
                "unexpected quarantine count")
        ledger=profile.get("ledger",{})
        require(ledger.get("maximum_bytes")==CAP
                and type(ledger.get("reserved_bytes")) is int
                and 0<=ledger["reserved_bytes"]<=CAP,"cumulative ledger invalid")
        out["cumulative_reserved_bytes"]=ledger["reserved_bytes"]
        return out
    if action_path.parent.joinpath("result.json").is_file():
        result=json.loads(action_path.parent.joinpath("result.json").read_bytes())
        out["controller_passed"]=result.get("passed") is True
        if out["controller_passed"]:
            snapshot = action_path.parent / "state"
            detail=accepted_final(result,profile,snapshot)
            prefix = action_path.parent.name[:-16]
            if "expected_native_filesystem" in PROFILES[prefix]:
                require(result.get("native_filesystem") == action["expected_native_filesystem"],
                        "missing native ext4 staging proof")
                # Blocks still in local staging can enter the final directly.
                detail.update(verify_current_provenance(snapshot, result["publication"], action["scope"], min_sources=1))
            elif prefix == CURRENT_PREFIX:
                detail.update(verify_current_provenance(snapshot, result["publication"], action["scope"]))
            if "sealed_regression_log_sha256" in PROFILES[prefix]:
                log = action_path.parent / "stock.log"
                exit_file = action_path.parent / "stock.exit"
                require(result.get("native_evidence_copied") is True
                        and log.is_file() and not log.is_symlink()
                        and exit_file.is_file() and not exit_file.is_symlink()
                        and exit_file.read_bytes().strip() == b"0", "missing native terminal stock proof")
                digest = hashlib.sha256()
                with log.open("rb") as stream:
                    for block in iter(lambda: stream.read(1 << 20), b""):
                        digest.update(block)
                require(digest.hexdigest() == result.get("native_log_sha256"), "native stock log differs")
            out.update(detail)
            out["provider_1gib_gate"]="ACCEPTED"
        else:
            out["provider_1gib_gate"]="FAILED"
    return out

def main():
    p=argparse.ArgumentParser(description=__doc__)
    p.add_argument("--action",required=True,type=Path)
    args=p.parse_args()
    try:
        print(json.dumps(observe(args.action),indent=2,sort_keys=True))
    except (OSError,ValueError,KeyError,TypeError,RuntimeError,json.JSONDecodeError) as e:
        print("PINNED_1GIB_READONLY_MONITOR_REFUSED "+type(e).__name__,file=sys.stderr)
        return 1
    return 0

if __name__=="__main__":
    raise SystemExit(main())
