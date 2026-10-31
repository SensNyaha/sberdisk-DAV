# Experimental SberDisk RW v13 — crash safety and readback stability

Date: 2026-10-31. Scope: SDK fault injection and read-only cloud preflight.
**No new SberDisk upload was performed in v13.** No cloud deletion.
VPS and production read-only plugin remain unchanged.

## OS process termination during session creation

Added `pkg/sberdisk/sandbox_upload_crash_test.go` to test an actual
Linux process crash, not merely a canceled Go context:

1. A separate child process starts uploading a synthetic 1 MiB buffer
   through the experimental SDK against local HTTP `httptest.Server`.
2. The mock confirms receipt of the first
   `POST /upload/multisessions`, then deliberately withholds a response.
3. The parent kills the child process with `SIGKILL`.
4. A newly instantiated writer loads the SAME private persistent
   journal directory and observes the pending 1 MiB reservation.
5. A second upload to the same key is rejected before reading its
   source, before GET and before POST.
6. Read-only reconciliation reports missing object but does not
   clear the marker or permit a second session request.

The parent mock counts requests: session POST=1, multipart POST=0,
GET pre-check=1 (the explicit recovery inspection adds one GET).
The process is killed as part of the test. The original mock request
cannot prove whether a real provider would have reserved the filename.

The crash test passed repeatedly under Go `-race` and was included
in the broader regression suite. This is an **offline, genuine OS-process
death** test, not a live server-session expiration test.

## Independent recovery download hardening

`InspectUncertainUploadVerified` now:
- closes the downloaded response body and observes a close error;
- performs a second GET metadata lookup **after** exact-size SHA-256
  validation;
- checks the cloud object ID, size, path and (when provided) change/
  creation timestamps against the pre-download metadata;
- returns `object_changed_during_readback` for a replaced, deleted,
  or revision-changed object instead of claiming a stable match.

Tests use a local mock that changes object ID, revision or availability
between the first and second GET; no cloud writes are made. This
reduces false verification, but does not offer true atomic snapshots.

## Native experimental plugin

A matching Go 1.26.10 / rclone v1.75.2 pair was compiled:
- separate `sberdisk_rw_test` Go plugin;
- matching out-of-tree rclone host.

The experimental pair was staged in the existing Docker Ubuntu live
container at `/opt/sberdisk-rwtest-v13` without replacing production
files. A separate config `/tmp/sberdisk-rwlab-v13.conf` points at the
existing isolated test root and a fresh private journal directory.
TLS verification is **enabled**. A read-only `rclone lsf` against the
sandbox root returned its known test directories successfully.

Attempt to start a new experimental FUSE mount was blocked by the
execution environment. It was **not retried through a workaround**.
Therefore no real v13 FUSE upload, remount, independent cloud byte
comparison or deletion took place. No FUSE restart test may be claimed.

The temporary journal directory used for staging is in the existing
container filesystem, **NOT a proven persistent Docker host bind mount**.
Never call that configuration production-durable across container
recreation. The mount should not be enabled for normal use.

## Safety envelope and remaining gates

- Single test-file hard limit: **100,000,000 bytes**.
- Mobile-network preference: 1–4 MiB; no legacy 447.55 MiB upload.
- Production mount: `/mnt/sberdisk` remains `fuse.rclone ro`.
- Experimental `/mnt/sberdisk-rw-test` was not mounted in v13.
- No auto retry, overwrite, session abort or marker clearance.
- Cloud session expiry/status semantics remain undocumented.
- No actual live interrupted-session test yet.
- To test FUSE on a later authorized run, use an explicitly
  disposable folder and a persistent host-mounted journal, and
  independently verify data before cleanup.
