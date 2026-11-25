"""Check local evidence from a retained 1 GiB source audit without provider calls."""

import argparse
import hashlib
import json
from pathlib import Path
import re

from audit_purge_receipt_chain import deterministic_range_sha256
from verify_large_publication_evidence import require


BLOCK_BYTES = 4 << 20
BLOCKS = 256
FILE_BYTES = (1 << 30) - 37
PIECES_PER_BLOCK = 16
LEDGER = "state/transfer-budget.json"
FINAL_KEY = "files/large-ordinary.bin"
SHA256 = re.compile(r"[a-f0-9]{64}")


def sha(raw):
    return hashlib.sha256(raw).hexdigest()


def path_digest(scope, key):
    return sha(f"sberdisk-sandbox-upload-v1\0{scope}\0{scope}/{key}".encode())


def read_file(path):
    require(path.is_file() and not path.is_symlink(), "missing or unsafe evidence file")
    return path.read_bytes()


def inventory(root):
    rows = {}
    require(root.is_dir() and not root.is_symlink(), "missing or unsafe snapshot directory")
    for name in ("state", "journal", "queue", "stock"):
        directory = root / name
        require(directory.is_dir() and not directory.is_symlink(), "missing or unsafe evidence directory")
        for file in directory.rglob("*"):
            require(not file.is_symlink(), "unexpected symlink in evidence")
            if file.is_file():
                rows[file.relative_to(root).as_posix()] = read_file(file)
    return rows


