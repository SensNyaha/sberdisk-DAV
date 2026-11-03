# v91 — persistent multi-file, directory and bounded staging Linux FUSE (offline)

Date: 2026-11-03. All tests are **OFFLINE ONLY**; no SberDisk
credentials, API writes/deletions, torrent peers or customer files.

## Purpose

Extend v90's one-logical-file proof into an ordinary POSIX-facing
directory tree while retaining cloud-emulator immutable block storage.

## Implemented

- `pkg/chunkfs.Truncate`: shrink/extend/zero-length with copy-on-write
  tail preservation, zeroed truncated ranges on subsequent extension,
  per-block retirement records and atomic file metadata snapshots.
  It first drains dirty records through the existing verified block
  publication workflow; ambiguous PUTs block truncation.
- `integrations/chunkfuse -multi`: opt-in offline-only tree with
  nested mkdir, create, lookup/readdir, durable file identity,
  direct buffered ReadAt/WriteAt, fsync, truncate/O_TRUNC, cross-directory
  rename, directory rename, unlink and empty rmdir. No custom torrent
  client or modification to the production RO rclone plugin.
- A durable `tree.json` snapshot maps stable 128-bit randomly generated
  IDs to parents/names, decoupling cloud block IDs from mutable paths.
  Atomic file replacement retains the replaced file's ID in the
  tombstone list; remote block objects are never deleted automatically.
- Exclusive Linux `flock` on the whole namespace, plus the existing
  per-volume exclusive lock. A second mount of the same state is refused.
- A `-total-stage-max-bytes` cap (default 64 MiB) across all file
  volume journals, independent of per-file
  `-stage-max-bytes` (default 1 MiB). Synchronous backpressure flushes
  the most heavily staged volume; no blind upload retry is introduced.
  Tombstoned volume staging is included in accounting after restart.
- The prior v90 single-file mount is still available without `-multi`
  for compatibility with its kernel FUSE regression.

## Verified

- Nested directories and TWO separate multi-MiB files with
  many shuffled positional writes, proper readback after actual
  Linux kernel FUSE mount/unmount/remount.
- Rename file across directories; rename a parent directory;
  truncate/shrink/extend with stale bytes never reappearing;
  unlink; remove an empty directory; restart preserves namespace.
- SIGKILL FUSE daemon with an acknowledged dirty write but no fsync,
  remount and independently read back/flush that write.
- Reject directory cycles; reject non-replace on existing path;
  replace existing file with new stable ID while retaining old
  object's tombstone; deny nonempty rmdir; prevent name/volume
  collision after recreate.
- Exclusive writer lock; global staging backpressure between two
  file volumes, including staging of deleted/tombstoned files.

Run:
```sh
cd /project/integrations/chunkfuse
GOMODCACHE=/go/pkg/mod GOPROXY=off GOSUMDB=off go build -o /tmp/chunkfuse-v91 .
sh testdata/v91_offline_multifile_fuse.sh
GOMODCACHE=/go/pkg/mod GOPROXY=off GOSUMDB=off go test -race ./...
cd /project
go test -race ./pkg/chunkfs
```

Successful suite markers:
- `V91_CREATE_NESTED_MULTIFILE_RANDOM_WRITE_PASS`
- `V91_MULTIFILE_RESTART_READBACK_PASS`
- `V91_CROSSDIR_RENAME_DIR_RENAME_TRUNCATE_UNLINK_RMDIR_PASS`
- `V91_PERSISTENT_NAMESPACE_RESTART_PASS`
- `V91_MULTIFILE_ACK_DIRTY_WRITE_NO_FSYNC_PASS`
- `V91_MULTIFILE_DIRTY_RECOVERY_PASS`
- `V91_REAL_FUSE_MULTIFILE_RESTART_CRASH_PASS`

## Explicit limitations

1. This is an offline filesystem using only `OfflineStore`, not a
   production SberDisk RW filesystem. All remote versions are files
   in a separate local cloud-emulator directory.
2. Real qBittorrent/Transmission has NOT been exercised yet. Additional
   POSIX use cases (fallocate, symlinks, hardlinks, extended attributes,
   file locking, chmod/chown, statfs, rename exchange, cleanup after
   open-but-unlinked, etc.) have not been accepted; unsupported
   operations must not be presented as fully implemented.
3. The aggregate limit counts dirty payload bytes, NOT full physical
   SSD space: journal metadata, filesystem block overhead, temporary
   records, cloud-side shadow files and other VPS processes need
   reserved-space admission and telemetry before production deployment.
4. Dirty writes remain durable in the local journal until evicted.
   Fsync currently uploads all dirty records and verifies them in the
   offline cloud simulator; this can block for cloud RTT on a real
   provider and needs measured application acceptance.
5. Tombstone payloads/remote old generations are intentionally retained
   pending durable, independently verified post-publication cleanup;
   no cloud delete API is invoked.
6. The final combined ordinary file is **NOT created** in v91.
   Actual streamed publication, provider object-size caps and
   secure chunk garbage collection remain separate work.
7. A cloud-backed production adapter must reuse the existing SDK
   upload-session journal and must require explicit authorized
   test sandbox scope; no live writes without separate approval.
8. An explicit trusted download-complete signal is required;
   closing/fyncing a file does not prove torrent completion.
9. The namespace and payload counters may be big if many files are
   created. Independent disk quota, pressure metrics and inode
   scale/load testing remain necessary.

This is a real incremental step towards the original requirement,
NOT a release-ready torrent/cloud filesystem.
