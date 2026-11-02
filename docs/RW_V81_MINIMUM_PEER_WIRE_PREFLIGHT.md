# v81 — minimum peer-wire read preflight before opening TCP

Date: 2026-11-02.

v80 enforces a hard userspace received-byte limit on every
authorized peer TCP connection, including peer protocol overhead.
However, with a very small remaining cap, an authorized batch
could still initiate an otherwise futile peer connection before
exhausting its budget halfway through a mandatory handshake or
piece frame. v81 avoids those connections when the **minimum
possible complete response** cannot fit.

## Scope and algorithm

This is a local, deterministic admission check inside the existing
v74/v77 whole-piece, one-IP-pinned batch scheduler. No new
network-enabled commands and no cloud permissions.

For one prospective v72 session, the minimum incoming protocol
byte cost is:

- 68 bytes: canonical BitTorrent v1 handshake response
- 5 bytes: one mandatory UNCHOKE message
- minimum of 9 bytes (HAVE) or 5+ceil(pieceCount/8) bytes
  (BITFIELD) to positively establish the requested piece
- 13 bytes per PIECE response: length prefix, ID, piece index
  and begin offset
- the exact expected length of each piece-response body

v81 computes the minimum control allowance once for the
piece's exact torrent metadata, then counts a bounded prefix
of missing response frames while checking **both** the v77
useful-payload budget and the v80 remaining batch wire-RX
allowance. It still requests at most 64 fragments per v72
session, at most 32 network sessions per batch, and never
exceeds the existing useful-body or hard RX limits.

If even the first response frame cannot be received completely,
no network connection is opened. If the local spool already has
all fragments, it can still be promoted offline with zero RX
budget consumption.

## Exact local tests

For a one-piece v1 torrent with a 4,096-byte requested response,
the minimum incoming exchange is:
68 + 5 + 6 + 13 + 4096 = **4,188 bytes**.

- With a configured wire-RX limit of 4,187 bytes, the
  scheduler does **not dial** a peer.
- With 4,188 bytes, one complete local TCP exchange succeeds,
  receives 4,096 useful bytes, commits the sparse slot and
  stops before opening another connection.

For the short 83-byte final piece of a two-piece torrent:
68 + 5 + 6 + 13 + 83 = **175 bytes**.

- At 174 bytes, no TCP session starts.
- At 175 bytes, the peer transfers exactly the 83-byte piece,
  which is independently validated by v66 SHA256 + torrent
  SHA1 before full-stage readiness.

## Critical limitations

This calculation is a **minimum**, not a predicted actual
wire cost or guarantee of completed download. The peer may
send additional keepalives, bitfields, HAVE frames, or control
messages; a malformed or unresponsive peer may fail. The v80
socket-level limiter is still the definitive cap and can
reject further reads even after a successful preflight.

These limits count userspace socket data, NOT ISP-billed
TCP/IP overhead, SYN/ACK, retransmissions, or external proxy
protocol traffic. They cannot guarantee an exact total amount
charged by an internet provider.

No public peers, tracker/DHT, magnet handling, real SberDisk
cloud operations or production writable FUSE were used.
Release gates include the full race suite, tagged SDK offline
race integration, go vet, Windows cross-build, and a
matching clean backup Git branch.
