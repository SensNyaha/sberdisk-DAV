"""Verify a native GET-only GC plan against a sealed retained copy.

Run after the planner exits. Reads local state and systemd evidence only.
The report grants no mutation authority.
"""

import argparse
import hashlib
import json
from pathlib import Path
import re
import stat
import subprocess

from audit_512_gc_plan import exact_object
from audit_native_one_owner_lifecycle import (
    HEX, owner_sha, read, require, sha, source_map, verify_upload,
)
from collect_native_one_owner_lifecycle import KEYS, journal_bytes, props
from native_terminal_unit_proof import INVOCATION, UNIT_NAME, verify_terminal_unit


LEDGER = "state/transfer-budget.json"
PLAN = "review/gc-plan.json"
MARKER = "CHUNKFS_GC_PLAN_READONLY_PASS"


def inventory(root):
    require(root.is_dir() and not root.is_symlink(), "unsafe snapshot root")
    entries = {}
    for group in ("state", "queue", "journal"):
        top = root / group
        require(top.is_dir() and not top.is_symlink(), "unsafe evidence directory")
        for path in [top, *top.rglob("*")]:
            info = path.lstat()
            attrs = [stat.S_IMODE(info.st_mode), info.st_uid, info.st_gid]
            if stat.S_ISREG(info.st_mode):
                require(info.st_nlink == 1, "hard-linked evidence file")
                attrs.append(sha(path))
            else:
                require(stat.S_ISDIR(info.st_mode), "unexpected state entry type")
            entries[path.relative_to(root).as_posix()] = attrs
    return entries


def verify_copy(review, original, copy, before, after, ledger_owner):
    require(review["version"] == 1 and review["authorization"] == "preparation-only",
            "unexpected authority in retained copy seal")
    expected = review["inventory"]
    require(original == expected, "original evidence changed")
    require(copy.keys() == expected.keys() and all(copy[key] == value for key, value in
            expected.items() if key != LEDGER) and copy[LEDGER][:3] == [expected[LEDGER][0], *ledger_owner],
            "copied evidence changed outside cumulative ledger")
    require(before == review["ledger"] and before.keys() == after.keys() and
            before["Version"] == 1 and before["Scope"] == review["scope"] and
            all(after[key] == before[key] for key in ("Version", "Scope", "MaximumBytes")),
            "ledger binding changed")
    require(0 <= before["ReservedBytes"] < after["ReservedBytes"] <= before["MaximumBytes"]
            and 0 <= before["AttemptedOps"] < after["AttemptedOps"], "ledger did not advance")


def verify_plan(plan, review, proof, snapshot):
    scope = review["scope"]
    require(re.fullmatch(r"/_go_sberdisk_rwtest_v151lifecycle_[0-9a-f]{16}", scope),
            "unexpected retained scope")
    require(plan["Version"] == 1 and plan["DryRun"] is True and
            plan["MutationAuthorized"] is False and plan["RequiresFreshReview"] is True and
            plan["Backend"] == "sberdisk" and plan["PublicationProtocol"] == 1 and
            plan["Scope"] == proof["scope"] == scope and plan["InfoHash"] == proof["info_hash"] and
            re.fullmatch(r"[0-9a-f]{40}", plan["InfoHash"]), "unexpected plan scope or authority")
    tree = read(snapshot / "state/tree.json")
    binding = read(snapshot / "queue/binding.json")
    require(plan["State"] == binding["State"] and plan["Queue"] == tree["CompletionQueue"] and
            plan["QueueID"] == tree["CompletionQueueID"] and
            plan["PublicationPrefix"] == binding["PublicationPrefix"] == tree["PublicationPrefix"] == "files",
            "plan state, queue or publication binding differs")
    row, = plan["Files"]
    ident, volume = row["ID"], row["VolumeID"]
    require(INVOCATION.fullmatch(ident) and INVOCATION.fullmatch(volume) and
            set(plan["Manifests"]) == {ident},
            "invalid plan volume identity")
    manifest_path = snapshot / "state/volumes" / ident / "manifest.json"
    manifest = read(manifest_path)
    require(manifest["VolumeID"] == volume and
            plan["Manifests"][ident] == hashlib.sha256(manifest_path.read_bytes() + b"\n").hexdigest(),
            "reviewed volume differs from retained manifest")
    job = read(snapshot / "queue/history" / (plan["InfoHash"] + ".job"))
    require(job["State"] == "complete" and job["InfoHash"] == plan["InfoHash"],
            "plan job is not the original completed publication")
    final = row["Final"]
    final_size = exact_object(final, scope, "files/", set(), set())
    expected = review["final"]
    require(job["Entries"] == [{"ID": ident, "File": row["File"], "SHA256": expected["sha256"],
                                "Size": expected["size"]}] and
            final["Key"] == expected["key"] == proof["final_key"] == "files/" + row["File"] and
            final["SHA256"] == expected["sha256"] == proof["final_sha256"] and
            final["Identity"]["ID"] == expected["id"] and final_size == plan["FinalBytes"] == expected["size"],
            "protected final identity differs")
    require(row["PublicationOwnerSHA256"] == owner_sha(volume), "final owner digest differs")
    verify_upload(snapshot / "journal", scope, final, row["PublicationOwnerSHA256"])

    sources = source_map(row["Sources"], volume, scope)
    require(sources == source_map(review["source_objects"], volume, scope) ==
            source_map(proof["sources"], volume, scope), "original source identities differ")
    refs = [*(manifest["Blocks"] or {}).values(), *(manifest.get("Retired") or [])]
    require(len(refs) == len(sources) and {ref["Key"]: ref["SHA256"] for ref in refs} ==
            {key: row["SHA256"] for key, row in sources.items()}, "original source references differ")
    require(len(sources) == plan["SourceObjects"] and expected["id"] not in
            {source["Identity"]["ID"] for source in sources.values()} and
            sum(source["Identity"]["Size"] for source in sources.values()) ==
            plan["SourceBytes"] == review["source_bytes"], "source totals or identities differ")


