"""Prepare a NO-MUTATION 24-ID-per-batch GC plan for the accepted v148 test.

The output is an inventory/planning artifact ONLY: it cannot be passed to
the cloud deletion CLI as authorization. Fresh provider verification,
authorization and separate transactional receipts are still mandatory.
"""
import argparse
import hashlib
import json
from pathlib import Path
import re

from audit_completed_large_tiers import audit_live, read, SCOPE

MAX_BATCH=24
SOURCE_BYTES=222298112
SOURCE_COUNT=106
BLOCK_BYTES=2097152

def require(ok,msg):
    if not ok:
        raise ValueError(msg)

def sha(raw):
    return hashlib.sha256(raw).hexdigest()

def group_sources(rows, max_batch=MAX_BATCH):
    require(type(max_batch) is int and max_batch==24,"unexpected per-pass deletion cap")
    require(len(rows)==106,"unexpected candidate count")
    seen_keys, seen_ids=set(),set()
    validated=[]
    for row in rows:
        key=row["key"]
        object_id=row["id"]
        length=row["size"]
        digest=row["sha256"]
        receipt=row["sdk_receipt_digest"]
        require(isinstance(key,str) and re.fullmatch(r"chunkfs/[a-f0-9]{32}/block-[0-9]{12}-gen-[0-9]{20}",key),
                "not a scoped ChunkFS source")
        require(type(object_id) is int and object_id>0 and object_id not in seen_ids,
                "duplicate/invalid source object ID")
        require(key not in seen_keys and type(length) is int and length==BLOCK_BYTES,
                "duplicate source name or wrong block size")
        require(isinstance(digest,str) and re.fullmatch(r"[0-9a-f]{64}",digest) and
                isinstance(receipt,str) and re.fullmatch(r"[0-9a-f]{64}",receipt),
                "missing source/receipt hashes")
        seen_keys.add(key)
        seen_ids.add(object_id)
        validated.append(row)
    rows=sorted(validated,key=lambda row:(row["key"],row["id"]))
    require(sum(row["size"] for row in rows)==SOURCE_BYTES,"unexpected cumulative source bytes")
    return [
        {"pass":i//max_batch+1,"source_count":len(rows[i:i+max_batch]),
         "bytes":sum(o["size"] for o in rows[i:i+max_batch]),
         "sources":rows[i:i+max_batch]}
        for i in range(0,len(rows),max_batch)
    ]

def prepare(directory):
    accepted=audit_live(directory)
    require(accepted["passed"] and accepted["real_provider"] and
            accepted["source_objects"]==SOURCE_COUNT and
            accepted["source_bytes"]==SOURCE_BYTES and
            accepted["matching_receipts"]==SOURCE_COUNT+2,
            "multifile provider audit not accepted")
    snapshot=directory/"snapshot"
    review=read(snapshot/"review.json")
    scope=review["Scope"]
    require(scope==SCOPE and review["DryRun"] is True and review["MutationAuthorized"] is False,
            "unexpected source review")
    rows=[]
    protected=[]
    journal=snapshot/"journal"
    for file in review["Files"]:
        final=file["Final"]
        protected.append(dict(key=final["Key"],id=final["Identity"]["ID"],
                             size=final["Identity"]["Size"],sha256=final["SHA256"]))
        volume=file["VolumeID"]
        for item in file["Sources"]:
            key=item["Key"]
            ident=item["Identity"]
            require(key.startswith("chunkfs/"+volume+"/"),"foreign source volume")
            sdk_digest=sha(("sberdisk-sandbox-upload-v1\0"+scope+"\0"+scope+"/"+key).encode())
            receipt_name=f'{sdk_digest}-{ident["ID"]}.upload-owned'
            receipt=read(journal/receipt_name)
            require(receipt["fileId"]==ident["ID"] and
                    receipt["sourceSha256"]==item["SHA256"] and
                    receipt["fileBytes"]==ident["Size"] and
                    receipt["pathDigest"]==sdk_digest,
                    "source is not bound to its exact original receipt")
            rows.append(dict(key=key,id=ident["ID"],size=ident["Size"],
                             sha256=item["SHA256"],sdk_receipt_digest=sdk_digest))
    batches=group_sources(rows)
    require([x["source_count"] for x in batches]==[24,24,24,24,10],
            "unexpected batch allocation")
    require(len(protected)==2 and not {p["id"] for p in protected}.intersection(
        row["id"] for row in rows), "protected final selected for cleanup")
    require(sum(b["bytes"] for b in batches)==SOURCE_BYTES,"incomplete source groups")
    return {
        "version":1,"review_scope":scope,
        "controller_sha256":accepted["retained_controller_sha256"],
        "source_review_sha256":accepted["review_sha256"],
        "real_provider_test_accepted":True,
        "source_count":SOURCE_COUNT,"expected_reclaimable_source_bytes":SOURCE_BYTES,
        "protected_finals":sorted(protected,key=lambda p:p["key"]),
        "max_objects_per_pass":MAX_BATCH,"pass_count":len(batches),
        "passes":batches,
        "dry_run":True,"cloud_mutations_authorized":False,
        "permanent_purge_authorized":False,
        "requires_fresh_provider_verification":True,
        "requires_transactional_gc_receipts":True,
        "no_provider_calls_by_this_planner":True,
    }

def main():
    p=argparse.ArgumentParser(description=__doc__)
    p.add_argument("--directory",type=Path,required=True)
    p.add_argument("--output",type=Path,required=True)
    args=p.parse_args()
    try:
        plan=prepare(args.directory)
        require(not args.output.exists(),"one-use plan already exists")
        with args.output.open("x",encoding="utf-8") as out:
            json.dump(plan,out,indent=2)
            out.write("\n")
        print("MULTIFILE_GC_DRYRUN_READY "+json.dumps({
            "source_count":plan["source_count"],
            "pass_counts":[p["source_count"] for p in plan["passes"]],
            "expected_reclaimable_source_bytes":plan["expected_reclaimable_source_bytes"],
            "protected_finals":len(plan["protected_finals"]),
            "mutations_authorized":plan["cloud_mutations_authorized"],
            "plan_sha256":sha(args.output.read_bytes())}))
    except (OSError,ValueError,KeyError,TypeError,json.JSONDecodeError) as exc:
        print("MULTIFILE_GC_DRYRUN_REFUSED "+type(exc).__name__)
        return 1
    return 0

if __name__=="__main__":
    raise SystemExit(main())
