# v87 — graceful complete-response budgeting for direct torrent peers

Date: 2026-11-02.

## Problem and change

v86 prevented a direct single/multi-file BitTorrent peer dial if
the first full PIECE response could not fit minimum userspace RX
and TX budgets. However, a direct session with `MaxRequests=4`
could start if only *one* response fitted, then fail attempting
the second request as v80/v83 hard socket caps became exhausted.

v87 selects a **bounded ordered prefix of complete responses**
which fits BOTH remaining socket budgets before opening the
authorized TCP connection. It reduces the number of requests
passed into the existing v72 one-peer session accordingly.

- Incoming minimum: v1 peer handshake (68 bytes), shortest
  availability proof (BITFIELD or HAVE), UNCHOKE (5 bytes), and
  for each complete response, 13 bytes framing plus exact
  expected payload length.
- Outgoing minimum: client handshake (68 bytes), INTERESTED
  (5 bytes) and 17 bytes per REQUEST.
- The prefix contains at most the caller's original request
  count (1–64) and never exceeds existing 1-MiB/request
  accounting bounds.
- If zero complete responses fit, v86's
  `ErrTorrentPeerWirePreflight` still prevents a TCP dial.
- If only one or two responses fit, the session completes
  successfully after saving those fragments. It reports
  exact traffic, remaining fragments and partial stage
  readiness; the piece is *not* marked ready until all
  fragments are present and independently SHA256+SHA1 checked.
- Previously saved fragments are omitted from the request
  plan. Subsequent authorized runs can resume from the spool.
- Already fully saved spools still promote offline with no
  peer connection.

## Tests

- Direct single-file session originally requesting four
  4-KiB responses, RX=4188 B: admit one full request.
- TX=90 B: likewise admit one request.
- RX=8297 B / TX=107 B: admit exactly two requests.
- Mixed budgets where only RX or TX permits one: admit one.
- Assert peer TCP socket RX/TX counts, accepted useful bytes,
  missing-fragment count and private spool contents.
- Multi-file v1 piece crossing file boundaries accepts one
  complete fragment with RX=4188, TX=90.
- CLI real-executable localhost test covers both
  `torrent-peer-run` and `torrent-multi-peer-run`, with
  `-peer-request-limit 4` and a budget for one full response.
  It exits successfully and prints `requests=1`,
  `remaining=3`, `bytes=4096` and actual socket bytes.
- v86 rejected-before-dial behavior and earlier peer
  regressions remain passing.

## Security and limitations

This is still an **optimistic minimum** based on the smallest
valid peer protocol control exchange. Extra control messages
may consume additional RX; the actual socket caps v80/v83
still enforce hard userspace limits. No ISP-billed traffic
guarantee is implied. Peer IDs are not authentication.

Only pre-authorized, exactly pinned peer IPs are supported.
No public peer discovery, DHT, tracker, real SberDisk cloud
write, or production writable FUSE operation is introduced.

Release acceptance requires full Go race regression, tagged
SDK offline race suite, go vet, Windows cross-build and clean
matching main/backup Git branches.
