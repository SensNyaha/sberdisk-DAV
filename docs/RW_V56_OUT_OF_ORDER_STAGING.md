# v56 — bounded crash-durable out-of-order block staging

Date: 2026-11-02. Scope: local Go library, CLI and isolated loopback SDK tests.
**No live SberDisk cloud mutation or real cloud read was performed.**
Production FUSE remains READ-ONLY.

## Design

v55 accepts fragments only sequentially. v56 adds `sparse-init`,
`sparse-put`, `sparse-status`, and `sparse-register` commands for a
single local chunk whose fixed slots may arrive **in any order**.

- Each staging directory holds one immutable chunk descriptor
  `sparse.json` (v1) containing logical offset, total byte count, trusted
  SHA-256 and block size.
- Block sizes are powers of two from 4 KiB through 1 MiB; default
  256 KiB. Every full block has exactly the chosen size; only the last
  block may be shorter. No arbitrary overlapping write ranges.
- The disk limit is 64 MiB per stage by default, configurable with
  `-max-stage-bytes` but with a hard maximum of 256 MiB and at most
  16,384 blocks. This is **not** a global limit across directories.
- `block-00000`, `block-00001`, etc. are independently committed local
  files. `sparse-status` reports received bytes and exact missing slot
  indexes, never presenting incomplete coverage as a verified chunk.
- Each `sparse-put` takes at most 1 MiB of payload in memory.
  It fsyncs a single deterministic temporary `.sparse-writing`,
  atomically renames it to the immutable block pathname, then fsyncs
  the staging directory. Only renamed blocks count as received.
- `sparse.guard` is an OS-managed advisory lock held across block writes,
  inspection, final verification and read-only cloud registration.
  The guard is retained across launches; competing processes fail
  with ErrManifestBusy. Linux staging directory must be mode 0700.
- An incomplete temp left after process crash is ignored by status.
  The next valid put validates its type/privacy then discards the
  uncommitted temp under the same guard. The temp cannot be a symlink
  or oversized.
- Idempotent repeat of an **identical** block is accepted without
  overwriting. A same-index write with different bytes is rejected.
- With all other blocks present, a proposed last missing block is checked
  against the trusted **whole chunk SHA256 before publishing it**.
  Every later inspection of complete coverage rehashes all block files
  and fails closed on altered/missing bytes.
- `sparse-register` locks the stage and rechecks full local SHA256,
  then calls the existing v54 IngestVerifiedChunk read-only remote
  GET/SHA256 verification and atomic manifest commit. It cannot
  create sessions, POST, retry cloud uploads, delete source files, or
  clear uncertain upload journals.

The byte map represents **local staged blocks**, not verified BitTorrent
pieces. A torrent protocol adapter still needs independent .torrent
piece verification, peer/network interaction, and a safe cloud uploader.

## Offline CLI example

Create the main metadata manifest and a separate private stage directory:

```bash
mkdir -m 700 /private/stages/chunk001
sberdisk-chunkmerge -mode init \
  -manifest /private/jobs/movie.json -name movie.mkv -file-bytes 83886080

sberdisk-chunkmerge -mode sparse-init \
  -manifest /private/jobs/movie.json \
  -stage-dir /private/stages/chunk001 \
  -chunk-offset 0 -chunk-size 8192 \
  -block-bytes 4096 \
  -chunk-sha256 EXPECTED_TRUSTED_64_CHARACTER_LOWERCASE_SHA256
```

Receive block 1 **before** block 0:

```bash
sberdisk-chunkmerge -mode sparse-put \
  -manifest /private/jobs/movie.json \
  -stage-dir /private/stages/chunk001 \
  -block-index 1 -fragment-file /private/incoming/block1.bin

sberdisk-chunkmerge -mode sparse-status \
  -manifest /private/jobs/movie.json \
  -stage-dir /private/stages/chunk001
# received=4096 total=8192 blocks=1/2 ready=false missing=[0]
```

Once block 0 is received and the full SHA-256 matches, `ready=true`.
A separate, explicitly approved and journaled sandbox uploader must
place the complete object in SberDisk; that uploader is NOT part of
sparse staging. The test adapter never performs cloud writes.

After independent cloud upload has been confirmed:

```bash
sberdisk-chunkmerge -mode sparse-register \
  -manifest /private/jobs/movie.json \
  -stage-dir /private/stages/chunk001 \
  -sandbox-root /_go_sberdisk_rwtest_EXAMPLE \
  -token-file /private/token.json \
  -chunk-path /_go_sberdisk_rwtest_EXAMPLE/chunk001.bin
```

The last step requires an Authorization credential for **GET** even
though this program constructs no cloud write capability. The provider
has not issued true read-only credentials.

## Acceptance / failure cases

- Eleven unit tests including out-of-order final-short block, exact
  missing indexes, duplicate identical/conflicting blocks, wrong
  aggregate checksum, corruption after commit, invalid sizes/spec,
  symlink temp, local lock contention, hard process exit and recovery.
- 16 MiB full-reverse-order offline transfer (64 x 256 KiB blocks):
  full content hash passes and the stage directory holds no second
  full-sized spool.
- Actual SDK against a LOOPBACK HTTP mock: a reversed-order ready
  stage registered after one independent GET; repeat registration
  caused no extra GET; no upload session or POST was issued.
- CLI smoke: sparse-init, sparse-put of block #1, status missing=[0],
  sparse-put of block #0, status ready=true/missing=[].
- Full `go test -race ./...`, tagged SDK `go test -race`,
  `go vet ./...`, and Windows cross-build are CI acceptance gates.

## Limitations

Local storage still contains **one complete staged chunk** and
the externally supplied fragment source files may occupy additional
space. v56 does not provide streaming cloud upload, sparse torrent
piece verification, unbounded files, eviction, distributed locking,
multi-user untrusted-directory protections, cloud immutability, live
provider compaction or unrestricted read-write FUSE.

The Windows build can be cross-compiled, but full NTFS ACL-based
staging safety is NOT accepted; use the private Linux container.
