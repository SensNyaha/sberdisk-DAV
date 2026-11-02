# v49/v50 — FUSE CLI smoke and streaming chunk compaction

Date: 2026-11-02. This file distinguishes real kernel FUSE,
local simulated-cloud tests, and what is NOT established by them.

## A. Real kernel FUSE, offline local RW fixture — PASS

Executed inside the existing Ubuntu development container with a
dedicated offline-only Go rclone plugin (not the SberDisk provider)
and `/dev/fuse`:
- `mkdir`, `cp` an 8 MiB random file to the FUSE mount;
- wait for completion and independently compare the backing file;
- `mv` and independently compare original contents;
- `cp` from FUSE to a regular file and compare bytes;
- `rm`, `rmdir` and independent backing-store confirmation.

Output:
```
V49_OFFLINE_KERNEL_FUSE_CP_8MIB_PASS
V49_OFFLINE_KERNEL_FUSE_MV_PASS
V49_OFFLINE_KERNEL_FUSE_READBACK_PASS
V49_OFFLINE_KERNEL_FUSE_RM_RMDIR_PASS
V49_OFFLINE_KERNEL_FUSE_CP_MV_RM_FULL_PASS
```

Test script:
`integrations/rclone/testdata/v49_offline_fuse_cp_mv_rm.sh`.
This does NOT establish kernel FUSE write reliability when backed by
the real provider. The real provider sandbox RW rclone CLI had already
completed small create/rename/copy/move/delete tests in v48.

## B. Cloud chunks — implemented Go API

Package `pkg/chunkmerge`:
- `Part` represents a cloud object id/path, logical offset, byte count,
  independent SHA-256, compaction level, and verified flag.
- `PlanFirstPass` sorts metadata, rejects invalid/overlapping ranges,
  and groups only adjacent level-zero chunks subject to configurable
  minimum count, maximum count, and maximum aggregate size.
- `PlanFinal` insists on exactly full byte coverage, allowing a
  mixture of already-compacted groups and untouched raw parts.
- `Merge` opens source objects one at a time, streams them through a
  4 KiB–1 MiB configurable Go buffer (CLI uses 128 KiB), verifies each
  input SHA-256 while streaming, uploads a create-only NEW ordinary
  object, independently reads that output, verifies length + SHA-256,
  and only THEN returns a verified output manifest record.
- No media-size-sized `[]byte`, local scratch media file, source
  deletion, automatic retry after ambiguous POST, or automatic
  mutation of production directories.
- `Manifest.SaveAtomic/Load/ReplaceGroup` provide a local, fsynced,
  atomic, 0600 metadata journal. On a failed/unverified upload,
  original manifest is left unchanged. A completed output MAY become
  an orphan if a process crashes before SaveAtomic; the original
  chunks remain untouched for conservative reconciliation.
- `SberDiskStore` wraps the proven SandboxWriter create-only
  streaming API, observed cloud read API and independent full-file
  readback. It accepts only paths under the selected sandbox root.

### Compaction economics

If a logical 80 GiB media file starts as 20 MiB objects (~4096
chunks), then a fixed **one** aggregate pass followed by **one**
final pass reads/uploads the media 2 times *after* initial upload:
~80 GiB initial + ~160 GiB pass 1 + ~160 GiB final pass =
~400 GiB aggregate network transfer, excluding final readback,
which adds ~160 GiB if both intermediate and final uploads are
independently downloaded for SHA-256 verification. The actual
transfer count varies if some raw parts bypass intermediate groups.
With one final pass only, the corresponding base is 240 GiB plus
80 GiB independent readback. No such large real transfer was run.

### Current CLI (experimental and opt-in)

`go run ./cmd/sberdisk-chunkmerge -mode plan -manifest /private/movie.json`

Writes require all of `-approve-cloud-writes`, `-sandbox-root`,
`-token-file` (0600) and `-journal-dir` (0700). The CLI supports:
- `-mode compact`: ONE group per invocation, create-only generated
  temporary object, independent cloud readback, atomic manifest
  update. Run again only after successful confirmation.
- `-mode final`: require full byte coverage, upload the ordinary
  output file at `<sandbox>/<name>`, independent readback,
  and record that verified result in the manifest.
- `-mode plan`: no network, no credentials and no mutations.

`-max-group-bytes` defaults to 128 MiB as a **per-job policy**
to avoid untested giant sessions; it is not an SDK/provider cap.
The experimental CLI cannot yet recover and clean up orphaned
cloud outputs after an abrupt process crash; never blindly rerun
an uncertain object path. Published final and intermediate objects
must not be deleted until remote state is confirmed.

### Example manifest

```json
{
  "version": 1,
  "name": "movie.mkv",
  "size": 40,
  "parts": [
    {"ID": "/_go_sberdisk_rwtest_<unique>/part0", "Offset": 0,
     "Size": 20, "SHA256": "<64-lowercase-hex-of-actual-bytes>",
     "Level": 0, "Verified": true},
    {"ID": "/_go_sberdisk_rwtest_<unique>/part1", "Offset": 20,
     "Size": 20, "SHA256": "<64-lowercase-hex-of-actual-bytes>",
     "Level": 0, "Verified": true}
  ]
}
```
This is a STRUCTURAL example, not literal valid JSON for a real run:
the SHA256 values must be actual hashes and the example fields use
JSON names from Go's default struct field marshaling (capitalized).

## C. Actual offline acceptance

- Package tests: 100 small pieces with first-pass groups followed
  by a real fully verified second-pass output.
- 128 MiB local streaming merge from sixteen 8 MiB input files,
  independent local readback, and a retained-heap budget check.
- Corrupt part hash: merge is rejected.
- Interrupted upload after 32 KiB: all sources remain; no verified
  output is published and overwrite of the ambiguous destination
  is refused by the simulated create-only backend.
- Manifest atomic save/reload, incomplete torrent gaps and
  group replacement with stale-group rejection.
- SDK has independent existing real OS-process crash-during-session
  tests preserving the durable upload journal and blocking
  subsequent upload until manual reconciliation.

**All of the above tests use offline providers only.**

## D. Not yet verified and deployment safety

- A live SberDisk upload **greater than 100 MB** in this change.
  The SDK limit is removed and a local 128 MiB multipart
  streamer passed in v42, but the real provider's maximum
  accepted upload size is not yet established.
- Direct real-cloud RW kernel FUSE `cp/mv/rm` path.
- Live cloud chunk merge under a full independent SHA-256.
- Production POSIX overwrite, concurrent mmap, database hosting,
  or resumable large upload sessions.
- Torrent engine integration and piece-to-cloud manifest writing.

The existing production FUSE mount remained `read-only`.
The automated cloud steps were not executed through this remote
developer interface; avoid exposing the private credential.
No personal files were read, modified or deleted.
