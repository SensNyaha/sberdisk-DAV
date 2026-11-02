# v70 — crash-durable bounded BitTorrent peer subslot assembly

Date: 2026-11-02. Scope: local-only, fixed-size received peer
fragments reassembled into independently trusted existing v56
sparse slots. **No actual TCP peers, trackers, torrent network,
SberDisk cloud operation, deletion or production FUSE RW.**

## Why

v69 produces correct piece-relative peer-wire request ranges of
up to 16 KiB. A v56 sparse slot can be up to 1 MiB. v66 accepts
only a COMPLETE sparse slot, not one peer reply fragment.

v70 adds one separate private fragment spool per sparse slot.
The spool binds the exact torrent infohash, piece index, global
range, torrent SHA1, trusted stage SHA256, slot index, slot offset,
slot length and fixed peer request size in a 0600 `subslot.json`.

All range mapping is exact, including global pieces spanning BEP3
multi-file boundaries and the final short torrent piece.

## CLI example

Create a private spool directory separate from the v62 quota root,
and preinitialize the sparse stage with its independently trusted
SHA256 before accepting any fragments:

```bash
mkdir -m 700 /private/peer-spool-piece1-slot2
sberdisk-chunkmerge -mode torrent-subslot-init \
  -torrent-file /private/meta/movie.torrent \
  -torrent-piece-index 1 \
  -stage-dir /private/quota-stages/stage-piece0001 \
  -subslot-dir /private/peer-spool-piece1-slot2 \
  -block-index 2 -peer-request-bytes 16384
```

Accept a received peer response body that matches one exact
requested piece-relative `begin` and length:

```bash
sberdisk-chunkmerge -mode torrent-subslot-put \
  -torrent-file /private/meta/movie.torrent \
  -torrent-piece-index 1 \
  -stage-dir /private/quota-stages/stage-piece0001 \
  -subslot-dir /private/peer-spool-piece1-slot2 \
  -block-index 2 -peer-request-bytes 16384 \
  -peer-begin 32768 \
  -fragment-file /private/peer-input/response-fragment.bin
```

The `-peer-begin` value is an example, not a universal location:
it MUST match the specified slot's expected piece-relative range.

Check reception with `torrent-subslot-status -subslot-dir DIR`.
After a crash in the interval between committing the final
fragment and publishing the assembled sparse slot, recover with:

```bash
sberdisk-chunkmerge -mode torrent-subslot-promote \
  -torrent-file /private/meta/movie.torrent \
  -torrent-piece-index 1 \
  -stage-dir /private/quota-stages/stage-piece0001 \
  -subslot-dir /private/peer-spool-piece1-slot2 \
  -block-index 2 -peer-request-bytes 16384
```

For multi-file v1 metadata replace the mode prefix
`torrent-subslot-` with `torrent-multi-subslot-` for
`init`, `put` and `promote`. Status is layout-independent.

## Commit/restart guarantees

1. Only Linux private preexisting directories mode 0700, with
   stable OS advisory guard files. The spool is OUTSIDE the
   quota root and sparse stage to avoid invalidating v61/v62
   strict directory layout checks.
2. Stage spec is read under its own OS lock, and its immutable
   offset, size and SHA256 bind the independent spool metadata.
3. The spool descriptor is written to a private fsynced temporary
   file and atomically create-only hard-linked. An existing exact
   descriptor is idempotently accepted; contradictory metadata
   is NEVER overwritten.
4. Each received range has one exact fixed fragment filename.
   Inputs must match the peer-relative request begin and exact
   expected size; overlaps, misalignment, size mismatches and
   conflicting repeated bytes are rejected.
5. New fragment bytes are written exclusively to a 0600
   temporary file, fsynced, atomically renamed to the one fixed
   destination filename, then the directory is fsynced.
6. Crash-left `.subslot-writing` data are uncommitted, ignored
   by read-only status and safely discarded before the next
   write under the spool guard. Unknown files/symlinks fail.
7. Once all fixed fragments are present, promotion assembles
   at most **1 MiB in memory** with exact file identity and size
   checks. It calls the existing v66 verified sparse writer.
8. v66 verifies the full expected trusted SHA256 and torrent
   SHA1 BEFORE publishing the last sparse slot of a piece.
   A SHA mismatch leaves fragment spool intact and does not
   publish an invalid final sparse slot.
9. An interrupted or ambiguous promotion can be explicitly
   retried. Identical already-committed sparse bytes are
   idempotent, conflicting bytes are refused.

## Limitations and disk accounting

The spool can hold up to 1 MiB extra per in-flight sparse slot.
**v62/v63 do not count this external fragment spool** in the logical
stage admission budget. Users must explicitly account for the
separate temporary disk use and leave additional real free space.

The completion flag in `torrent-subslot-status` means only that
all received fragment files exist with expected sizes. It is NOT
equivalent to SHA1/SHA256 verification or `stage_ready`. Promotion
is mandatory for committing the sparse slot, and v67 can later
create a separate durable torrent proof only after full verification.

A spool with a corrupt already committed fragment is intentionally
fail-closed: no automatic overwrite, destructive reset, or cloud
re-upload is attempted. Recovery requires explicit operator review.

This implementation does NOT connect to peers, authenticate network
responses, manage a global downloader queue, implement BitTorrent
handshakes/choking, manage distributed leases, or create immutable
cloud objects. Incoming fragment files are untrusted and must be
checked by v66 before the piece is considered verified.

## Offline test coverage

- 64-KiB slot assembled from four 16-KiB fragments received out of
  order, exact replay and conflicting replay refusal.
- Short final 83-byte torrent piece received with a 1-KiB
  request setting.
- Invalid peer-relative offsets, wrong fragment sizes and
  unsafe spool paths rejected before publication.
- Changed fragment bytes cannot cause a verified stage commit.
- Child subprocess exits after one committed fragment; parent
  resumes from durable state and verifies exact final SHA1/SHA256.
- Idempotent explicit re-promotion after the stage slot is present.
- Single and multi-file layouts, including a piece spanning
  file boundaries; OS guard, unknown spool file and foreign piece
  metadata rejection.
- Crash-left speculative temp ignored by status and discarded by
  the next authorized write, without counting uncommitted bytes.
- Wrong torrent SHA1 does not commit a fully covered slot.
- Actual CLI round-trip for both layouts using separate invocations
  of init/put/promote/status, no token or cloud access.
- Full repository race tests, tagged offline SDK integration,
  `go vet`, Windows cross-build as final acceptance.

No real SberDisk cloud traffic during v70 development.
