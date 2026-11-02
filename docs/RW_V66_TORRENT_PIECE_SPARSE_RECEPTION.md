# v66 — crash-safe torrent v1 piece reception into sparse stages

Date: 2026-11-02.
Scope: **strictly local** per-slot reception of externally supplied
BitTorrent v1 piece bytes into existing v56 sparse-stage directories.
No trackers, peer networking, magnet handling, cloud SDK operations
or production FUSE mutations are included.

## Safety model

A BitTorrent v1 piece has a global logical offset and SHA-1 digest.
An independently trusted sparse stage has a global offset, length,
slot size, and expected whole-chunk SHA-256.

v66 intentionally supports only **exactly aligned** pieces: the
stage's complete offset and length must match the selected piece.
This remains true for a piece spanning multiple files in a BEP3
multi-file torrent, because all file data form one logical byte stream.

The trusted SHA-256 comes from an **external authoritative source**
and is provided when the stage is created. BitTorrent v1 SHA-1 is
not collision-resistant and is **never used to derive or certify**
that independently trusted SHA-256 value.

The caller supplies the received block bytes. There is no peer
authentication or downloader in this version.

## CLI usage

First create the private stage with the correct whole-piece offset,
size, trusted SHA-256, and fixed block length using `sparse-init` or
`quota-init` from previous versions.

Send one block for a single-file v1 torrent:

```bash
sberdisk-chunkmerge -mode torrent-stage-put \
  -torrent-file /private/torrents/file.torrent \
  -torrent-piece-index 1 \
  -stage-dir /private/quota-stages/stage-piece0001 \
  -block-index 2 \
  -fragment-file /private/fragments/piece-1-block-2.bin
```

For multi-file v1 metadata, substitute `-mode torrent-multi-stage-put`.
The fragment is a regular local file of 1..1048576 bytes. Each call
opens it once with inode identity checks and sends exactly one fixed
stage slot; the final slot may be shorter. No `-manifest`, token,
cloud sandbox or write-approval flag is required.

On each new slot:

1. Validate the torrent piece index, metadata shape, whole-piece
   length, and stage offset/size under the existing stage OS guard.
2. Reject wrong slot alignment, unexpected byte count, symlinks,
   conflicting replay and malformed local block files.
3. For an incomplete stage, commit the new slot through the existing
   v56 create-only protocol: exclusive temp file, file fsync,
   atomic rename, directory fsync.
4. **Before publishing the LAST missing slot**, independently rehash
   all proposed stage bytes against the trusted SHA-256, then the
   selected torrent SHA-1. Both must match. If either fails, the
   last slot is NOT published and the original incomplete stage
   remains available for diagnosis.
5. Exact identical replay of an existing slot is idempotent. When
   the stage is already complete, both hashes are checked again.
6. A subprocess can terminate after any completed slot; another
   process resumes using the durable stage directory without any
   in-memory state or cloud retry.

The two hashes are checked using bounded in-memory buffers and
existing committed block files. No fully assembled duplicate file
is created on the SSD.

## Known restrictions

- **No durable torrent-specific completion receipt** is written.
  The existing `sparse.json` records only the independently
  trusted SHA-256, not the torrent infohash or piece SHA-1.
  Therefore on later use, run `torrent-verify-stage` or the
  analogous Go verification again if torrent provenance matters.
  Existing non-torrent `sparse-put` remains available and does
  not acquire the torrent-specific SHA-1 condition.
- An incorrect trusted SHA-256 cannot be corrected or overridden
  by a matching torrent SHA-1; wrong final bytes are rejected.
- Incomplete stages hold unverified bytes. An upload requires
  complete local trusted SHA-256 verification and the existing
  separate journaled SberDisk upload controls.
- There is no automatic trusted SHA-256 generation from
  untrusted peers, no multipiece cloud chunk mapping, no system
  enforced disk quota, and no network downloader.
- OS locks coordinate cooperating processes on one host and
  do not stop a malicious non-cooperating filesystem writer.
- BitTorrent v1 SHA-1 is legacy and is not a substitute for
  SHA-256 authenticity.

## Tests

- Out-of-order reception of all four 4096-byte slots in one 16 KiB
  piece, exact replay, conflicting replay and ready transition.
- Wrong SHA-1 on the final block does not publish that block;
  a subsequent retry with correct metadata finishes the stage.
- Independently wrong SHA-256 similarly blocks completion.
- Rejection of wrong torrent index, mismatched stage offset,
  malformed metadata, incorrect slot and unknown size.
- Global piece crossing the boundary between two files in a
  multi-file v1 torrent.
- Last short piece (83 bytes) and hard child-process exit,
  followed by idempotent recovery without remote actions.
- Actual compiled CLI called once per block for single-file and
  multi-file torrents, with zero cloud access.
- Final release gates: `go test -race -count=1 ./...`, SDK offline
  tagged race tests, `go vet ./...`, Windows binary/test cross-build.

No real SberDisk cloud uploads, deletions or live FUSE RW operations
were performed during development.
