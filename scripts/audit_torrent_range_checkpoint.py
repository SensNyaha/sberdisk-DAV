"""Verify a reviewed prefix of torrent piece receipts and its carried GET budget."""

import argparse
import hashlib
import json
from pathlib import Path
import re
import sys


SHA256 = re.compile(r"[0-9a-f]{64}")
SCOPE = re.compile(r"/_go_sberdisk_rwtest_[a-z0-9_-]{1,96}")
RECEIPT_NAME = re.compile(r"range-audit-[0-9]{2}-[0-9]{4,6}\.json")
SNAPSHOT_FIELDS = {"manifest_sha", "torrent_sha", "resume_sha", "candidate_sha"}
LEDGER_FIELDS = ("Version", "Scope", "MaximumBytes", "ReservedBytes", "AttemptedOps")


def require(condition, message):
    if not condition:
        raise ValueError(message)


def unique_fields(pairs):
    result = {}
    for key, value in pairs:
        require(key not in result, "duplicate JSON field")
        result[key] = value
    return result


def digest(data):
    return hashlib.sha256(data).hexdigest()


def is_digest(value):
    return isinstance(value, str) and SHA256.fullmatch(value) is not None


def read_pinned(path, expected, limit):
    require(is_digest(expected), "invalid expected SHA-256")
    require(path.is_file() and not path.is_symlink(), "missing or unsafe evidence file")
    with path.open("rb") as stream:
        data = stream.read(limit + 1)
    require(len(data) <= limit and digest(data) == expected, "evidence size or SHA-256 differs")
    return json.loads(data, object_pairs_hook=unique_fields)


def integer(value, low, high):
    return type(value) is int and low <= value <= high


def power_of_two(value, low, high):
    return integer(value, low, high) and (value & (value - 1)) == 0


def ledger_position(ledger, scope, maximum_bytes, maximum_ops):
    require(isinstance(ledger, dict) and ledger.keys() == set(LEDGER_FIELDS) and
            type(ledger["Version"]) is int and ledger["Version"] == 1 and
            ledger["Scope"] == scope and type(ledger["MaximumBytes"]) is int and
            ledger["MaximumBytes"] == maximum_bytes and
            integer(ledger["ReservedBytes"], 0, maximum_bytes) and
            integer(ledger["AttemptedOps"], 0, maximum_ops), "invalid or foreign transfer ledger")
    return ledger["ReservedBytes"], ledger["AttemptedOps"]


def ledger_digest(ledger):
    # Match the compact Go transferBudgetDisk encoding, including field order.
    ordered = {key: ledger[key] for key in LEDGER_FIELDS}
    return digest(json.dumps(ordered, separators=(",", ":")).encode())


def count_reads(before, after, block_bytes):
    byte_delta, op_delta = after[0] - before[0], after[1] - before[1]
    require(op_delta >= 0 and byte_delta == op_delta * block_bytes,
            "transfer ledger went backwards or charged a different read size")
    return op_delta


def verified_interval(interval, first, end, size, piece_bytes):
    offset = first * piece_bytes
    length = min(size, end * piece_bytes) - offset
    geometry = {"FirstPiece": first, "EndPiece": end, "Offset": offset, "Length": length}
    require(all(type(interval[key]) is int and interval[key] == expected
                for key, expected in geometry.items()), "range coverage or geometry differs")
    audit = interval["Audit"]
    bits = audit["Verified"]
    require(isinstance(bits, list) and len(bits) == end - first and
            all(type(value) is bool for value in bits) and is_digest(audit["SnapshotSHA256"]),
            "invalid piece bitmap or range SHA-256")
    count = sum(bits)
    verified_bytes = sum(min(piece_bytes, size - (first + i) * piece_bytes)
                         for i, ok in enumerate(bits) if ok)
    require(type(audit["VerifiedPieces"]) is int and audit["VerifiedPieces"] == count and
            type(audit["VerifiedBytes"]) is int and audit["VerifiedBytes"] == verified_bytes,
            "piece counters disagree with bitmap")
    return bits, count, verified_bytes


