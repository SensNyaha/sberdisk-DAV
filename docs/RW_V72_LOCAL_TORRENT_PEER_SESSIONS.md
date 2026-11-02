# v72 — bounded peer session over an externally supplied TCP connection

Date: 2026-11-02.

v72 adds limited session coordination on top of v69–v71. It does
NOT select a remote peer, call net.Dial, query trackers, access the
public BitTorrent network or contact SberDisk. The only socket
integration tests are ephemeral TCP listeners bound to 127.0.0.1.

## API

`RunTorrentV1SinglePeerSession` and
`RunTorrentV1MultiPeerSession` accept an **already established**
`net.Conn`, validated torrent metadata, a v56 sparse stage,
a v70 per-slot private subslot directory, and
`TorrentPeerSessionConfig`.

The configuration binds one piece index, one sparse slot,
fragment size (1024–16384 bytes in multiples of 1024),
local peer ID and a maximum of **64** sequential requests per call.
The connection remains caller-owned; this function never calls
`Dial` or discovers other peers.

## Session flow

1. Reconcile local subslot coverage under its OS guard and recheck
   immutable metadata against the trusted sparse-stage descriptor.
   Re-read the exact bytes of already committed fragments before
   deciding which requests are necessary. Missing fragments only
   enter the bounded request list. This is a snapshot, not a lease.
2. If no fragments are missing, explicitly re-promote the complete
   spool through the v66 double-hash stage writer; **no socket is
   required** in this recovery path.
3. Otherwise, on the existing connection: write canonical v1
   handshake and read a matching infohash handshake response.
4. Send the BEP3 interested message; require BOTH affirmative
   HAVE/bitfield availability for the exact piece and unchoke
   before sending any request. Reject bad bitfield lengths, nonzero
   spare padding bits, out-of-range HAVE indexes, unwanted messages
   and excessive control frames (maximum 32).
5. Send at most `MaxRequests` peer-wire requests sequentially.
   The existing v71 decoder requires exact piece index, begin and
   body length of every response before passing data to v70.
6. v70 durably stores each response and promotes complete slots
   through v66; trusted independent SHA256 and torrent v1 SHA1
   remain mandatory for completing a piece.
7. Return actual transferred bytes, count of successful requests,
   number of fragments remaining, spool completeness and stage
   readiness. The same durable spool can be resumed on a new
   connection after an interrupted session.

No progress is falsely claimed for requests whose response failed.
Reconnecting peers must create a new session on an authorized
connection and independently recheck local state. Duplicates and
conflicting bytes remain protected by the v70 create-only logic.

## Security and limitations

- No public swarm, tracker, DHT, magnet, peer discovery or automatic
  outbound TCP connection is implemented.
- Peer ID and matching infohash are NOT peer authentication. Remote
  bytes are untrusted until v66's independent trusted SHA256.
- The session requires explicit unchoke and positive availability.
  It does not implement full choke/unchoke lifecycle, pipelining,
  retransmission, encryption, extended messages, PEX or rate limits.
- Concurrent scheduling is not globally reserved; two independent
  processes could request the same missing fragment. v70 enforces
  idempotence and refuses conflicting writes.
- Maximum requests per session is 64. A larger spool is completed
  using multiple authorized sessions.
- The separate spool remains outside the v62 logical disk budget;
  operators must account for its temporary disk use.
- No real SberDisk cloud writes or live production FUSE changes.

## Test coverage

- Ephemeral local TCP 127.0.0.1 peer responds to full handshake,
  interested, bitfield, unchoke and exact sequential piece requests.
- A previously persisted fragment is not requested again.
- First bounded session transfers two of three missing fragments;
  second session resumes only one remaining fragment and publishes
  the independently verified stage. Fully completed spool can be
  re-promoted offline without a peer connection.
- Multi-file torrent piece crossing file boundaries completes over
  the same local TCP protocol.
- Unavailable bitfield, invalid padding bits, malformed session
  parameters, missing stage alignment and cancelled context fail
  closed without writing any received fragment.
- Full repository `go test -race -count=1 ./...`,
  offline tagged SDK race tests, `go vet ./...` and Windows
  cross-build are required release gates.
