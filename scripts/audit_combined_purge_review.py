"""Offline audit of a fresh two-job purge plan against two sealed completed GC receipts.

First purge only: historical purge receipts are not admitted. No provider
requests, quota changes, or mutation authority are implied by this audit.
"""
import argparse
import hashlib
import json
from pathlib import Path, PurePosixPath
import re
import stat

from audit_512_gc_plan import SHA_RE, SCOPE_RE, SOURCE_RE, exact_object, require

MAX_BYTES = 4 << 20
MAX_SOURCES = 4096
BINDING = ("Version", "Backend", "Scope", "State", "Queue", "QueueID")
HEX_ID = re.compile(r"[a-f0-9]{32}")
INFOHASH = re.compile(r"[a-f0-9]{40}")


def sha(raw):
    return hashlib.sha256(raw).hexdigest()


def unique_object(pairs):
    result = {}
    for key, value in pairs:
        require(key not in result, "duplicate JSON field")
        result[key] = value
    return result


def go_json(value, indent=None):
    text = json.dumps(value, ensure_ascii=False, allow_nan=False, indent=indent,
                      separators=(",", ":") if indent is None else None)
    for old, new in (("&", "\\u0026"), ("<", "\\u003c"), (">", "\\u003e"),
                     ("\u2028", "\\u2028"), ("\u2029", "\\u2029")):
        text = text.replace(old, new)
    return (text + "\n").encode()


def sealed(path, expected):
    require(isinstance(expected, str) and SHA_RE.fullmatch(expected), "invalid SHA pin")
    info = path.lstat()
    require(stat.S_ISREG(info.st_mode) and 0 < info.st_size <= MAX_BYTES, "unsafe evidence file")
    raw = path.read_bytes()
    require(len(raw) == info.st_size and sha(raw) == expected, "evidence SHA differs")
    obj = json.loads(raw, object_pairs_hook=unique_object)
    require(isinstance(obj, dict), "invalid evidence root")
    return obj, raw


def uint(value, lower, upper):
    return type(value) is int and lower <= value <= upper


def strict_equal(left, right):
    # Python otherwise considers 1, 1.0 and True equal, unlike Go's
    # typed integer and boolean decoder.
    return json.dumps(left, sort_keys=True, allow_nan=False) == json.dumps(right, sort_keys=True, allow_nan=False)


def readonly_plan(plan, scope):
    require(type(plan["Version"]) is int and plan["Version"] == 1
            and plan["Backend"] == "sberdisk" and plan["Scope"] == scope
            and plan["DryRun"] is True and plan["RequiresFreshReview"] is True
            and plan["MutationAuthorized"] is False, "plan scope or authority differs")
    require(HEX_ID.fullmatch(plan["QueueID"]), "queue ID differs")
    for field in ("State", "Queue"):
        path = PurePosixPath(plan[field])
        require(path.is_absolute() and ".." not in path.parts and str(path) == plan[field],
                "invalid state/queue path")
    require(plan["State"] != plan["Queue"], "state and queue overlap")


def frame_seals(plan):
    require(INFOHASH.fullmatch(plan["InfoHash"])
            and SHA_RE.fullmatch(plan["NamespaceSHA256"]) and SHA_RE.fullmatch(plan["QueueSHA256"])
            and isinstance(plan["Manifests"], dict)
            and all(HEX_ID.fullmatch(key) and SHA_RE.fullmatch(value)
                    for key, value in plan["Manifests"].items()), "invalid final-only frame seals")
    return (plan["NamespaceSHA256"], plan["QueueSHA256"], plan["Manifests"])


