# v82 — wire-aware offline torrent batch budget preview

Date: 2026-11-02. No new TCP dial, cloud SDK access, or FUSE
write authority is introduced by this release.

## Motivation

v78's offline `torrent-peer-batch-preview` calculated how many
useful piece bytes fit the configured `-peer-batch-bytes` budget.
v80 then introduced a separate hard userspace socket-RX cap and
v81 added minimum-wire preflight before a real pinned TCP dial.

v82 teaches the OFFLINE preview the same minimum-wire
admission check, so the operator can see why a very small RX
limit will prevent a download before approving any network
connection.

## CLI

The existing single- and multi-file preview modes accept
`-peer-wire-rx-limit` (default 2 MiB; explicit range 1 B–16 MiB).

```bash
sberdisk-chunkmerge -mode torrent-peer-batch-preview \
  -torrent-file /private/torrents/example.torrent \
  -torrent-piece-index 0 \
  -stage-dir /private/stages/piece0 \
  -peer-batch-root /private/batch0 \
  -peer-request-bytes 4096 \
  -peer-batch-bytes 8192 \
  -peer-wire-rx-limit 8297
```

`torrent-multi-peer-batch-preview` does the same for
multi-file BEP3 torrents. No `-approve-peer-network`, peer
IP, provider cookie or cloud-write flag is required.

The output retains all prior v78 fields and adds:

- `wire_rx_budget`: configured userspace received-byte limit
- `min_wire_rx_bytes`: minimum required incoming peer bytes for
  the currently planned requests
- `unused_wire_rx_at_minimum`: remaining budget after that
  minimum-cost model

These values are returned by the new
`PreviewTorrentV1SingleBudgetWithWireLimit` and
`PreviewTorrentV1MultiBudgetWithWireLimit` Go APIs.

Existing v78 Go APIs are preserved and keep planning using
only the useful payload budget for backward compatibility.

## Budget model

The preview follows the v74/v77 deterministic missing-fragment
order, up to 64 fragment requests per peer TCP session and
32 sessions per batch. For each proposed new session it
accounts for:

- 68 bytes for the peer's v1 handshake response
- 5 bytes for mandatory UNCHOKE
- the minimum of a 9-byte HAVE response or a bitfield
  of 5+ceil(pieceCount/8) bytes
- 13 bytes of framing for every complete PIECE response
- the exact useful size of each missing PIECE fragment

A request is proposed only if BOTH the remaining useful
payload budget and minimum required wire bytes can accommodate
it. Fully received spools that can be promoted offline are
still reported without network payload or wire cost.

## What it does NOT guarantee

The model is an optimistic **lower bound**, not a prediction
of exact actual TCP usage or an internet-provider traffic
quota. A peer may send additional keepalives, control frames
or unsolicited messages; the v80 hard socket RX cap remains
the actual enforcement mechanism. TCP/IP headers,
retransmissions, SYN/ACK and ISP accounting are not included.

The snapshot does not reserve a peer, verify its identity,
inspect public trackers, mutate cloud objects or authorize
write access to production FUSE.

## Tests

- 4096-byte useful response with 4187-byte wire cap plans
  zero requests; 4188-byte wire cap plans exactly one.
- 8297-byte wire cap admits exactly two 4096-byte responses
  in one session, within the 8192-byte useful limit.
- Final 83-byte piece requires a minimum of 175 wire bytes;
  a cap of 174 schedules zero requests.
- Multi-file v1 pieces, invalid zero/negative/oversized
  wire budgets, and out-of-range inputs are rejected.
- Real CLI subprocess tests verify default cap, minimum wire
  estimates, and the two adjacent 4187/4188 boundary cases.
- Release acceptance: full Go race tests, tagged offline
  SDK race tests, go vet, Windows cross-build, clean Git,
  and a matching local backup branch.

No real SberDisk requests or public peer traffic during v82.
