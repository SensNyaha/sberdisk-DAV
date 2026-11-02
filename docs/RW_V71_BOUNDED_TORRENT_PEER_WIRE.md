# v71 — bounded BitTorrent v1 peer-wire adapter with isolated net.Pipe E2E tests

Date: 2026-11-02.
Scope: minimal v1 peer-wire handshake, outgoing BEP3 request and
incoming piece response verification for an ALREADY AUTHORIZED
`net.Conn`. Only local Go `net.Pipe` tests; no outbound TCP dial,
tracker, magnet, peer discovery or SberDisk cloud request.

## Architecture

The offline stages now have a complete internal data path:

v68 missing-slot plan -> v69 bounded peer-wire requests ->
v71 validate a matching piece response over an existing net.Conn ->
v70 durable partial-fragment spool -> v66 independently verified
SHA256+BitTorrent v1 SHA1 sparse slot -> v67 optional local receipt.

This version intentionally DOES NOT establish an external TCP connection,
join a swarm, maintain a peer set, or implement a full BitTorrent
download coordinator. The API is a building block for a future
explicitly authorized peer transport.

## Public Go operations

- `WriteTorrentV1PeerHandshake(ctx,conn,infohash,peerID)`:
  send exactly 68 bytes of canonical v1 handshake on an existing
  connection, with reserved capability bits set to zero.
- `ReadTorrentV1PeerHandshake(ctx,conn,infohash)`:
  verify protocol name, wire length and exact 20-byte infohash,
  return 20-byte peer ID. Peer ID is **not authenticated**.
- `WriteTorrentV1PeerRequest(ctx,conn,request)`:
  send the v69 encoded 17-byte BEP3 request on an existing connection.
- `ReadTorrentV1PeerPieceResponse(ctx,conn,expectedRequest)`:
  read one bounded matching ID 7 piece frame. Allows bounded
  keepalives, unchoke, have and bitfield messages before the piece.
  Refuses choke, unsolicited request, extensions or unexpected IDs.
- `ReceiveTorrentV1SinglePeerPiece` /
  `ReceiveTorrentV1MultiPeerPiece`:
  verify requested piece index, wire frame index, exact piece-relative
  begin and body length, then pass the payload to the existing
  v70 durable fragment assembler. No cloud SDK constructed.

## Input limits and safety

A frame starts with a 4-byte big-endian unsigned length. v71 refuses
any non-keepalive frame longer than **16 KiB + 9 bytes** before
allocating a payload buffer; the decoder consumes at most 16
control/keepalive frames prior to a matching piece response.

No unrequested piece body is accepted. The response must contain
the exact expected 32-bit piece index, piece-relative beginning
and expected data length. Only matching data can reach the local
subslot writer, which still requires both independently trusted
SHA256 and v1 torrent SHA1 before a fully assembled final piece
becomes verified.

Reads and writes use bounded 250 ms per-I/O deadlines and a 30 s
overall per-operation cap (with earlier context deadlines honored);
context cancellation returns an error rather than waiting forever
on an idle peer. This adapter does not use background goroutines
outside the isolated tests and does not autonomously open sockets.

Remote peer metadata and payload bytes are always untrusted.
The handshake infohash equality does NOT authenticate the remote
peer and SHA1 alone is not collision resistant. The separate
trusted SHA256 validation of v56/v66 is not weakened.

## Tests

- End-to-end `net.Pipe` loopback for one single-file piece:
  handshake, four outbound request frames, bounded control message,
  four matching peer replies, stage promotion and independent
  SHA256/SHA1 verification.
- Same loopback for a multi-file piece that spans file boundaries.
- Wrong piece index and offset, malicious oversized length prefix,
  unsolicited requests and choke frames rejected before touching
  local fragment spool.
- Foreign infohash handshake rejected; canceled reads return error.
- Full repository race suite, tagged SDK offline tests, go vet and
  Windows cross-compilation as final acceptance gates.

There is no new CLI mode in v71: exposing live peer connection
management without a complete authorization and scheduling layer
would be premature. All new functions are Go APIs tested against
local in-memory `net.Conn` endpoints.

**No real SberDisk requests, uploads, or production FUSE RW changes.**
