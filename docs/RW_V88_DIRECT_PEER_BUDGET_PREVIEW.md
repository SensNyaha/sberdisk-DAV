# v88 — offline direct peer session traffic preview

Date: 2026-11-02.

## Purpose

v87 made explicitly pinned direct BitTorrent v1 sessions request
only a bounded prefix of complete peer fragments admitted by BOTH
userspace TCP RX and TX budgets. v88 exposes that exact lower-bound
plan **before** any peer connection is approved.

## CLI

For single-file metadata:

```bash
sberdisk-chunkmerge -mode torrent-peer-preview \
  -torrent-file /private/torrents/example.torrent \
  -torrent-piece-index 0 -stage-dir /private/stages/piece0 \
  -subslot-dir /private/peer-spool -block-index 0 \
  -peer-request-bytes 4096 -peer-request-limit 4 \
  -peer-wire-rx-limit 4188 -peer-wire-tx-limit 90
```

For multi-file metadata use `torrent-multi-peer-preview`.
Neither mode needs a peer address, peer-network approval or
SberDisk cloud-write approval.

CLI fields:
- `pending`: saved-stage fragments still absent in the spool
- `planned_requests`: complete responses admitted by BOTH
  current hard socket budgets, at most the request limit
- `planned_bytes`: useful payload in the admitted requests
- `remaining`: missing fragments after these proposed requests
- `min_wire_rx_bytes`, `min_wire_tx_bytes`: lower-bound full
  socket protocol exchange for the admitted request prefix
- `unused_rx_at_minimum`, `unused_tx_at_minimum`:
  allowance that would remain if the peer used only the
  minimally necessary protocol exchange
- `offline_promotable`: all spool fragments are already
  available, potentially permitting local re-promotion

The Go API has `PreviewTorrentV1SingleDirect` and
`PreviewTorrentV1MultiDirect`, which validate exact trusted
torrent metadata, stage, index, fragment size and private
spool contents before returning a plan.

No network dial, cloud access, fragment creation or automatic
promotion occurs. The existing advisory OS spool guard may
create a small `.guard` sidecar.

## Acceptance

- Four pending 4096-byte fragments with RX=4187/TX=90
  admit zero requests. RX=4188/TX=89 also admits zero.
- RX=4188/TX=90 admits one complete fragment, 4096 useful
  bytes, minimum RX=4188, minimum TX=90 and 3 remaining.
- RX=8297/TX=107 admits two complete fragments, 8192 useful
  bytes and two remaining.
- TX=90 with adequate RX admits only one request; a completed
  spool has zero network cost and is flagged offline.
- Already saved out-of-order fragments are never scheduled.
- Multi-file metadata receives the same independent RX/TX
  admission checks; zero, negative and excessive budgets
  are refused.
- Real CLI subprocess tests verify both modes, zero/one
  admitted request boundaries, and absence of writes to
  fragment spools.
- Release gates: full Go race tests, tagged offline SDK race
  integration, go vet, Windows cross-build and matching
  local main/backup Git refs.

## Limits

This is a minimum userspace socket estimate, NOT exact network
consumption, peer availability or ISP-billed usage. Extra
control frames, retransmissions, TCP/IP headers and connection
attempts are excluded. Hard limits remain enforced by
v80/v83 during actual network sessions. The peer IP must
still be exactly pinned and the operator must opt into a
real network call separately.

Peer IDs are not authenticated; complete stage trust still
depends on independent SHA256 and torrent SHA1 verification.

No public peers, trackers, DHT, real SberDisk cloud requests
or production writable FUSE operations were used.
