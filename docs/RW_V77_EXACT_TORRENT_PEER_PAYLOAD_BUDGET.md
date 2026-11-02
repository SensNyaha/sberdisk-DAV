# v77 — exact peer response-body budget for short torrent pieces

Date: 2026-11-02. Scope: correct the opt-in, single-IP-pinned
v74 batch request accounting without changing cloud write paths,
torrent discovery or production FUSE.

## Problem

The v74 coordinator previously calculated permissible request
count as `remainingBudget / configuredRequestBytes`. A final
BitTorrent v1 piece can be SHORTER than the 1–16-KiB configured
maximum. For example, an 83-byte final piece is legally requested
as a single 83-byte peer response. A budget of 83 bytes should
allow that exact request, but v74 incorrectly stopped when the
remaining budget was less than its 16-KiB request unit.

The old validation also imposed a 1-KiB minimum on useful payload
budget even though BEP3 allows a shorter final response.

## v77 behavior

- Explicit `MaxNetworkBytes` / `-peer-batch-bytes` useful-body
  budget is now **1..1,048,576 bytes**.
- A fixed peer request size remains configured separately and
  must be **1..16 KiB, a multiple of 1 KiB**.
- Under the existing batch OS guard, inspect the exact persisted
  local fragment coverage before each new peer session.
- Build a bounded prefix of at most 64 **missing** requests and
  sum each request's ACTUAL `Length`. The prefix only includes
  requests whose total expected bodies fit the remaining budget.
- The final fragment of a slot or torrent piece may be shorter
  than the configured peer request size.
- If the next missing response would exceed the remaining
  useful-byte budget, do NOT open a TCP connection.
- If the complete set of fragments is already durably recorded,
  re-promote the local sparse slot without TCP and without
  consuming network budget—even if the remaining budget is one
  byte and the normal request unit is 16 KiB.
- Count `Sessions` only for connections that actually received
  at least one peer response. No connection is needed for
  completed local-only promotion.
- Every received peer response remains subject to v71 exact
  piece-index/begin/length checks and v70 durable fragment
  assembly. Full-piece trusted SHA256 and BitTorrent SHA1
  checks still gate final readiness.

## Limits

The budget is **useful peer piece payload**, NOT exact transmitted
TCP bytes. BitTorrent handshakes, keepalives, frame headers,
TCP/IP framing, control messages, attempted connections and
failures can consume additional wire bytes. Do not interpret
`MaxNetworkBytes` as an ISP-level hard traffic quota.

This stage does not contact any public torrent peer or SberDisk
cloud. Tests use only ephemeral TCP connections to 127.0.0.1.
No automatic peer discovery, trackers, DHT, magnet links, cloud
uploads or writable production FUSE are introduced.

## Offline acceptance

- Last 83 bytes of a two-piece v1 torrent, with configured peer
  request size 16384 and budget exactly 83: one matching real
  loopback peer request, 83 received bytes, independently verified
  SHA256+SHA1 stage.
- Budget 1024 with the next missing response of 16384 bytes:
  no peer connection, no useful bytes claimed.
- Fully durable 16384-byte crash spool with network budget one
  byte: local re-promotion, stage verification, zero TCP sessions.
- Explicit cancelled context stops before network I/O.
- Previously supported v74 8-KiB bounded resume, v75 read-only
  status and v76 offline recovery regression remain passing.
- Full repository race suite, tagged offline SDK race integration,
  go vet, Windows cross-build, clean Git and backup push are
  required before accepting the release.
