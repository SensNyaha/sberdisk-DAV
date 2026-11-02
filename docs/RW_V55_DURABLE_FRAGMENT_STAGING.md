# v55 — bounded, crash-durable local fragment staging

Date: 2026-11-02. Status: implemented and tested in Linux local fixtures,
with read-only SberDisk SDK against a loopback-only HTTP mock.
**Live SberDisk was NOT used.** Production FUSE remains read-only.

## What is new

v54 could register an **already existing, complete cloud object** in the
persistent merge manifest. v55 adds a separate, strictly bounded *local
assembly* stage for receiving a chunk in fragments. The stage never writes
to SberDisk and never assumes that an unfinished fragment is verified.

An external component provides a trusted expected SHA256 for the entire
chunk and fragments in **sequential order**, each at most 1 MiB. The
adapter accepts a single chunk per staging directory, with default
64 MiB maximum on-disk chunk size. It is NOT an unrestricted file cache.
Disk capacity must be managed across multiple staging directories.

The state machine:

1. `stage-init`: create `chunk.data` (0600) plus `chunk.json`
   (0600) under a pre-existing private (0700) directory.
2. `stage-append`: require exact offset of the next fragment. Rehash
   the entire previously committed prefix; verify the potential final
   SHA256 before writing; write the new bytes and fsync; atomically
   update the prefix digest and committed length in the local journal.
3. `stage-status`: independently hash committed bytes and display
   `written`, `size`, `ready`, and `uncommitted` count. It never
   changes data or initiates cloud operations.
4. A **separate, explicitly authorized, journaled sandbox uploader**
   (not implemented in this staging adapter) may upload the completed
   file to a dedicated cloud sandbox. There is NO auto-upload here.
5. `stage-register`: rehash local completed bytes, then invoke the
   existing v54 `IngestVerifiedChunk` with a ReadOnlyStore constructed
   without SandboxWriter. It independently GETs and hashes the cloud
   copy before updating the main manifest.

The staged data and metadata are intentionally retained after successful
registration. Removing stage data and handling uncertain upload attempts
remain operator-controlled; never delete data on an ambiguous cloud
upload outcome.

## Example offline workflow

First create the main job as in v54, e.g.:

```bash
sberdisk-chunkmerge -mode init \
  -manifest /private/jobs/movie.json \
  -name movie.mkv -file-bytes 83886080
```

Create a separate private staging directory and initialize a chunk,
using an independently trusted 64-character SHA256:

```bash
mkdir -m 700 /private/stages/chunk001
sberdisk-chunkmerge -mode stage-init \
  -manifest /private/jobs/movie.json \
  -stage-dir /private/stages/chunk001 \
  -chunk-offset 0 -chunk-size 1048576 \
  -chunk-sha256 EXPECTED_LOWERCASE_SHA256
```

Pass each fragment from a source file of **1..1048576 bytes**:

```bash
sberdisk-chunkmerge -mode stage-append \
  -manifest /private/jobs/movie.json \
  -stage-dir /private/stages/chunk001 \
  -fragment-file /private/incoming/fragment001.bin \
  -stage-at 0
```

Pass the next fragment with `-stage-at` equal to the previously
printed `written` count. Inspect the stage without network access:

```bash
sberdisk-chunkmerge -mode stage-status \
  -manifest /private/jobs/movie.json \
  -stage-dir /private/stages/chunk001
```

After the external authorized uploader has independently completed a
cloud upload into the unique test sandbox:

```bash
sberdisk-chunkmerge -mode stage-register \
  -manifest /private/jobs/movie.json \
  -stage-dir /private/stages/chunk001 \
  -sandbox-root /_go_sberdisk_rwtest_EXAMPLE \
  -token-file /private/token.json \
  -chunk-path /_go_sberdisk_rwtest_EXAMPLE/chunk001.bin
```

`stage-register` requires the v54 maximum cloud verification size
(default 100 MiB); it does NOT require `-approve-cloud-writes`.
The cloud object is separately verified. This command cannot upload
or delete cloud content.

## Crash consistency, integrity and limits

- The OS-managed stable `chunk.guard` serializes cooperating local
  stage processes. The existing manifest `.guard` continues to
  serialize cloud-registration commit.
- `chunk.data` is fsynced **before** `chunk.json` records new bytes.
  On process exit before commit, extra data are uncommitted; the next
  valid append checks the saved prefix hash and truncates the tail.
- Restart after a completed journal commit continues at the durable
  `written` offset. Duplicate or out-of-order append is rejected.
- Any corruption of committed bytes is detected by SHA256. An incorrect
  final chunk is rejected BEFORE the candidate final write.
- Every registration revalidates staged bytes, and then independently
  verifies the complete remote object. An incomplete stage or pending
  compaction marker never triggers a cloud GET.
- Each fragment is bounded at 1 MiB of memory. One staging directory
  can hold one stage whose size is capped by `-max-stage-bytes`
  (64 MiB by default). No combined bound across all directories,
  and fragment source files also consume disk space.
- The private local filesystem must support working fsync, rename
  atomicity and stable local file locks. Network shares are unsupported.
- A process crash between creating `chunk.data` and the initial
  metadata commit leaves an orphan that must be inspected manually;
  initialization never overwrites it. No automatic deletion or retry
  of ambiguous cloud uploads is performed.
- The current stage is **sequential**, not a sparse/random-write
  torrent piece manager, and is not a source of torrent piece hashes.
  A torrent adapter would require an independent verification contract.

## Test coverage

- Local partial append, restart, hard OS process exit, final full digest
  check, metadata and data preservation, duplicate offset rejection.
- Bad expected digest, changed committed prefix, symlink to chunk data,
  cancellation, lock exclusion and resource bounds.
- Injected crash tail after fsync but before metadata commit: extra bytes
  remain uncommitted and are safely truncated before resuming.
- Read-only registration through the existing v54 component; repeated
  registration idempotent without repeated cloud GET; remote SHA256
  mismatch leaves both the staged bytes and the manifest intact.
- Tagged real Go SDK talking ONLY to a loopback HTTP mock: independent
  GET verification exactly once, no upload sessions and no cloud POST.
- CLI `init`, `stage-init`, `stage-append`, `stage-status`
  exercised in a temporary Linux job.

## Remaining work

This does NOT provide real torrent protocol ingestion, .torrent piece
hashing, out-of-order byte-range writes, live SberDisk cloud upload,
automatic upload-journal recovery, streaming multi-gigabyte provider
compaction, cloud immutability guarantees or production RW FUSE.
The expected checksum must come from a trusted external source.
