# v89 — kernel FUSE torrent-style random-write feasibility gate

Date: 2026-11-02. Scope: **offline only**; no real SberDisk, no user
credentials, no external peers, no public torrents or cloud mutations.

## Question

Can an unchanged torrent client select a mounted SberDisk destination
folder, write out-of-order file regions, and rely on stock rclone VFS
to persist piece-sized objects to SberDisk while keeping its VPS disk
usage bounded independently of the eventual file size?

**Finding: no.** Stock rclone VFS `minimal` (for O_RDWR files), `writes`
and `full` accept positional writes but store dirty file contents
locally until upload after the file is closed. The *backend* receives
whole-object Put requests, not WriteAt calls. A custom out-of-tree
rclone backend alone cannot rewrite this VFS behavior. Mode `off`
rejects this random writable workload. See:
https://rclone.org/commands/rclone_mount/ .

This does **not** imply torrent downloads are impossible on SberDisk.
It means the stated *large-file/low-local-SSD* requirement needs a
different writable file-system facade (e.g. a custom chunk-aware FUSE
layer) or an equivalent integration explicitly designed for positional
writes and cloud-backed extent storage.

## Actual acceptance test

Reproducible command in the development Ubuntu container:

```sh
sh /project/integrations/rclone/testdata/v89_offline_fuse_torrent_style.sh
```

Requires the existing v49 test-only mockrw plugin and rclone host in
`/tmp/sberdisk-v49-bin/`, Linux /dev/fuse, fusermount3 and Go.
The script uses a fresh temporary directory **under**
`/tmp/sberdisk-mock-rw` because the mock provider hard-gates all roots
to that path. It mounts each VFS mode via the actual kernel FUSE driver.
It never uses the SberDisk provider.

The standalone Go probe performs 64 independently identifiable
128-KiB writes (8 MiB total) in shuffled offset order on ONE open
read/write file descriptor. In each caching mode it holds this fd
open for inspection, then closes the descriptor. The test independently
reads the mock remote's published file and validates every block.
This approximates torrent file I/O, **not** a live BitTorrent client.

Observed output:

```text
V89_VFS_OFF_RANDOM_WRITES_UNSUPPORTED_CONFIRMED
V89_minimal_CACHE_KIB_OPEN=8216
V89_minimal_OPEN_FILE_LOCAL_CACHE_CONFIRMED
V89_minimal_SINGLE_FINAL_REMOTE_OBJECT_NO_PIECES_PASS
V89_writes_CACHE_KIB_OPEN=8216
V89_writes_OPEN_FILE_LOCAL_CACHE_CONFIRMED
V89_writes_SINGLE_FINAL_REMOTE_OBJECT_NO_PIECES_PASS
V89_full_CACHE_KIB_OPEN=8216
V89_full_OPEN_FILE_LOCAL_CACHE_CONFIRMED
V89_full_SINGLE_FINAL_REMOTE_OBJECT_NO_PIECES_PASS
V89_OFFLINE_FUSE_RANDOM_WRITES_LIMITATIONS_PASS
```

With each tested caching mode (`minimal`, `writes`, `full`), 8 MiB
of actual content consumed 8,216 KiB of local cache while the file
was still open. The backend held **no** finished file at that time.
After close and VFS writeback, exactly one 8 MiB object was present
for each mode; no extra piece objects appeared. This does not prove
that a real torrent client leaves no artifacts or that the cloud
provider accepts giant files.

The mount logs emitted the pre-existing non-blocking
`no overview data found for "sberdisk_mockrw"` warning.

## Proposed next architecture (NOT IMPLEMENTED)

Keep the original requirement:
- Existing qBittorrent/Transmission; **no custom BitTorrent engine**.
- Torrent application's download destination is a mounted directory.
- Cloud-backed, random-offset writable logical files.
- VPS RAM <=2 GiB; bounded local staging/cache well below 40 GiB SSD.
- Completed file independently verified and eventually represented as
  exactly one ordinary SberDisk file; obsolete chunk objects cleaned
  up *only after verified final publication*.

The required new write boundary is the filesystem's `WriteAt` (or
FUSE equivalent), BEFORE stock rclone VFS turns a dirty file into a
single Put. Investigate a dedicated FUSE facade backed by the
existing chunkmerge SDK, journals and SberDisk's private sandbox.
Rclone can remain the read-only mount for existing objects and/or
the transfer/inspection tool. Mountpoints may be presented behind
a unified entrypoint, but a conventional rclone `mount` alone cannot
substitute for the chunk-aware write boundary.

Required design contracts:
1. Durable extent index: logical path, size, generation, offset,
   length, content SHA-256, remote immutable object ID; coordinate
   concurrent writes, overwrite of the same range and truncation.
2. Bounded staging: partial out-of-order writes accumulate on limited
   SSD; complete immutable extents are uploaded with journaled,
   create-only sessions and remotely verified before eviction.
3. POSIX semantics sufficient for actual torrent clients: seek,
   WriteAt, ReadAt (including holes), read-after-write, fsync,
   truncate, rename and deletion. Explicitly document what fsync
   guarantees (local journal vs independently confirmed remote data).
4. Recovery: never acknowledge a durable remote extent or discard the
   only intact local copy without a persisted, independently verified
   replacement. Fail closed on uncertain cloud operations.
5. Completion signal: **closing a file alone is not proof that the
   torrent is complete**. Use a client completion event, a configured
   move-on-complete policy or an explicit finalizer trigger. Verify
   final-file size/integrity before final publication.
6. Finalization: if the provider lacks server-side compose, stream
   cloud chunks through the VPS into ONE new cloud object without
   saving the whole file on local SSD; independent readback/sha256;
   then safely prune historical chunks after durable state transition.
7. Account for transient cloud storage of chunks + completed object
   and transfer costs of the additional cloud read/upload/verify.
8. Verify provider maximum object/upload-session sizes, cancellation,
   overwrite/rename semantics and quotas BEFORE claiming support for
   files larger than local SSD. Neither the provider's server-side
   compose capability nor giant uploads are confirmed.

Security limits: cloud writes and deletion require a separate
explicitly approved isolated test sandbox. Production FUSE stays RO.

## Release decision

Do not call v89 complete functional torrent integration: it is a
negative/positive architecture feasibility test. The former planned
v90-v94 calendar is a target, **not** a substitute for an actual
chunk-aware writable FUSE driver and real-client tests. Do not ship v1.0
until it passes real-client POSIX I/O, offline fault injection,
authorized small real-cloud end-to-end readback, and resource ceilings.
