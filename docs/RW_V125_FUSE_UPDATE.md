# v125 — healthy native FUSE replacement and cold RO verification

Date: 2026-11-16. The experimental native rclone plugin performed a
truncate/write/fsync/close through a real Linux FUSE mount. VFS writeback
completed, then a new ordinary read-only mount with cache disabled read
both new target and retained old backup byte-for-byte. This is controlled
healthy-path evidence, not production readiness or failure recovery acceptance.

The test used a fresh disposable v125 root and a newly paired host/plugin
from current source, pinned to rclone v1.75.2 / Go 1.26.10. It seeded a
131,083-byte random file using actual copyto, mounted the experimental
backend with replace_with_backup=true and VFS cache=full, then truncated
and wrote 98,333 independent bytes through the mounted path.

Local mounted readback matched. An authenticated loopback-only RC endpoint
observed an active upload queue and then confirmed uploadsQueued=0,
uploadsInProgress=0, erroredFiles=0 and outOfSpace=false. The SDK journal
also contained a completed replacement and no pending path markers. RC
credentials existed only in process memory/environment and private tmpfs,
not argv, logs or the source tree. The writer was cleanly unmounted/reaped.
The counter schema follows the pinned
[rclone VFS RC source](https://github.com/rclone/rclone/blob/v1.75.2/vfs/rc.go).

## Harness failure and same-mount completion

The initial test exited 1 in 94.72s because it incorrectly required a
different numerical kernel mount ID for the subsequent cold mount. Linux
immediately reused **467** after the first mount was removed. The writer
process had exited, and the new RO process was distinct (PID 138 instead
of 47), using the ordinary sberdisk type with cache=off and --read-only.
The harness now checks process lifetime/unmount rather than assuming
monotonic kernel IDs.

No write was replayed. A separately gated verifier checked the original
source hashes against the pre-write receipt, confirmed the writer PID was
absent and the already-running RO PID had the exact expected command, then
read target and backup through that same cold mount. Both matched their
independent source bytes; write-open returned kernel EROFS. It unmounted
that RO filesystem and confirmed the process was terminal. As an orphan
under the idle sleep PID 1 it was a zombie until runtime shutdown, not a
running reader.

```text
V125_REAL_FUSE_TRUNCATE_WRITE_LOCAL_READ_PASS_WAITING_REMOTE_WRITEBACK
V125_REAL_VFS_QUEUE_DRAINED_SDK_REPLACEMENT_COMPLETE
# initial harness exit 1: kernel mount ID reuse assumption
--- PASS: TestV125VerifyRetainedColdROMount (18.09s)
V125_RETAINED_COLD_RO_NEW_BACKUP_BYTES_EROFS_AND_TERMINAL_PASS_NO_WRITE_REPLAY
```

- Available quota: 1,086,988,727,135 → 1,086,988,497,719 bytes. The 229,416
  bytes consumed equal old backup + new target. No cloud deletion occurred.
- Runtime: 2 CPU / 2 GiB, no additional swap, read-only root, persistent
  journal/cache volume; measured cgroup peak 72,921,088 bytes. This includes
  both helper attempts and child processes, not a standalone process RSS.
- All mounts were removed and application processes terminal before stopping
  idle PID 1. Runtime exit 137 was explicit stop, OOMKilled=false; tmpfs JWT
  and temporary RC credentials were discarded. Both cloud versions remain.
- The corrected full writer harness was not rerun to replace the original
  failure with a green result. Vet/cross-build and the GET-only verifier
  cover the harness fix; healthy data-path proof comes from the original
  writeback plus same-fixture cold verification.

Real mid-rename crashes, uncertain-write VFS retry behavior, interrupted
candidate recovery, multi-GB/concurrent workloads, SSO-expiry endurance,
actual Internet NAT, permanent services and general production RW remain
open. The project is experimental pre-v1; important primary data should
not depend on its RW mount.
