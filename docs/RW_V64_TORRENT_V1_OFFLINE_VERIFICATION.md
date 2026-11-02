# v64 — bounded offline BitTorrent v1 piece validation

Date: 2026-11-02. This release performs **local-only** parsing and
verification. No torrent peers, trackers, network clients, cloud
uploads, deletions or production FUSE changes are involved.

## Scope

v64 introduces strict **single-file BitTorrent v1** metadata parsing
and independent per-piece verification. Multi-file, hybrid v1/v2,
v2-only, web-seed and magnet-only metadata are not supported and
are explicitly rejected if represented by a v2 or multifile layout.

v64 is a bridge toward torrent ingestion, NOT a BitTorrent client.
It does not schedule pieces, speak the peer protocol or deduce a
cloud SHA256 from a torrent SHA1.

## CLI

Read an existing canonical .torrent metadata file (no manifest,
no token, no network):

```bash
sberdisk-chunkmerge -mode torrent-info \
  -torrent-file /private/metadata/example.torrent
```

Verify all pieces against one complete local data file:

```bash
sberdisk-chunkmerge -mode torrent-verify \
  -torrent-file /private/metadata/example.torrent \
  -torrent-data-file /private/downloads/example.bin
```

Check a completed v56 sparse stage for one specific torrent piece:

```bash
sberdisk-chunkmerge -mode torrent-verify-stage \
  -torrent-file /private/metadata/example.torrent \
  -torrent-piece-index 1 \
  -stage-dir /private/stages/stage-piece0001
```

The stage must already be complete with its own independent trusted
whole-chunk SHA256. Its logical offset and exact byte length must
match the selected torrent piece; partial overlap is **rejected**.
The stage's local SHA256 is independently checked before streaming,
and the SHA1 is checked against the metadata. On failure, the stage
remains intact. All three commands perform no cloud access.

## Metadata and integrity rules

- Parse canonical bencode using a bounded recursive parser.
  Dictionary keys must be strictly increasing; duplicates, invalid
  integers, malformed strings, excessive nesting and trailing data
  are rejected. Maximum .torrent file size is 2 MiB.
- Require an info dictionary with a safe UTF-8 single filename,
  length, piece length and raw binary SHA-1 piece hashes.
  No path traversal, separators, control newlines or NULs in name.
- Reject v2 meta version, file tree and multi-file dictionaries.
- Require 16 KiB through 64 MiB power-of-two piece length,
  positive file size <= 1 TiB and at most 100,000 pieces.
  Piece-hash byte length must equal 20 times the expected piece count.
- Infohash is SHA-1 of the **exact original bencoded info bytes**.
  It is not the SHA-1 of reconstructed JSON or re-serialized fields.
- Verify each piece via `io.ReaderAt` / a 128 KiB buffer; account
  for the final short piece without zero padding.
- A file must be an existing regular, exact-sized object; symlinks
  are refused. Context cancellation is checked during verification.
- Corrupt or truncated data returns an error and identifies the piece
  index. No metadata write or implicit cloud upload is permitted.

## Trust boundary

**BitTorrent v1 SHA-1 is not a modern collision-resistant integrity
primitive.** The metadata file or infohash must be independently
trusted; SHA-1 matching arbitrary untrusted metadata is not evidence
that the bytes are safe.

The separate trusted SHA256 contract from v54-v63 is NOT weakened.
Even a piece matching torrent SHA1 is not automatically authorized
for cloud registration, pruning, final file verification or migration.

## Validation

- Correct raw infohash, multiple pieces, final short piece.
- Tampered piece, wrong size, truncated local data, unsafe symlinks,
  canceled verification, missing/invalid metadata.
- Bencode truncation, trailing garbage, duplicate keys, noncanonical
  or overflowing integers, excessive metadata and nesting, unsafe
  filenames, wrong piece count, v2 and multifile rejection.
- Sparse stage exact piece alignment and range, trusted SHA256 +
  torrent SHA1 agreement, wrong SHA1, damaged stage, short final piece.
- CLI smoke builds the binary, creates a fresh torrent fixture and
  rejects a corrupted second piece; no manifest/token/cloud access.
- Full Go race tests, tagged SDK regression, go vet, and
  Windows cross-build are final acceptance gates.

Remaining work: safely authenticated multi-file torrent layouts,
peer piece reception, torrent block ordering across arbitrary cloud
chunk boundaries, sandbox upload coordination, tracker or magnet
handling and any live provider integration.
