# v79 — actual peer connection read/write byte accounting

Date: 2026-11-02.
This stage instruments v72–v74 peer sessions. No public torrent
peers, tracker/DHT discovery, SberDisk cloud requests, production
writable FUSE, or changes to real provider authentication.

## Why

The v77 `NetworkBytes` counter is useful BitTorrent piece-response
payload, not the number of bytes received or sent on a TCP socket.
A peer handshake, interested/unchoke/bitfield/have control messages,
request frames, piece response headers and protocol errors also
consume bytes. Even with a bounded useful payload budget, a
real connection can transfer more than this number of bytes.

## Implementation

The private `torrentTrafficConn` wraps an already authorized
`net.Conn`, counting each successful `Read` and `Write` byte
using atomic int64 counters. The protocol message code is unchanged.

`TorrentPeerSessionResult` now includes:
- `ReceivedBytes`: saved and accepted useful piece payload.
- `WireReceivedBytes`: total socket bytes returned by `Read`
  during the session, including control and protocol framing.
- `WireWrittenBytes`: total socket bytes accepted by `Write`
  during the session, including the local handshake and requests.

`TorrentPinnedBatchProgress` aggregates those three counters
across authorized one-shot connections. A broken connection
still returns the bytes already read/written before failure.
Successful fragments received before that error remain durable
in the v70 spool, and the batch report includes their already
accepted useful bytes instead of silently discarding them.

The existing `torrent-peer-run`, `torrent-multi-peer-run`,
`torrent-peer-batch` and `torrent-multi-peer-batch` CLI
modes display `wire_rx_bytes` and `wire_tx_bytes` alongside
their useful payload counts. No new network-capable CLI modes.

## Exact test example

For one 16,384-byte piece transferred as four 4,096-byte
responses over one `net.Pipe` connection:

- Useful saved piece payload: 16,384 bytes.
- Incoming socket data: **16,515 bytes** (68-byte handshake,
  11 bytes of bitfield+unchoke, and four 4,109-byte piece frames).
- Outgoing socket data: **141 bytes** (68-byte handshake,
  5-byte interested, four 17-byte requests).

These counts are deterministic for the test peer. A different
peer will send a different number of control frames, so this
example is NOT a fixed protocol overhead formula.

For four independent connections serving one 4,096-byte
response each, the test confirms 16,752 received socket bytes
and 360 written socket bytes.

An intentionally rejected foreign-infohash handshake still
reports 68 incoming and 68 outgoing socket bytes with zero
accepted useful payload. A peer that drops after one valid
fragment leaves the saved fragment intact and reports the
partial useful and socket bytes despite returning an error.
Fully local v76-style promotion records **zero** socket bytes.

## Limits

These counters measure userspace `net.Conn.Read` and
`net.Conn.Write` bytes only, NOT total Ethernet frames,
IP/TCP header overhead, retransmissions, TLS/transport wrapper
bytes outside the supplied connection, or ISP-billed usage.

They are observability metrics, NOT a strict network-level
traffic quota. The v77 useful-payload byte budget still
applies to successfully accepted piece bodies; it does not
limit all peer control messages or external traffic.

No peer ID is treated as authentication, and no SHA256/SHA1
validation path changes. All network tests use localhost
or Go `net.Pipe`, never a public torrent peer.

## Acceptance

- Exact wire read/write accounting for a successful handshake,
  request batch and verified local sparse stage.
- Foreign-infohash rejection still records handshake traffic.
- Four one-shot sessions aggregate all framing overhead.
- Offline completed spool promotion reports zero socket bytes.
- Interrupted session reports accepted useful bytes, wire bytes
  and persists the partial spool without claiming readiness.
- Existing single/multi-file CLI scenarios assert exact
  `wire_rx_bytes` / `wire_tx_bytes` output.
- Full `go test -race -count=1 ./...`, tagged offline SDK
  tests, `go vet ./...`, Windows cross-build and backup Git
  verification are required for release.