def audit_checkpoint(root, review_path, review_sha):
    require(root.is_dir() and not root.is_symlink(), "unsafe evidence directory")
    review = read_pinned(review_path, review_sha, 2 << 20)
    scope = review["scope"]
    require(type(review["version"]) is int and review["version"] == 1 and
            isinstance(scope, str) and SCOPE.fullmatch(scope), "unsupported review or scope")
    size, piece_bytes = review["file_bytes"], review["piece_bytes"]
    block_bytes, range_pieces = review["block_bytes"], review["range_pieces"]
    require(integer(size, 1, 1 << 40) and power_of_two(piece_bytes, 16 << 10, 64 << 20) and
            power_of_two(block_bytes, 4 << 10, 16 << 20) and
            integer(range_pieces, 1, 100000), "invalid torrent geometry")
    piece_count = 1 + (size - 1) // piece_bytes
    require(piece_count <= 100000, "torrent exceeds piece limit")
    snapshot = review["snapshot"]
    require(isinstance(snapshot, dict) and snapshot.keys() == SNAPSHOT_FIELDS and
            all(is_digest(value) for value in snapshot.values()), "invalid snapshot binding")

    maximum_bytes = review["maximum_bytes"]
    maximum_ops = review["maximum_operations"]
    maximum_gets = review["maximum_audit_gets"]
    require(integer(maximum_bytes, 1, 64_000_000_000) and integer(maximum_ops, 1, 50000) and
            integer(maximum_gets, 1, maximum_ops), "invalid audit limits")
    start = review["starting_ledger"]
    first_position = ledger_position(start, scope, maximum_bytes, maximum_ops)
    require(ledger_digest(start) == review["starting_ledger_sha256"], "starting ledger SHA-256 differs")
    current_sha = review["current_ledger_sha256"]
    current = read_pinned(root / "transfer-budget.json", current_sha, 4096)
    current_position = ledger_position(current, scope, maximum_bytes, maximum_ops)
    total_gets = count_reads(first_position, current_position, block_bytes)
    require(total_gets <= maximum_gets, "reviewed GET ceiling exceeded")

    receipts = review["receipts"]
    require(isinstance(receipts, list) and len(receipts) <= 1 + (piece_count - 1) // range_pieces,
            "too many range receipts")
    previous, first = first_position, 0
    verified_pieces = verified_bytes = completed_range_gets = 0
    mismatching = []
    for pin in receipts:
        name = pin["name"]
        end = min(first + range_pieces, piece_count)
        require(isinstance(name, str) and RECEIPT_NAME.fullmatch(name) and
                int(name.removesuffix(".json").rsplit("-", 1)[1]) == first,
                "unsafe or out-of-order range receipt name")
        receipt = read_pinned(root / name, pin["sha256"], 1 << 20)
        require(receipt["scope"] == scope and receipt["writer_authorized"] is False and
                type(receipt["cloud_mutations"]) is int and receipt["cloud_mutations"] == 0 and
                all(receipt[key] == value for key, value in snapshot.items()),
                "range receipt belongs to a different snapshot or policy")
        before = ledger_position(receipt["before"], scope, maximum_bytes, maximum_ops)
        after = ledger_position(receipt["after"], scope, maximum_bytes, maximum_ops)
        # A stopped attempt can consume budget between two durable receipts.
        count_reads(previous, before, block_bytes)
        completed_range_gets += count_reads(before, after, block_bytes)
        require(ledger_digest(receipt["after"]) == receipt["ledger_sha"], "range ledger SHA-256 differs")
        bits, count, byte_count = verified_interval(receipt["range"], first, end, size, piece_bytes)
        mismatching.extend(i for i, ok in enumerate(bits, first) if not ok)
        verified_pieces += count
        verified_bytes += byte_count
        previous, first = after, end
    count_reads(previous, current_position, block_bytes)

    remaining_gets = min(maximum_gets - total_gets, maximum_ops - current_position[1],
                         (maximum_bytes - current_position[0]) // block_bytes)
    return dict(review_sha256=review_sha, scope=scope, snapshot=snapshot, scan_complete=first == piece_count,
                covered_pieces=first, total_pieces=piece_count,
                next_piece=first if first < piece_count else None,
                next_end_piece=min(first + range_pieces, piece_count) if first < piece_count else None,
                verified_pieces=verified_pieces, verified_bytes=verified_bytes, mismatching_pieces=mismatching,
                ledger_sha256=current_sha, reserved_bytes=current_position[0], attempted_ops=current_position[1],
                completed_range_gets=completed_range_gets, other_charged_gets=total_gets - completed_range_gets,
                remaining_gets=remaining_gets, whole_file_sha_verified=False, writer_authorized=False)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--evidence", required=True, type=Path)
    parser.add_argument("--review", required=True, type=Path)
    parser.add_argument("--review-sha256", required=True)
    args = parser.parse_args()
    try:
        output = audit_checkpoint(args.evidence, args.review, args.review_sha256)
    except (OSError, KeyError, TypeError, ValueError, RecursionError) as error:
        print(f"Range audit checkpoint refused: {error}", file=sys.stderr)
        return 1
    print(json.dumps(output, sort_keys=True))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