def audit(purge_path, purge_sha, scope, receipts):
    require(SCOPE_RE.fullmatch(scope) and len(receipts) == 2, "expected two exact GC receipts")
    purge, raw_purge = sealed(purge_path, purge_sha)
    require(raw_purge == go_json(purge, indent=2), "purge plan encoding differs")
    readonly_plan(purge, scope)
    require(SHA_RE.fullmatch(purge["GCReceiptsSHA256"])
            and purge["PurgeHistorySHA256"] == sha(b"null\n"), "prior purge history or receipt digest differs")
    expected, finals, bodies, ids, keys, volumes, files = {}, {}, {}, set(), set(), set(), set()
    for path, tx_sha, plan_sha in receipts:
        tx, raw = sealed(path, tx_sha)
        require(SHA_RE.fullmatch(plan_sha) and plan_sha not in bodies
                and path.name == f"gc-tx-{plan_sha}.json" and raw == go_json(tx),
                "GC receipt encoding or identity differs")
        plan = tx["Plan"]
        readonly_plan(plan, scope)
        frame_seals(plan)
        require(tx["PlanSHA256"] == plan_sha == sha(go_json(plan, indent=2))
                and type(tx["Version"]) is int and tx["Version"] == 1
                and tx["Phase"] == "complete" and SHA_RE.fullmatch(tx["ExecutionQueueSHA256"])
                and not tx.get("Scoped") and not tx.get("OwnedPolicySHA256"),
                "GC receipt is not a completed manual transaction")
        require(all(plan[k] == purge[k] for k in BINDING), "GC scope binding differs")
        row, = plan["Files"]
        volume, ident = row["VolumeID"], row["ID"]
        require(HEX_ID.fullmatch(volume) and HEX_ID.fullmatch(ident) and volume not in volumes
                and ident not in files and plan["InfoHash"] not in finals, "duplicate job, volume or file")
        volumes.add(volume)
        files.add(ident)
        final = row["Final"]
        final_size = exact_object(final, scope, "files/", ids, keys)
        require(uint(plan["FinalBytes"], final_size, final_size), "GC final size differs")
        sources = row["Sources"]
        require(isinstance(sources, list) and uint(plan["SourceObjects"], 1, MAX_SOURCES)
                and len(sources) == plan["SourceObjects"], "GC source count differs")
        size = 0
        for source in sources:
            match = SOURCE_RE.fullmatch(source["Key"])
            require(match and match[1] == volume, "foreign GC source")
            length = exact_object(source, scope, "chunkfs/", ids, keys)
            require(length <= 16 << 20, "oversized GC source")
            size += length
            expected[source["Key"]] = source
        require(uint(plan["SourceBytes"], size, size) and
                tx["Attempts"] == {s["Key"]: "confirmed" for s in sources},
                "incomplete GC receipt or source bytes differ")
        finals[plan["InfoHash"]] = (plan, row)
        bodies[plan_sha] = raw[:-1]

    # Go reads GC receipts by lexicographically sorted filename and hashes
    # Encoder.Encode([]completionGCTx), including its terminating newline.
    digest = sha(b"[" + b",".join(bodies[k] for k in sorted(bodies)) + b"]\n")
    require(purge["GCReceiptsSHA256"] == digest, "combined GC receipt digest differs")
    targets = purge["Sources"]
    require(isinstance(targets, list) and strict_equal(targets, [expected[k] for k in sorted(expected)])
            and uint(purge["SourceObjects"], len(expected), len(expected))
            and 0 < len(expected) <= MAX_SOURCES
            and uint(purge["SourceBytes"], sum(s["Identity"]["Size"] for s in targets),
                     sum(s["Identity"]["Size"] for s in targets)), "purge targets differ from exact GC union")
    contexts = purge["Contexts"]
    require(isinstance(contexts, list) and [c["InfoHash"] for c in contexts] == sorted(finals),
            "purge final-only job set differs")
    reference = None
    for context in contexts:
        readonly_plan(context, scope)
        seals = frame_seals(context)
        require(reference is None or seals == reference, "purge contexts use different snapshots")
        reference = seals
        plan, row = finals[context["InfoHash"]]
        final_only = dict(row, Sources=None)
        require(all(context[k] == plan[k] for k in BINDING)
                and all(strict_equal(context.get(k), plan.get(k)) for k in ("PublicationProtocol", "PublicationPrefix"))
                and strict_equal(context["Files"], [final_only])
                and uint(context["SourceObjects"], 0, 0) and uint(context["SourceBytes"], 0, 0)
                and uint(context["FinalBytes"], plan["FinalBytes"], plan["FinalBytes"])
                and set(context["Manifests"]) == files, "protected final or frame differs")
    final_bytes = sum(plan["FinalBytes"] for plan, _ in finals.values())
    require(uint(purge["FinalBytes"], final_bytes, final_bytes), "combined final bytes differ")
    quota = purge["Quota"]
    total, used, available = (quota[k] for k in ("TotalBytes", "UsedBytes", "AvailableBytes"))
    require(uint(total, 1, (1 << 63)-1) and uint(used, 0, total) and uint(available, 0, total)
            and used + available == total and used >= purge["SourceBytes"], "invalid quota observation")
    return dict(passed=True, mode="OFFLINE_ONLY", provider_calls=0, mutation_authorized=False,
                fresh_provider_review_required=True, purge_plan_sha256=purge_sha,
                gc_receipts_sha256=digest, source_objects=len(expected), source_bytes=purge["SourceBytes"],
                protected_finals=len(finals), final_bytes=final_bytes)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--scope", required=True)
    parser.add_argument("--purge-plan", type=Path, required=True)
    parser.add_argument("--purge-sha256", required=True)
    parser.add_argument("--gc-receipt", nargs=3, action="append", required=True,
                        metavar=("PATH", "TX_SHA256", "PLAN_SHA256"))
    args = parser.parse_args()
    try:
        result = audit(args.purge_plan, args.purge_sha256, args.scope,
                       [(Path(path), tx, plan) for path, tx, plan in args.gc_receipt])
    except (OSError, ValueError, TypeError, KeyError) as exc:
        parser.exit(1, f"COMBINED_PURGE_REVIEW_STOP: {exc}\n")
    print(json.dumps(result, sort_keys=True))


if __name__ == "__main__":
    main()
