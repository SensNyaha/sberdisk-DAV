# v84 — offline preview of all three peer traffic budgets

Date: 2026-11-02.

## Purpose

v77 limits useful BitTorrent piece payload per explicitly authorized
single-IP peer batch. v80/81 bound incoming userspace socket RX and
reject sessions that cannot fit even a minimum complete response.
v83 adds an independent outbound userspace socket TX cap.

v84 exposes all **three** admission checks in the read-only
`torrent-peer-batch-preview` and
`torrent-multi-peer-batch-preview` CLI commands, so operators
can assess the minimum network exchange before permitting TCP.

## CLI

```bash
sberdisk-chunkmerge \
  -mode torrent-peer-batch-preview \
  -torrent-file /private/torrents/example.torrent \
  -torrent-piece-index 0 \
  -stage-dir /private/stages/piece0 \
  -peer-batch-root /private/peer-batch \
  -peer-request-bytes 4096 -peer-batch-bytes 8192 \
  -peer-wire-rx-limit 8297 -peer-wire-tx-limit 107
```

The output now includes `wire_tx_budget`,
`min_wire_tx_bytes` and `unused_wire_tx_at_minimum` in
addition to the existing RX and useful-payload fields.

The new Go APIs are
`PreviewTorrentV1SingleBudgetWithWireLimits` and
`PreviewTorrentV1MultiBudgetWithWireLimits`.
The historical v78 useful-only and v82 RX-only APIs are
retained and remain compatible.

## Preflight rules

- A fully missing piece request requires exactly its
  response-body size against the v77 useful-payload budget.
- The minimum incoming bytes are 68 handshake + 5 UNCHOKE +
  min(9 HAVE, 5+ceil(pieceCount/8) BITFIELD) + 13 per PIECE
  frame + the exact requested body bytes.
- The minimum outgoing bytes are **68 handshake + 5 interested
  + 17 per peer REQUEST**. Each new TCP session requires a
  fresh 73-byte outgoing control overhead.
- The scheduler considers a request only when it fits the
  remaining useful, RX and TX budgets simultaneously.
- All three budgets are cumulative across a bounded maximum
  of 32 sessions per batch, with at most 64 requests each.
- Existing, complete peer spools can be promoted locally
  without consuming any peer network budget.
- The planner never opens a connection, contacts SberDisk,
  creates fragment data or approves real cloud writes.
  Only the existing advisory guard sidecars may be created.

## Tests

- A 4096-byte response needs at least 90 outgoing bytes.
  At TX=89, zero requests; at TX=90, one request.
- A second request on the same TCP connection needs 17 more
  bytes: TX=106 admits one; TX=107 admits two.
- Two independent single-request sessions require 180 TX
  bytes, including both handshakes and interested messages.
- A short 83-byte final piece still costs 90 outgoing bytes
  and 175 minimum incoming bytes.
- Invalid zero, negative, or over-maximum TX budgets fail
  closed in new wire-aware preview APIs and CLI.
- Go and real CLI subprocess race tests cover single- and
  multi-file metadata, required budgets, and the absence
  of any spool creation.

## Limitations

This is a **minimum protocol cost**, not actual network
usage. Extra peer control messages, retransmissions, IP/TCP
headers, SYN packets, connection failures, and ISP billing
overhead are excluded. v80 and v83 enforce actual userspace
socket RX/TX ceilings in the network-capable runtime.

Peer ID is not authentication. No public peer, tracker,
DHT, real SberDisk cloud endpoint or production FUSE RW was
contacted during v84 development.

Release gates: complete `go test -race -count=1 ./...`,
tagged SDK offline race tests, `go vet`, Windows cross-build,
and clean matching main/backup Git commits.
