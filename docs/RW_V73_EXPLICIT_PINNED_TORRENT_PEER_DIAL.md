# v73 — explicitly authorized, IP-pinned one-shot torrent peer TCP dial

Date: 2026-11-02. This release adds a strictly opt-in TCP dial
adapter to the existing v72 peer session. Every development/test
network connection was bound to **127.0.0.1**. No public peer,
tracker, DHT, magnet URI, SberDisk cloud traffic or production RW
FUSE call was used.

## Overview

v72 used only an externally supplied `net.Conn`. v73 permits
connecting to exactly **one** IP-pinned peer per explicitly
authorized run. There is no peer discovery, automatic retry loop,
background polling or implicit provider upload.

`DialAuthorizedTorrentPeer` refuses a connection unless its
caller supplies:

- `approve=true`;
- a literal IP:port endpoint, including a positive port;
- an exact `allowedIP` matching the destination IP (not a CIDR);
- no DNS hostname, mapped IPv6, zone scope, unspecified address,
  multicast, link-local or broadcast destination.

This is not a security sandbox or remote identity verification.
An authorized remote peer can send malicious bytes; v71 still
requires exact protocol response framing, and v66 still requires
independently trusted SHA256 and torrent SHA1 for a completed piece.

## CLI

Prerequisites: strict v64/v65 v1 metadata, an independently trusted
v56 private sparse stage, and an initialized v70 private fragment
spool corresponding to the requested piece and slot.

Single-file:

```bash
sberdisk-chunkmerge \
  -mode torrent-peer-run \
  -torrent-file /private/torrents/movie.torrent \
  -torrent-piece-index 1 \
  -stage-dir /private/sparse/stage-piece0001 \
  -subslot-dir /private/peer-spool-piece1-slot2 \
  -block-index 2 \
  -peer-request-bytes 16384 -peer-request-limit 32 \
  -peer-address 192.0.2.10:6881 \
  -peer-allow-ip 192.0.2.10 \
  -approve-peer-network
```

The above address is an **illustrative documentation-only
TEST-NET-1 address**, not a runnable known peer. Use a target you
have explicit authorization to contact.

For a multi-file BEP3 torrent, use
`-mode torrent-multi-peer-run` with identical flags.

The separate `-approve-peer-network` flag does NOT authorize
SberDisk cloud writes; similarly `-approve-cloud-writes` does
NOT authorize torrent networking. Every run is one-shot and
limited to one pinned socket. A random local peer ID is generated
for the session. The CLI never loads or prints an Authorization
cookie or provider credentials.

## Bounds

- A session is limited to at most **64 requests**.
- Each peer request body is at most 16 KiB and at least 1 KiB,
  a multiple of 1 KiB.
- Hard byte ceiling for the planned session is **1 MiB**,
  independent of the historical 100 MiB cap on cloud testing.
- Context timeout for the CLI run is 2 minutes; the dialer
  itself has a 5-second TCP connect timeout.
- Stage/spool metadata are validated before opening the socket.
  If all fragments already exist, v73 re-promotes and verifies
  them **locally without any network dial**.
- Only missing fragments are requested. Nothing is uploaded,
  deleted or sent to SberDisk by the new CLI mode.

## Not a full torrent client

There is no DHT, tracker, peer discovery, rarest-first scheduling,
automatic multi-peer retry, global piece scheduling, rate-limiting,
TLS, uTP, encryption, upload seeding, or BitTorrent v2 support.

BitTorrent v1 SHA1 is not collision-resistant and cannot establish
trusted SHA256. SHA256 MUST be independently supplied when creating
the sparse stage. The remote peer ID and infohash handshake are not
authentication or proof of trusted data.

## Offline acceptance

- Strict rejection of missing approval, DNS names, mismatched IP
  allowlist, CIDR patterns, wildcard/multicast/broadcast/link-local
  destinations, IPv6 mapped forms, scoped IPv6 and port zero.
- IPv4 and IPv6 loopback literal address validation.
- Real TCP local listener on 127.0.0.1 responds to single- and
  multi-file peer sessions; the whole piece reaches the
  independently SHA256/SHA1 verified sparse stage.
- CLI binary builds and performs the same local TCP cycle, first
  checking that missing explicit approval prevents connection.
- Completed, verified spool bypasses even an otherwise approved
  TCP connection, with a listener confirming no inbound accept.
- Context cancellation stops the connection before dial, and
  rejected peer targets do not mutate local fragments.
- Full Go race suite, tagged SDK offline tests, go vet and Windows
  cross-build are required release gates.

No real SberDisk provider operations were performed.
