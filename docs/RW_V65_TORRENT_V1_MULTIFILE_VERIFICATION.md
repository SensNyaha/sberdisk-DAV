# v65 — bounded offline BitTorrent v1 multi-file verification

Date: 2026-11-02. This version contains local-only metadata parsing
and byte verification. No trackers, torrents peers, HTTP calls,
cloud uploads, deletion or production FUSE mutations were used.

## What is new

v64 verifies a single-file BEP3 torrent and exactly aligned v56
sparse-stage pieces. v65 adds strict **multi-file BitTorrent v1**
parsing and whole-piece verification across file boundaries.

BEP3 multi-file pieces are hashed across the concatenation of file
contents in the EXACT listed order. A piece can start at the end of
file A and finish in file B; padding is **not** inserted between files.
v65 implements this through a bounded `io.ReaderAt` over the listed
local files. It never writes an assembled concatenated copy.

## CLI

Read a canonical multi-file v1 torrent:

```bash
sberdisk-chunkmerge -mode torrent-multi-info \
  -torrent-file /private/torrents/album.torrent
```

Verify every piece across all files under a local root directory:

```bash
sberdisk-chunkmerge -mode torrent-multi-verify \
  -torrent-file /private/torrents/album.torrent \
  -torrent-root /private/downloads
```

The data layout must be:

```text
/private/downloads/
  <torrent name>/
    <file 1>
    <folder>/<file 2>
    ...
```

`-torrent-root` must be an absolute, clean directory path. For
single-file torrents use v64 `torrent-info` and `torrent-verify`.
Neither command requires `-manifest`, Authorization cookie, cloud
token, quota root or network connection.

## Validation and traversal protections

- Metadata maximum 2 MiB with strict, sorted/unique bencode keys,
  integer and string syntax, nesting and node count caps.
- Require v1 `info.files`, `info.name`, `piece length` and
  `pieces`. Reject simultaneous `length`, v2 `meta version`
  or `file tree`.
- At most 2048 file entries; path depth at most 16 segments. Each
  segment must be safe UTF-8 and cannot contain `..`, forward or
  backward separators, colon, NUL or newlines.
- Reject duplicate paths and conflicting file/ancestor combinations
  (e.g. a regular file `a` and another entry `a/b`).
- Every file has an exact non-negative byte count; zero-length files
  are valid but must exist. Aggregate size must be positive and
  <= 1 TiB. Piece length must be power-of-two between 16 KiB and
  64 MiB, with <= 100,000 SHA-1 piece hashes and exact count.
- Verify that the root, torrent's top-level directory and all
  intermediate path segments are REAL directories, never symlinks.
  Every final file must be regular with exactly the declared size.
  Lstat/fstat inode agreement prevents simple replace-after-open.
- Every `ReadAt` opens only the required file, checks its identity,
  reads the bounded span and closes it. VerifyTorrentV1Piece hashes
  with the existing 128 KiB buffer and honors cancellation.
- Raw SHA-1 infohash is computed over the unmodified `info`
  dictionary bytes; no reserialization.
- Refuse missing files, size changes, symlinks, malformed paths,
  bad piece hashes and corrupted bytes before claiming success.

A concurrent, non-cooperating filesystem writer can still alter
files during verification: this is a read-only consistency check,
not a filesystem snapshot or OS sandbox. Do not run it against a
mutable download tree and interpret the result as long-term
immutability of those bytes.

## Trust boundary

BitTorrent v1 SHA-1 is legacy and not collision resistant. A torrent
file must be independently trusted; successful matching of SHA-1
pieces is NOT a substitute for the project’s independently trusted
SHA-256 per cloud object.

v65 does not create writable sparse stages from multi-file pieces,
calculate SHA256 values intended as trusted independent references,
or authorize sandbox cloud uploads. No peer protocol or torrent
piece scheduling is included.

## Acceptance

- Three test pieces spread over four local files, including an
  empty file, with piece boundaries crossing two real files.
- ReaderAt spans at internal and end-of-stream boundaries, with
  no combined disk file and exact data comparisons.
- A changed byte in a file makes a crossing piece fail SHA-1.
- Missing file, symlinked file or intermediate directory rejected.
- Hybrid/v2 metadata, conflicting length/file formats, duplicate
  or ancestor-conflicting names, traversal, wrong piece counts,
  negative size, invalid path and all-zero torrent rejected.
- Context cancellation rejects verification.
- CLI smoke builds the executable, verifies multi-file metadata and
  all three pieces, and then detects a damaged cross-file piece.
- Full repository race suite, tagged offline SDK suite, go vet and
  Windows cross-compilation are final acceptance gates.

Out of scope: tracker/peer connections, download scheduling, magnet
links, remote multi-file upload, distributed consistency, live cloud
verification and production writable FUSE.
