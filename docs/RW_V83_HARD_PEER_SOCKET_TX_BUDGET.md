# v83 — hard userspace TCP write-byte budget for authorized torrent peers

Date: 2026-11-02.

v83 complements v80's inbound `net.Conn.Read` cap with an
independent outbound `net.Conn.Write` cap. A user with a
constrained network can bound BOTH directions of userspace
BitTorrent peer traffic. There is still no DHT, tracker,
public peer discovery, real SberDisk API call, or production
writable FUSE.

## Network CLI flags

All four network-capable peer modes now require a positive
`-peer-wire-tx-limit` (default: **2,097,152 bytes**,
allowed: **1–16,777,216 bytes**).

Use it together with `-peer-wire-rx-limit`, `-peer-batch-bytes`,
the exact peer IP pin and `-approve-peer-network`.

```bash
sberdisk-chunkmerge -mode torrent-peer-batch \
  -torrent-file /private/torrents/example.torrent \
  -torrent-piece-index 0 \
  -stage-dir /private/stages/piece0 \
  -peer-batch-root /private/peer-batch \
  -peer-request-bytes 4096 -peer-batch-bytes 8192 \
  -peer-wire-rx-limit 10000 \
  -peer-wire-tx-limit 180 \
  -peer-address 192.0.2.10:6881 \
  -peer-allow-ip 192.0.2.10 -approve-peer-network
```

The TEST-NET IP is illustrative, not a discovered or verified
torrent peer. No live public peer was contacted in tests.

## Enforcement

- The private socket wrapper counts incoming RX and outgoing
  TX bytes separately using atomic int64 counters.
- Before each `Write`, if the **entire** supplied frame would
  exceed the remaining positive TX allowance, return
  `ErrTorrentWireWriteLimit` with zero bytes written.
  A rejected handshake/request is never partially written by
  the budget wrapper. Ordinary underlying TCP short writes
  remain accounted for normally.
- `TorrentPeerSessionConfig.MaxWireWriteBytes` controls one
  caller-supplied or explicitly dialed peer session. The
  `TorrentPinnedBatchConfig.MaxWireWrittenBytes` limit is
  **cumulative across all connections in one batch invocation**.
- Before a new connection, the batch coordinator rejects
  prospective requests unless their minimum outbound bytes
  fit the remaining budget:
  68-byte handshake + 5-byte interested + 17 bytes per request.
- Inbound v80 / v81 and useful-payload v77 budgets remain
  independent. A batch must satisfy ALL active budgets.
- An already completed local spool can be promoted without
  TCP and without consuming any TX allowance.
- Existing Go APIs treat zero TX allowance as unspecified
  for compatibility, while CLI network modes always enforce
  a positive default. Negative/over-maximum values fail closed.
- The v79 `wire_tx_bytes` output continues to report actual
  transmitted socket payload, including failed sessions.

## Limits and threat model

These caps only cover userspace `net.Conn.Read` and
`net.Conn.Write` traffic. They do not include kernel TCP/IP
headers, retransmissions, TCP setup, intermediate proxies,
ISP billing overhead, or traffic from unrelated programs.

The explicit peer-IP pin and opt-in approval remain necessary
before even attempting a network connection. This does NOT
authorize SberDisk cloud writes.

A valid-looking BitTorrent handshake is not peer
authentication. Peer bytes remain untrusted until successful
SHA1 plus independently supplied SHA256 verification.

## Offline release tests

- A 67-byte TX cap refuses an entire 68-byte handshake
  with **no prefix transmitted**, verified using `net.Pipe`.
- At 68 bytes, handshake succeeds but the subsequent 5-byte
  interested frame is refused, preserving exact TX counters.
- A four-slot batch with a 180-byte TX cap completes two
  one-request sessions (90 bytes outbound per connection)
  and does not start another.
- An 89-byte TX budget cannot accommodate even one
  handshake/interested/request and blocks the dial entirely.
- Bad API and CLI limits fail closed, while fully saved
  offline spools promote with zero TX.
- Real CLI subprocess tests assert mandatory positive flags
  and no network connection when the TX budget is too small.
- Release gates include `go test -race -count=1 ./...`,
  tagged SDK offline race tests, `go vet ./...`, Windows
  cross-build and a clean, matching Git backup branch.

No live SberDisk or external torrent calls were performed.