def verify_commit_marker(state, journal, unit, invocation, prefix, marker):
    terminal = verify_terminal_unit(state, journal, unit, invocation, require_controller=False)
    require(terminal["success"], "unit exited unsuccessfully")
    rows = [json.loads(line) for line in journal.splitlines() if line.strip()]
    matches = [row for row in rows if row.get("_SYSTEMD_UNIT") == unit
               and str(row.get("MESSAGE", "")).startswith(prefix)]
    require(len(matches) == 1 and matches[0]["MESSAGE"] == marker, "terminal marker differs from plan")
    owner = [matches[0][key] for key in ("_UID", "_GID")]
    require(all(re.fullmatch(r"[0-9]{1,10}", value) for value in owner), "invalid process owner")
    return [int(value) for value in owner]


def verify_exit(state, journal, unit, invocation, plan, plan_sha):
    marker = (f'{MARKER} files=1 source_objects={plan["SourceObjects"]} '
              f'source_bytes={plan["SourceBytes"]} final_bytes={plan["FinalBytes"]} '
              f'plan_sha256={plan_sha} mutation_authorized=false')
    return verify_commit_marker(state, journal, unit, invocation, MARKER, marker)


def audit(snapshot, review_sha, unit, invocation):
    require(HEX.fullmatch(review_sha) and UNIT_NAME.fullmatch(unit) and
            INVOCATION.fullmatch(invocation), "invalid pinned evidence identity")
    state = props(unit, KEYS)
    journal = journal_bytes(unit, extra_fields=("_UID", "_GID"))
    require(verify_terminal_unit(state, journal, unit, invocation, require_controller=False)["success"],
            "planner exited unsuccessfully")
    require(not (Path("/sys/fs/cgroup/system.slice") / unit).exists(), "planner cgroup remains")

    seal = snapshot / "copy-review.json"
    review = read(seal)
    require(sha(seal) == review_sha and snapshot == Path(review["copy"]), "retained copy seal differs")
    original = Path(review["original"])
    require(not snapshot.samefile(original), "original and copy alias one directory")
    original_inventory, copy_inventory = inventory(original), inventory(snapshot)
    plan_path = snapshot / PLAN
    require(plan_path.parent.is_dir() and not plan_path.parent.is_symlink(), "unsafe plan directory")
    plan = read(plan_path)
    plan_sha = sha(plan_path)
    ledger_owner = verify_exit(state, journal, unit, invocation, plan, plan_sha)
    before, after = read(original / LEDGER), read(snapshot / LEDGER)
    verify_copy(review, original_inventory, copy_inventory, before, after, ledger_owner)
    proof = original / "retained-lifecycle-resume-01/source-proof.json"
    source_proof = read(proof)
    require(sha(proof) == review["source_proof_sha256"], "carried source proof changed")
    verify_plan(plan, review, source_proof, snapshot)
    require(after["ReservedBytes"] - before["ReservedBytes"] >= plan["SourceBytes"] + plan["FinalBytes"],
            "ledger lacks the plan's payload reads")
    require(props(unit, KEYS) == state, "planner status changed during audit")
    return {"plan_sha256": plan_sha, "invocation": invocation, "source_objects": plan["SourceObjects"],
            "source_bytes": plan["SourceBytes"], "final_bytes": plan["FinalBytes"], "ledger": after,
            "original_evidence_exact": True, "non_budget_copy_evidence_exact": True, "ledger_owner": ledger_owner,
            "audit_provider_calls": 0, "mutation_authorized": False}


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--snapshot", type=Path, required=True)
    parser.add_argument("--review-sha256", required=True)
    parser.add_argument("--unit", required=True)
    parser.add_argument("--invocation", required=True)
    args = parser.parse_args()
    try:
        report = audit(args.snapshot, args.review_sha256, args.unit, args.invocation)
    except (OSError, ValueError, KeyError, TypeError, subprocess.SubprocessError) as exc:
        parser.exit(1, f"GC review audit failed: {exc}\n")
    print(json.dumps(report, sort_keys=True))


if __name__ == "__main__":
    main()
