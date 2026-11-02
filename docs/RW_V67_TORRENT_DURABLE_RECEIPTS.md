# v67 — private durable torrent-piece verification receipts

Date: 2026-11-02.
Scope: Linux-only, local stage + torrent v1 metadata verification and
a create-only durable receipt stored OUTSIDE the sparse quota/stage.
No provider networking, torrent peers, or production FUSE mutation.

## Why this is necessary

v66 checks trusted independent SHA256 and torrent v1 SHA1 before
publishing the final sparse slot, but v56 `sparse.json` records only
the trusted SHA256. After a restart there was no durable evidence of
which torrent infohash or piece was involved.

v67 allows creation of a **separate local receipt** bound to the
exact original torrent infohash, piece index, logical offset, size,
torrent piece SHA1 and independently trusted stage SHA256.

A receipt is NOT a digital signature, trusted immutable storage, or
proof that cloud objects are unchanged. When checking it, v67
independently re-reads and hashes the *current* local stage bytes.
The source torrent metadata must itself be independently trusted.

## Commands

After the entire stage has been received and verified:

```bash
mkdir -m 700 /private/torrent-proofs

sberdisk-chunkmerge -mode torrent-proof-create \
  -torrent-file /private/torrents/movie.torrent \
  -torrent-piece-index 1 \
  -stage-dir /private/quota-stages/stage-piece0001 \
  -receipt-file /private/torrent-proofs/movie-piece0001.json
```

On restart or before a later operation, check **both** the
persisted record AND current local content again:

```bash
sberdisk-chunkmerge -mode torrent-proof-verify \
  -torrent-file /private/torrents/movie.torrent \
  -torrent-piece-index 1 \
  -stage-dir /private/quota-stages/stage-piece0001 \
  -receipt-file /private/torrent-proofs/movie-piece0001.json
```

For multi-file v1 torrents, use
`torrent-multi-proof-create` and `torrent-multi-proof-verify`
with otherwise identical options.

Neither operation requires a SberDisk job manifest, cloud token,
`-approve-cloud-writes`, or provider network access.

## Durable creation protocol

1. Require a private preexisting Linux directory (0700) containing
   the receipt. The destination path must be absolute and clean.
   The OS sidecar `<receipt-file>.guard` serializes cooperating
   operations.
2. Verify trusted canonical torrent infohash and exact piece
   index/range, using the earlier strict v64/v65 parsers.
3. Open an existing fully assembled v56 sparse stage using
   `OpenSparseVerifiedReader`. This acquires its OS guard and
   verifies the expected SHA256 before exposing stage data.
4. Stream all bytes through the reader and compute torrent SHA1.
   The streaming reader simultaneously checks its own end-to-end
   SHA256 and reports a truncated or corrupted source.
5. Keep the stage guard held while persisting the receipt.
   The receipt is private 0600, 4 KiB maximum, JSON with known
   fields, and is created using a temporary file, fsync, atomic
   **create-only hard link**, then directory fsync.
6. An existing matching receipt is idempotently accepted without
   rewriting it. A contradictory, symlinked, malformed, or
   unexpectedly altered record is rejected, not replaced.
7. Close the reader and release its OS guard. A hard child-process
   exit after completion leaves a durable record that can be
   independently checked by a new process.

Only one receipt is created at the specified path. Different
piece evidence requires a different independently reviewed path;
an existing conflicting file is never overwritten by this API.

## Verification semantics

- Recheck receipt field validity, identity and private permissions.
- Reopen the same trusted torrent metadata and stage, independently
  hash current stage contents, and compare all saved fields.
- `sha1` mismatch, wrong `infohash`, different stage SHA256,
  corrupted local block, missing stage or canceled context fail.
- If the stage has already been pruned using v61, the receipt
  alone must NOT be treated as current byte verification.
- The receipt is not used by the cloud writer as an automatic
  authorization. The existing independent SberDisk readback and
  journals remain mandatory.
- The private proof directory must stay OUTSIDE the v62 quota root,
  which intentionally refuses unexpected entries.

## Limits

These records are local evidence, not cryptographic signatures and
not a filesystem snapshot. A malicious process with direct write
access to private directories may tamper with metadata or data.
Only cooperating processes respect the stage/receipt advisory locks.

SHA1 is required by BitTorrent v1 but is no longer collision
resistant. The independently trusted stage SHA256 is mandatory.
No large-file cloud finalization, peer networking or automatic
torrent ingestion is implemented.

## Offline acceptance

- Independent stage SHA256 + torrent SHA1 checked before receipt.
- Receipt private 0600, create-only and idempotent without replacing
  an existing inode.
- Different infohash, corrupt JSON, unsafe parent/symlink, damaged
  source stage and incomplete stage reject attestation.
- Hard subprocess restart preserves a committed multi-file receipt,
  and verification rereads current local data.
- CLI tests build the binary, create and verify both single-file
  and multi-file receipts, and then detect damaged stage bytes.
- Final acceptance includes complete Go race tests, tagged offline
  SDK tests, `go vet` and Windows cross-build (the actual receipt
  operation itself remains Linux-only).

No real SberDisk cloud requests or production RW FUSE changes.
