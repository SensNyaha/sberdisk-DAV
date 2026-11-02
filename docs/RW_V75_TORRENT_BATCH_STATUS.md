# v75 — offline whole-piece batch progress / integrity snapshot

Date: 2026-11-02. All commands are local-only, with no outgoing
TCP connection and no SberDisk credentials or cloud writes.

## Motivation

v74 can restart a pinned peer batch after a partial transfer, but
did not expose detailed progress stored in private per-slot spools.
v75 adds an independently executable diagnostic snapshot for a
single BitTorrent v1 piece, including global multi-file pieces.

## CLI

```bash
sberdisk-chunkmerge -mode torrent-peer-batch-status \
  -torrent-file /private/torrents/example.torrent \
  -torrent-piece-index 0 \
  -stage-dir /private/sparse/piece0 \
  -peer-batch-root /private/batch0 \
  -peer-request-bytes 4096
```

Use `torrent-multi-peer-batch-status` for multi-file v1 metadata.

Output includes total/committed/missing sparse slots, started and
complete per-slot spools, total bytes of spooled fragments,
estimated remaining useful peer payload, missing request count,
and independently verified whole-piece readiness.

At most 32 relevant per-slot details are printed. The Go API
returns the complete bounded list (at most 16,384 slots).

## Read-only integrity rules

- Require an existing private Linux 0700 batch directory that is
  separate from and not nested within the trusted sparse stage.
- Acquire the shared v74 batch guard; the OS locking layer may
  initialize its advisory `.guard` sidecar. No fragment, stage,
  torrent data or cloud object is otherwise modified.
- Re-read strict v64/v65 torrent metadata and check the v56
  sparse stage's exact logical piece range and whole SHA256.
- Reject any unexpected, outside-of-range or symlinked batch
  child directories. Existing spool descriptors must exactly
  match piece infohash, SHA1, trusted SHA256, slot index, offset,
  slot size and fixed peer request size.
- Recheck fragment file existence, private regular-file mode
  and exact expected length. Corrupt or foreign fragments fail
  closed; the command does not repair or delete anything.
- A saved fragment is only locally received, NOT yet trusted
  until v66's full-piece SHA1+independently trusted SHA256 match.
- A spool may show all fragments complete while its sparse slot
  is still uncommitted after a crash: that state means it needs
  an explicit v70 promotion or the next authorized v74 batch.
- Missing payload counts describe useful response bodies, not
  TCP handshake, control-message or retry overhead; the counts
  are a snapshot and do not reserve bandwidth.
- The per-slot staging spools are outside the v62 logical disk
  quota. Operators must account for their SSD use independently.

## Tests

- Empty 64 KiB piece with four slots; expected 16 missing 4 KiB
  requests and 64 KiB of remaining peer payload.
- One out-of-order 4 KiB fragment: 15 missing requests / 60 KiB.
- After full promotion of the first sparse slot: 12 missing
  requests / 48 KiB. Stage remains not-ready until whole-piece
  verification.
- Multi-file piece crossing file boundaries; full stage yields
  no remaining requests without ever creating a batch spool.
- Foreign infohash, request size mismatch, changed fragment
  length and unexpected slot directory rejected without repair.
- Advisory guard contention, cancelled context and invalid
  request sizes fail closed.
- Real CLI subprocess tests for single/multi metadata, before
  and after one received fragment.
- Full Go race regression, offline tagged SDK tests, go vet and
  Windows cross-build are release gates.

No live cloud or public torrent operations were used.
