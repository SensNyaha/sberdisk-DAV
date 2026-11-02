# v80 — hard userspace TCP read budget for authorized torrent peers

Date: 2026-11-02.

## Scope

v79 measures received and sent socket bytes but v77's budget
only limits accepted **useful piece payload**. v80 separately
limits the TOTAL bytes read through each authorized torrent
peer `net.Conn`: handshake, bitfield/have, unchoke, framing,
piece body and even malformed protocol frames.

There is still no tracker, DHT, torrent peer discovery, SberDisk
cloud upload or production writable FUSE. Tests use only
`127.0.0.1` and Go `net.Pipe`.

## CLI

All network-capable torrent commands now have an independent
`-peer-wire-rx-limit` flag, including `torrent-peer-run`,
`torrent-multi-peer-run`, `torrent-peer-batch`, and
`torrent-multi-peer-batch`. The default is **2,097,152 bytes**
(2 MiB). The explicit allowed range is **1–16,777,216 bytes**
(1 B–16 MiB); zero and negative values are refused.

Example (all other v74 flags remain required):

```bash
sberdisk-chunkmerge \
  -mode torrent-peer-batch \
  -torrent-file /private/torrents/example.torrent \
  -torrent-piece-index 0 \
  -stage-dir /private/stages/piece0 \
  -peer-batch-root /private/peer-batch \
  -peer-request-bytes 4096 \
  -peer-batch-bytes 8192 \
  -peer-wire-rx-limit 10000 \
  -peer-address 192.0.2.10:6881 \
  -peer-allow-ip 192.0.2.10 \
  -approve-peer-network
```

The IP is a documentation-only TEST-NET example, NOT a
verified torrent peer.

**Two budgets exist independently:**
- `-peer-batch-bytes` limits useful, accepted piece response
  payload bytes (v77): 1–1,048,576 bytes.
- `-peer-wire-rx-limit` limits total userspace bytes read from
  torrent TCP sockets (v80): 1–16,777,216 bytes.

The second budget is shared across *all* sockets within a single
v74 batch run. Its remaining allowance is passed into each
newly authorized v73 session; it is never reset for a new
connection. The `torrent-peer-run` command applies the limit
to its single TCP session.

## Enforcement

- `torrentTrafficConn.Read` reduces the requested read buffer
  to the exact number of bytes remaining in the positive budget.
  When the allowance reaches zero, it returns the distinct
  `ErrTorrentWireReadLimit`, without reading another byte.
- v79's `WireReceivedBytes` and `WireWrittenBytes` still report
  observed bytes on success and on failure.
- Already durably received fragments remain in their v70 spool,
  including when an ongoing peer session runs out of RX budget.
  Invalid or incomplete received fragment frames are not committed.
- Batch sums RX byte counts across connections. Once there are
  fewer than 68 available bytes for a new v1 handshake, the batch
  stops *without opening another TCP connection*.
- Already completed spools are eligible for **offline
  re-promotion**, even if the RX allowance has been exhausted.
- Legacy Go API callers may pass zero to disable this new
  userspace RX budget for backward compatibility; network CLI
  modes do NOT allow disabling it with zero.
- This does not add a hard transmit-byte budget; TX is measured
  by v79 and currently remains limited indirectly by the
  preexisting bounded request count, timeouts, and session scope.

## Limitations

These are **socket userspace Read bytes**, not total traffic
billed by an ISP. TCP/IP headers, retransmissions, SYN/ACK,
link overhead and some failed connect attempts are outside
the byte counter. A peer can close/reset a socket without
delivering valid data and still cause externally billed
network traffic.

A tiny RX limit can end in the middle of a handshake or frame:
the adapter returns a clear error and stores no unverified
fragment. Unlike the useful payload budget, a partially
consumed control frame may not allow graceful completion.
For live connections, operators should leave realistic
headroom beyond the useful-body payload, or retry a subsequent
authorized batch with a fresh RX allowance.

No cloud-write authority is conveyed by `-approve-peer-network`.

## Offline acceptance

- The v1 68-byte handshake with a 67-byte RX cap stops
  after exactly 67 bytes, with zero accepted peer payload.
- A cap covering exactly one successful response plus handshake
  and controls preserves that first 4096-byte fragment, then
  refuses a second response before reading an extra byte.
- A four-slot batch with cumulative RX budget for exactly two
  one-fragment sessions downloads two slots, reports the
  remaining two and never starts another connection.
- A 67-byte total batch RX cap opens no socket, since it cannot
  receive even the mandatory 68-byte handshake.
- Negative and over-maximum Go API limits are rejected.
  All four network CLI modes reject zero, negative and
  over-maximum values before constructing a peer connection.
- Existing v72–v79 local TCP and CLI regressions, complete
  `go test -race -count=1 ./...`, tagged SDK offline race suite,
  `go vet ./...`, Windows cross-build and Git backup are
  mandatory release gates.

No real SberDisk or public torrent traffic during v80 development.
