# Experimental SberDisk RW v16 — native rclone VFS writeback recovery

Date: 2026-10-31. **Actual rclone v1.75.2 VFS package exercised
offline across Docker container deletion/recreation.** No FUSE
kernel mount, SberDisk API, JWT or VPS changes.

## Objective and distinction from v15

v15 proved that an inert 1 MiB file in a named Docker volume and
the private upload journal survive container recreation. That
fixture was NOT a real rclone VFS cached pending write.

v16 instead invokes the actual rclone VFS implementation
(`github.com/rclone/rclone/vfs`) with
`vfscommon.CacheModeWrites`, backed by a fully isolated
`sberdisk_mockrw` **local** backend. The VFS cache uses rclone's
own internal data/metadata directories, and the recovery process
reads those directories after the original container is removed.

## Test implementation

- `integrations/rclone/cmd/sberdisk-v16-vfs-lab/main.go`
- `scripts/test_v16_rclone_vfs_recovery.ps1`
- `integrations/rclone/cmd/sberdisk-v16-vfs-lab/main_test.go`

The CLI has explicit `-phase=prepare` / `-phase=recover`
and requires BOTH offline gates `SBERDISK_OFFLINE_RW_TEST=1`
and `SBERDISK_V16_OFFLINE_LAB=1`.

The test script provisions two brand-new Docker named volumes
and two separate containers, in order. Each is launched with
`--network none --cpus 2 --memory 2g --memory-swap 2g`.
No tokens, cloud mounts, network access or FUSE device are used.
It refuses existing volume/container names and leaves volumes
intact even after a test failure.

The local remote points to
`/tmp/sberdisk-mock-rw/v16` (backed by the mock storage volume);
the actual rclone VFS cache is rooted at `/v16-vfs-cache`
(backed by the second named volume). The test binary statically
registers both `sberdisk_mockrw` and rclone's `local` backend,
which VFS needs for its data and metadata cache operations.

## Acceptance results

First isolated container: `prepare`
- Creates a 1,048,576 byte deterministic file through **VFS.Create**
  plus `Handle.Write` and `Handle.Close`.
- Configures `CacheModeWrites`, and a 24-hour writeback delay,
  so the bytes stay dirty in the real VFS disk cache.
- Explicitly checks that NO output file exists in the mock
  backing store before the process terminates.
- Exits using `os.Exit(0)`, **without calling VFS.Shutdown**,
  simulating abrupt process exit after the write handle closed.
- The Docker container is then removed, leaving the volumes.
- Result: `V16_REAL_RCLONE_VFS_DIRTY_CACHE_PREPARED`.

Second isolated container: `recover`
- Reuses the two named volumes and the same rclone Fs name/root
  and VFS cache directory.
- Creates a new VFS instance, with a short writeback delay;
  performs **no user write** to the VFS.
- VFS scans its own retained metadata and data cache and
  automatically writes the queued file into the mock backing store.
- Independently reads the completed file directly from that
  backing store, checking exact size and SHA-256.
- The SHA-256 reported in both phases matches:

```text
2c02594e2ef00a807639b2a5f61074902e6ab8104d4cca7f65191c6991960517
```

- Result:
  `V16_REAL_RCLONE_VFS_REPLAY_AFTER_CONTAINER_RECREATE_PASS`
  and `V16_OFFLINE_RCLONE_VFS_CACHE_REPLAY_ACCEPTANCE_PASS`.

Both test containers were removed. The successful run's
named volumes are retained for inspection:
- `sberdisk-v16-20261031-native-vfs-a3-cache`
- `sberdisk-v16-20261031-native-vfs-a3-store`

The first exploratory run `a1` failed due to a missing registration
of rclone's local cache backend. It did not produce a valid VFS
writeback test. The issue was corrected, and both later runs
`a2` (graceful shutdown) and `a3` (abrupt process exit) passed.
Separate volumes are retained; the script never reuses or silently
deletes old data.

## Safety implications

This confirms the critical **existence of automatic VFS replay**
after restart. For SberDisk's undocumented upload API,
replay after an uncertain server outcome could create a second
upload-session request unless the SDK's durable `.pending`
reservation rejects the operation. v11-v15 already test such
SDK rejection and the journal's persistence across container
recreation, but **the actual cloud RW backend together with VFS
retry has NOT been tested as one integrated crash case**.

The mock backend is intentionally a local filesystem with no
SberDisk network path, so successful VFS replay by itself does
not prove exactly-once cloud behavior, provider-side session
expiry, or reliable error propagation to FUSE callers.

## Outstanding blockers

1. An integrated offline replay test with the REAL SberDisk RW
   plugin backed by a mock HTTP mutation API and durable journal.
2. Real Linux FUSE mount/remount/writeback integration; this was
   not executed in v16.
3. Provider-side accepted upload-session timeout / expiry /
   cancellation semantics remain unknown; no auto marker release.
4. Real controlled cloud readback and restart test remains open.
5. Server-side overwrite / atomic replace and in-place POSIX
   operations remain disabled.

The production `/mnt/sberdisk` remains read-only; VPS untouched.
No 447.55 MiB fixture, SberDisk POST, deletion or upload occurred.
