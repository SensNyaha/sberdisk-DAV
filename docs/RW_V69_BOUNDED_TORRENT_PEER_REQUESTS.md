# v69 — bounded read-only BitTorrent v1 peer request planning

Date: 2026-11-02. No tracker, peer TCP session, magnet processing,
SberDisk cloud access, cloud upload, deletion or live FUSE RW.

## Purpose

Earlier v66-v68 implemented crash-durable torrent v1 piece reception,
private proof receipts and a complete list of missing LOCAL sparse slots.
A sparse slot may be as large as 1 MiB, which is much larger than the
conventional BitTorrent v1 peer-wire request payload of 16 KiB.

v69 translates missing local sparse slots into standard bounded
BitTorrent peer-wire **request** ranges, while preserving the exact
mapping back to each sparse slot. It is a **read-only snapshot**, not
a scheduler that claims slots, reserves bandwidth, or sends network
packets. A future caller must recheck stage state and independently
validate peer response headers and fragment data before committing.

## CLI

For single-file v1 torrents:

```bash
sberdisk-chunkmerge -mode torrent-peer-plan \
  -torrent-file /private/torrents/movie.torrent \
  -stage-dir /private/quota-stages/stage-piece0001 \
  -torrent-piece-index 1 \
  -peer-request-bytes 16384 -peer-request-limit 32
```

For multi-file v1 torrents use `torrent-multi-peer-plan`.
The stage is checked against the exact global piece range, even
when a piece crosses two files. No manifest, token, or cloud service
is needed.

The output includes piece index, offset, size, missing local slots,
total pending peer requests, number returned, number printed,
ready state and whether the request batch is truncated. Each printed
request specifies its piece-relative `begin`, `length`, local sparse
slot index, byte offset within that slot and the exact 17-byte
BEP3 request frame in hex.

## Safety properties

- Only missing v56 sparse block slots produce peer requests.
  Committed slots are never needlessly requested.
- Split a missing slot into non-overlapping requests of at most
  16 KiB. The last request for a slot or short piece is exact-sized;
  no zero padding, extra bytes or cross-piece requests.
- The request payload limit is configurable in multiples of 1 KiB
  between 1 KiB and 16 KiB. Maximum returned batch is 1024
  requests; default CLI batch size is 32.
- The CLI prints at most 32 request details and explicitly reports
  the total pending count, returned count and any truncation.
- Each request can be encoded as the standard 17-byte frame:
  uint32(13), uint8(ID 6), uint32(piece), uint32(begin),
  uint32(length), in network byte order. Invalid bounds fail.
- v68 performs stage locking, metadata integrity checks and,
  when full, trusted SHA256 plus torrent SHA1 verification before
  returning ready=true.
- No local or remote state is changed. A plan is a snapshot and
  DOES NOT reserve work; concurrently running download coordinators
  could request the same bytes unless they add explicit leasing.

## Known restrictions

The module does not receive peer frames, maintain a peer socket,
implement BitTorrent handshake/bitfield/choke logic, reassemble
sub-16-KiB responses into a bigger sparse slot, or guarantee peer
identity. SHA-1 is a legacy torrent v1 integrity check and is not
substituted for separately trusted SHA-256.

Peer message payload bytes are untrusted, even when their response
headers match a planned range. The stage remains incomplete until
v66 validates the entire piece's independent SHA256 and SHA1.
No remote cloud write or completed upload is authorized by v69.

## Tests

- One 64-KiB missing sparse slot becomes four exact 16-KiB requests.
- Verified canonical BEP3 17-byte binary encoding.
- Configurable cap returns first two requests without forgetting
  that four are pending; a completed stage yields an empty plan.
- Missing-only requests exclude already committed 4-KiB slots.
- Short last piece yields exactly its final 83 bytes.
- Multi-file piece crossing a file boundary uses global offset.
- Invalid limits/indices/offsets, cancellation, held stage OS guard
  and corrupted slots are rejected.
- CLI tests for single- and multi-file torrents report a truncated
  batch of 1024-byte requests and no requests after completion.
- Full race, tagged offline SDK, vet and Windows cross-build are
  final release checks.
