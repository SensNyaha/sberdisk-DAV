# v48 — full real-cloud rclone experimental RW acceptance PASS

Date: 2026-11-02. Evidence: operator's v43nov2026a5 console output
for sandbox `/_go_sberdisk_rwtest_v43nov2026unique02`.
This is a **real provider** run, not a mock test.

## Actual acceptance results

The test isolated a Docker container with a token copied from the
operator's read-only Windows bind to container tmpfs (0600).
The SDK subtest created the unique sandbox, a test subfolder,
uploaded a 16 KiB binary fixture, downloaded it back, compared
SHA-256 and deleted the fixture/subfolder:
`SBERDISK_CLOUD_SANDBOX_RW_SMOKE_PASS`.

The separately loaded Go rclone plugin
`sberdisk_rw_test` then completed ALL of these real-cloud steps:

1. `rclone mkdir` alpha and beta; independent cloud directory
   listing confirmed both names.
2. `rclone copyto` local random 256 KiB file to
   `alpha/source.bin`; download via plugin and byte-for-byte
   `cmp` against original: PASS.
3. `rclone moveto` source to `alpha/renamed.bin` (same directory);
   independent plugin download and byte comparison: PASS.
4. `rclone copyto` alpha/renamed.bin to beta/renamed.bin;
   independent plugin download and byte comparison: PASS.
5. `rclone moveto` beta/renamed.bin to root/renamed.bin;
   independent plugin download and byte comparison: PASS.
6. `rclone deletefile` root/renamed.bin and alpha/renamed.bin;
   `rclone rmdir` alpha and beta: PASS.
7. Script printed:
   `V43_LIVE_RCLONE_PLUGIN_RW_CYCLE_PASS` and
   `V43_MANUAL_ISOLATED_LIVE_PROVIDER_PLUGIN_RW_PASS`.

The script uses `cmp` for the 256 KiB plugin tests, which proves
byte equality, not a separately calculated SHA-256 digest;
the SDK smoke independently verified SHA-256.

## Read-only post-run checks performed by assistant

- Docker volume `sberdisk-v43nov2026a5-journal`: zero files.
- Docker volume `sberdisk-v43nov2026a5-cache`: zero files.
- The sandbox root `unique02` exists in the live read-only
  FUSE mount and has **zero entries** at inspection time.
- The production mount remains `fuse.rclone ro`.

The test intentionally retains an empty sandbox root.
No production write configuration or user data was changed.

## Honest scope

This is a fully passed end-to-end *sandbox-only, small-file*
RW test through the out-of-tree rclone plugin. It confirms file
creation, readback, rename, copy, move and removal behavior at
the user-visible CLI level. The code implements native rclone
`fs.Copier` and `fs.Mover`; this test did not capture the HTTP
POST trace, so it does not independently prove which internal
copy path was selected for each operation.

No claim is made that the experimental backend implements
general-purpose POSIX/NFS write semantics, concurrent updates,
overwrite existing file, large-file resumability, multi-TB
native upload or production RW readiness.

The repeated `no overview data found` startup diagnostics are
nonblocking metadata warnings from plugin/backend description
registration, not failed RW operations. Fix separately.

The previous a4 sandbox root `unique01` may still contain
disposable test artifacts and must not be silently deleted
without a separate scoped reconciliation/approval.

## Recommended next engineering gates

1. Isolated FUSE RW `cp/mv/rm` on small disposable files, plus
   negative overwrite/symlink/cross-root tests.
2. One explicit HTTP request audit proving native server-side
   copy and move rather than fallback through the VPS.
3. Provider-tested >100 MB streaming upload and cancellation /
   uncertain-result recovery, with controlled bandwidth and a
   disposable test object.
4. Investigate user-facing error messages on plugin discovery;
   document and automate authentication refresh behavior.
5. Implement streaming chunk compaction as a standalone
   feature; preserve standard rclone `fs.Fs` compatibility.

## Integrity

This report is derived from the supplied terminal log and a
separate read-only inspection of local evidence and the FUSE
mount. No secrets or signed download URLs were recorded.
