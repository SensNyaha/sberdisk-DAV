# Recovered root cause for 447.55 MiB VFS writeback — 2026-10-31

## Environment and isolation

- Ubuntu Docker `go-sberdisk-live`: 2 vCPU, 2 GiB RAM,
  swap=0. Production `/mnt/sberdisk` remains read-only.
- Experimental RW mount points ONLY at sandbox root
  `/_go_sberdisk_rwtest_20261031a1b2c3d4`.
- The original 469,287,776-byte synthetic random fixture remains
  in the rclone VFS cache under the dedicated sandbox namespace.
  It is NOT a user file. Raw JWT/cookies have not been printed
  or placed in Git.
- Experimental FUSE is currently **unmounted**.

## Root cause — not the VFS cache max-size limit

The initial run copied 469,287,776 bytes into FUSE local cache,
but the independent cloud listing never showed the file.
After the mount was stopped, the entire 447.55 MiB file
persisted under `/root/.cache/rclone/vfs/rwlab/...`
alongside VFS metadata.

We remounted with **2 GiB VFS cache limit**, no change in payload
or path, and enabled INFO-level logging on the experimental
mount only. At startup rclone requeued the cached file and
immediately failed:

```
vfs cache: queuing for upload in 0s
Failed to copy: upload session correlation mismatch
```

An instrumented Go SDK with secret-free, per-field mismatch
reasons identified `filePath` as the failing field. A second
remount gathered structural information:

```
filePath (sameParent=true sameName=false absolute=true
          inSandbox=true gotLen=69 expectedLen=65)
```

**Confirmed:** the SberDisk upload session response returned the
same parent directory but **a different basename**, four
characters longer. This is consistent with an auto-generated
collision suffix such as ` (1)` under `autoRename=true`, but the
exact suffix is not logged or independently proven.

We deliberately FAIL CLOSED rather than accepting the
renamed path: FUSE must not silently lose the intended filename.
A previously started, unfinished upload session may reserve the
original name. Retries must use fresh unique test paths,
or wait for expiry/cancellation of prior sessions.

Increasing the VFS maximum from 256 MiB to 2 GiB was tested,
but **did not fix** this failure; it was a response-path conflict.

## Direct rclone tests, no FUSE

Added `copyto` and `deletefile` to the minimal test rclone host
without changing the read-only production plugin.

On a FRESH, uniquely named sandbox file:

- **4 MiB direct copyto**: upload accepted, independently downloaded
  with rclone, byte-for-byte comparison PASS, then deleted via
  `deletefile`. `DIRECT_SMALL_V7_EXIT=0`. This shows the
  SDK itself can upload via the native rclone backend.
- **469,287,776-byte direct copyto** from the retained synthetic VFS
  fixture to a DIFFERENT unique filename: actual transfer
  started, without immediate `filePath` mismatch.
  rclone progress showed approximately 41.9 MiB sent in 120 s
  (~345 KiB/s); after 240 s, approximately 64.2 MiB
  (~14%) with instantaneous average ~28.6 KiB/s.
  The upload speed was unstable and far below the user-provided
  browser HAR (~46 s for the whole file).
  The single experimental rclone transfer was safely terminated
  after ~326 seconds (exit 143), NOT marked successful.
  No independent cloud SHA-256 readback was possible. A partial
  server upload session may remain until the provider expires it.

Recorded cgroup memory during direct transfer was ~542 MiB,
with `memory.events` oom=0, oom_kill=0, max=0.
No 2-CPU/2-GiB resource limit was exceeded.

## Hardening and tests

- SDK logs report ONLY mismatch field names or safe structural
  booleans/lengths; never session IDs, file paths, JWTs or names.
- Go race-tested fixture `TestSandboxWriterRejectsServerAutoRenameWithoutTransferringBytes`
  verifies that a renamed `filePath` stops before multipart
  content is transmitted.
- The previously added exact multipart `Content-Length`
  (no chunked transfer) and atomically incremented request
  correlation IDs remain enabled and regression-tested.
- Local 4-MiB test is in `integrations/rclone/testdata/live-rw-direct-v6-small.sh`
  (updated to the v7 host); large direct test in
  `integrations/rclone/testdata/live-rw-direct-v7-large.sh`.

## Cleanup/state

- The 4 MiB direct file was deleted.
- A small diagnostic cloud file was explicitly deleted through
  the scoped `sberdisk_rw_test` backend.
- Dedicated synthetic root/subfolders can remain in cloud;
  avoid deleting or traversing personal paths.
- The old 447.55 MiB local VFS cache was deliberately preserved
  for further diagnosis, **not** claimed to be uploaded.
- Direct large transfer was terminated; no long-running experimental
  upload remains.
- Production `/mnt/sberdisk` remains `fuse.rclone ro`;
  experimental `/mnt/sberdisk-rw-test` is unmounted.
- No migration or deployment to VPS.

## Next validation gates

1. Document/verify provider cancellation/expiry for failed
   sessions and inspect auto-renamed filename behavior when
   `autoRename=false` (only on isolated test data).
2. Compare direct upload throughput from the Docker network
   with the trusted Windows browser, excluding TLS trust,
   proxy, packet-loss and service-side throttling effects.
3. Test 64 MiB first, with a unique name and INFO-level logs.
4. Reattempt a 447.55 MiB FUSE upload with **fresh filename**,
   2 GiB VFS cache, complete upload time budget and independent
   SHA-256 readback, AFTER network throughput is stable.
5. Only after interrupted-upload recovery, write-conflict behavior,
   overwrite semantics, and reliable TLS trust are verified can
   the experimental plugin be considered for VPS.
