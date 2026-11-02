# v86 — minimum complete peer exchange preflight for direct TCP sessions

Date: 2026-11-02. This stage extends v81's minimum-wire
admission check from bounded whole-piece batches to directly
authorized `torrent-peer-run` / `torrent-multi-peer-run`.

## Behavior

- Validate explicitly approved, exact literal IP:port and
  existing private trusted v70 sparse fragment spool.
- Under a local spool guard, inspect missing requests before
  attempting to open a TCP connection. If all fragments are
  already saved, promote locally without network I/O.
- For the first missing peer request, compute the minimum RX:
  a 68-byte BitTorrent handshake, 5-byte UNCHOKE,
  min(9-byte HAVE, 5+ceil(piece-count/8) BITFIELD),
  13 bytes of PIECE frame overhead and exactly the requested
  payload length.
- The minimum TX is a 68-byte local handshake, 5-byte
  INTERESTED and 17-byte REQUEST: **90 bytes**.
- If configured positive RX or TX allowance is smaller than
  the minimum complete exchange, return
  `ErrTorrentPeerWirePreflight` **before dialing**. A
  rejected request does not create or overwrite a spool
  fragment and does not contact the peer.
- The exact configured input and output limits continue to
  be enforced by v80 and v83 on every `net.Conn.Read` and
  `net.Conn.Write`; the preflight is a lower bound, NOT
  a prediction that all peer control messages will fit.
- Existing Go API zero-as-unspecified behavior is retained;
  the network-capable CLI always has positive default RX
  and TX caps. No changes to cloud-write authorization.

## Acceptance

- For a 4096-byte response in a one-piece torrent:
  minimum RX = 68+5+6+13+4096 = **4188 bytes**,
  minimum TX = **90 bytes**.
- At RX=4187 or TX=89, the direct adapter refuses without
  opening a loopback socket. An RX budget of 67 is likewise
  rejected without sending a handshake.
- At RX=4188 and TX=90, a pinned localhost peer completes
  a valid 4096-byte exchange, and socket counters report
  exactly those totals.
- The multi-file v1 adapter also checks minimum RX/TX
  before opening a TCP connection, even when the configured
  endpoint has no listening server.
- Existing v73 authorized peer, approval, crash and
  v74 batch regressions remain passing.

## Limits

This is a **minimum** userspace socket cost. An uncooperative
peer can send additional control bytes, keepalives or refuse
to provide the data. The hard socket RX/TX budgets still apply.
TCP/IP headers, connection attempts, retransmissions, tunnel
overhead and ISP accounting are outside these socket counters.
Peer IDs are not authentication. Complete stage readiness
still requires the independently trusted SHA256 and torrent
v1 piece SHA1 checks.

No tracker, DHT, public peer, SberDisk cloud API call or
production writable FUSE interaction was performed.

Release gates: full Go race suite, tagged offline SDK race
integration, go vet, Windows cross-build and matching clean
main/backup Git refs.
