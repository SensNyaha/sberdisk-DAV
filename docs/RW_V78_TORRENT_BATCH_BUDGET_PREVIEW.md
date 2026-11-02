# v78 — offline exact-payload torrent batch budget preview

Date: 2026-11-02.
Scope: local-only, no peer TCP, no tracker or DHT, no SberDisk
credentials, no cloud calls and no production writable FUSE.

## Overview

v77 introduced correct useful-payload budgets for short final
BitTorrent v1 pieces. v78 shows the same bounded scheduling
estimate *before* choosing to approve any network connection.

For single-file BEP3 metadata:

```bash
sberdisk-chunkmerge -mode torrent-peer-batch-preview \
  -torrent-file /private/torrents/file.torrent \
  -torrent-piece-index 0 \
  -stage-dir /private/stages/piece0 \
  -peer-batch-root /private/peer-batch \
  -peer-request-bytes 4096 \
  -peer-batch-bytes 8192
```

For multi-file v1 use `torrent-multi-peer-batch-preview`.
Neither command requires `-approve-peer-network` or a SberDisk
cloud-write approval.

## Output

- Proposed **useful peer payload** budget and planned bytes.
- Budget bytes that would remain unused.
- Count of proposed peer requests and TCP peer sessions.
- Number of slots whose fragments are already fully saved
  locally and can be promoted without TCP.
- Total locally missing requests, plus bounded per-slot preview
  details for first 32 relevant slots.
- Whether the whole piece is already SHA256+SHA1 verified.

The Go API returns all missing-slot preview details, bounded by
v56's maximum stage block count (16,384). The session count is
estimated using the v74/v77 maximum of 64 sequential requests
per session and at most 32 peer sessions in one run.

## Integrity and limitations

The preview begins with the v75 local batch status, validating
the exact trusted torrent metadata, stage descriptor, private
batch directory and existing immutable spool descriptors.
For every incomplete spool, it re-opens and checks the actual
fixed-size fragment files. It does **not** create, delete,
overwrite, download or promote any peer data. The existing
advisory OS guard mechanism may create its small `.guard`
sidecar, even on an otherwise empty private batch root.

The request plan follows the deterministic v77 ordering of
missing fragments within each sparse slot. Every request is
accounted using its exact expected response body length;
a final 83-byte fragment only requires an 83-byte budget,
even if the configured ordinary request size is 16 KiB.

The result is a local **snapshot**, not an atomic reservation:
another cooperating process may update the stage after the
preview. v74 re-checks state before every actual request.

The estimate cannot guarantee that a remote peer has the
piece, responds to the handshake, stays unchoked or delivers
valid payload bytes. It also does not include network overhead:
TCP/IP headers, handshake, peer control and framing messages,
failed requests, or retries. It is NOT an ISP-level traffic cap.

A complete-but-uncommitted local spool is marked as
`offline_promotable`, not independently verified until
v76 promotion and the v66 whole-piece SHA256/SHA1 check.

## Acceptance

- Empty 64-KiB stage with 4-KiB peer responses and 8-KiB budget
  plans exactly two requests / one session, without spool creation.
- Out-of-order partial spool reception adjusts missing request
  count and excludes already saved fragments.
- Short 83-byte final piece fits exactly an 83-byte useful
  budget; 82 bytes produce zero planned requests.
- Fully persisted but unpromoted slot reports local offline
  promotion eligibility and no planned network payload.
- Multi-file global piece preview respects exact slot boundaries;
  invalid budgets and cancelled context fail.
- Real CLI process tests cover single- and multi-file layouts,
  with no peer approval or external network access.
- Release gates: repository race suite, tagged SDK offline tests,
  go vet, Windows cross-build, backup Git push and clean worktree.

No real SberDisk writes or external torrent peer requests.