def verify_checkpoint(original, current, proofs, action, carried_digests):
    """Match recorded byte ranges and ownership against the unchanged donor snapshot."""
    scope = action["scope"]
    require(re.fullmatch(r"/_go_sberdisk_rwtest_v147large_[a-f0-9]{16}", scope)
            and action["normal_tls"] is True and type(action["max_cloud_posts"]) is int
            and action["max_cloud_posts"] == 0,
            "unexpected audit scope or mutation policy")
    require(original.keys() == current.keys() and
            all(current[key] == raw for key, raw in original.items() if key != LEDGER),
            "non-budget donor evidence changed")
    first, baseline, last = json.loads(original[LEDGER]), action["carried_ledger"], json.loads(current[LEDGER])
    for ledger in (first, baseline, last):
        require(ledger["Version"] == 1 and ledger["Scope"] == scope
                and ledger["MaximumBytes"] == first["MaximumBytes"] == 24_000_000_000
                and type(ledger["ReservedBytes"]) is int and 0 <= ledger["ReservedBytes"] <= ledger["MaximumBytes"]
                and type(ledger["AttemptedOps"]) is int and ledger["AttemptedOps"] >= 0,
                "invalid cumulative ledger")
    charged = last["ReservedBytes"] - baseline["ReservedBytes"]
    operations = last["AttemptedOps"] - baseline["AttemptedOps"]
    require(first["ReservedBytes"] <= baseline["ReservedBytes"] <= last["ReservedBytes"] and
            first["AttemptedOps"] <= baseline["AttemptedOps"] <= last["AttemptedOps"], "ledger regressed")
    carried = action["carried_block_receipts"]
    maximum = action["max_file_gets"]
    require(type(carried) is int and 0 < carried < BLOCKS and len(carried_digests) == carried
            and all(SHA256.fullmatch(digest) for digest in carried_digests)
            and baseline["ReservedBytes"] - first["ReservedBytes"] >= carried * BLOCK_BYTES
            and baseline["AttemptedOps"] - first["AttemptedOps"] >= carried
            and action["exact_new_blocks"] == list(range(carried, BLOCKS))
            and maximum == 2 * (BLOCKS - carried) and action["max_payload_bytes"] == maximum * BLOCK_BYTES
            and charged % BLOCK_BYTES == 0 and len(proofs) - carried <= charged // BLOCK_BYTES <= min(operations, maximum),
            "invalid carried proofs or data GET accounting")

    manifest_raw, = [raw for key, raw in current.items() if re.fullmatch(r"state/volumes/[a-f0-9]{32}/manifest\.json", key)]
    manifest = json.loads(manifest_raw)
    final = manifest["Final"]
    require(manifest["Size"] == FILE_BYTES and manifest["BlockBytes"] == BLOCK_BYTES
            and set(manifest["Blocks"]) == {str(i) for i in range(BLOCKS)}
            and not any(manifest.get(key) for key in ("Pending", "Records", "Superseded"))
            and final["Key"] == manifest["PublicationKey"] == FINAL_KEY
            and final["Size"] == FILE_BYTES and SHA256.fullmatch(final["SHA256"])
            and final["Verified"] is False, "original unverified final or source graph differs")
    queued, = [json.loads(raw) for key, raw in current.items() if re.fullmatch(r"queue/[a-f0-9]{40}\.job", key)]
    entry, = queued["Entries"]
    require(queued["State"] == "blocked" and entry["Size"] == FILE_BYTES and entry["SHA256"] == final["SHA256"],
            "original completion seal differs")
    marker_key, = [key for key in current if key.startswith("journal/") and key.endswith(".pending")]
    marker = json.loads(current[marker_key])
    pending_digest = path_digest(scope, FINAL_KEY)
    owner = dict(VolumeID=manifest["VolumeID"], Key=FINAL_KEY, Size=FILE_BYTES, SHA256=final["SHA256"])
    owner_sha = sha(b"chunkfs-publication-owner-v1\0" + json.dumps(owner, separators=(",", ":")).encode())
    require(marker_key == f"journal/{pending_digest}.pending" and marker["pathDigest"] == pending_digest
            and marker["version"] == 3 and marker["expectedSize"] == FILE_BYTES and not marker.get("sourceSha256")
            and marker["ownerSha256"] == owner_sha
            and sha(current[marker_key]) == action["marker_sha256"], "original pending upload marker differs")

    # The SDK hashes the compact manifest with its encoder's trailing newline.
    manifest_sha = sha(manifest_raw.rstrip(b"\n") + b"\n")
    hashes, ids = {}, set()
    bytes_verified = 0
    for filename, raw in sorted(proofs.items()):
        proof = json.loads(raw)
        index = proof["index"]
        require(type(index) is int and 0 <= index < BLOCKS and filename == f"block-{index:03d}.json",
                "invalid source proof position")
        ref = manifest["Blocks"][str(index)]
        size = min(BLOCK_BYTES, FILE_BYTES - index * BLOCK_BYTES)
        provider = proof["provider"]
        file_id = provider["ID"]
        require(type(file_id) is int and file_id > 0 and file_id not in ids and provider["Size"] == BLOCK_BYTES
                and proof["manifest_sha256"] == manifest_sha and proof["cloud_posts"] == 0
                and proof["first_piece"] == PIECES_PER_BLOCK * index and proof["piece_count"] == PIECES_PER_BLOCK
                and (proof["block_key"], proof["block_sha256"]) == (ref["Key"], ref["SHA256"])
                and proof["logical_bytes"] == size, "source proof differs from manifest or torrent coordinates")
        expected_sha = ref["SHA256"] if size == BLOCK_BYTES else deterministic_range_sha256(index * BLOCK_BYTES, size)
        reported_sha = proof.get("logical_sha256", ref["SHA256"] if index < carried else None)
        require(reported_sha == expected_sha, "logical block SHA-256 differs")
        digest = path_digest(scope, ref["Key"])
        receipt = json.loads(current[f"journal/{digest}-{file_id}.upload-owned"])
        require((receipt["version"], receipt["pathDigest"], receipt["fileId"], receipt["fileBytes"],
                 receipt["sourceSha256"]) == (1, digest, file_id, BLOCK_BYTES, ref["SHA256"]),
                "proof differs from original owned upload receipt")
        ids.add(file_id)
        hashes[filename] = sha(raw)
        bytes_verified += size
    require(all(hashes.get(f"block-{i:03d}.json") == digest for i, digest in enumerate(carried_digests)),
            "carried source proof bytes changed")
    return {"local_checkpoint_consistent": True, "receipts": len(hashes),
            "pieces": PIECES_PER_BLOCK * len(hashes), "logical_bytes": bytes_verified,
            "native_proof_sha256": sha(json.dumps(hashes, sort_keys=True).encode()), "ledger": last,
            "original_pending_exact": True, "provider_calls_by_auditor": 0}


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    for name in ("original", "snapshot", "proofs", "action", "carried-digests"):
        parser.add_argument("--" + name, type=Path, required=True)
    args = parser.parse_args()
    try:
        require(args.proofs.is_dir() and not args.proofs.is_symlink(), "missing or unsafe source proof directory")
        result = verify_checkpoint(inventory(args.original), inventory(args.snapshot),
                                   {file.name: read_file(file) for file in args.proofs.glob("block-*.json")},
                                   json.loads(read_file(args.action)), json.loads(read_file(args.carried_digests)))
    except (OSError, ValueError, KeyError, TypeError) as exc:
        parser.exit(1, f"RETAINED_SOURCE_AUDIT_STOP: {exc}\n")
    print(json.dumps(result, indent=2))


if __name__ == "__main__":
    main()
