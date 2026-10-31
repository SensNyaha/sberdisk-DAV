# SberDisk experimental RW v11 — durable upload quarantine

Date: 2026-10-31. **Development and offline mock validation ONLY.**
No SberDisk cloud test performed for v11; no metered-data transfer.

## Problem and guarantee

v10 holds uncertain upload paths in a per-process Go map. A restart
discards that map and might accidentally reserve the same cloud pathname
again. v11 introduces a **local, durable, write-ahead path reservation**
for the experimental RW backend.

- Before any `POST /upload/multisessions`, a file is created using
  `O_CREATE|O_EXCL` in a pre-existing private persistent journal directory.
  The marker contents contain only a schema version; filename is a
  SHA-256 digest of the sandbox root plus destination path.
- The marker file is fsynced, then its parent directory fsynced on Linux
  before upload begins. Competing SDK instances/processes using the same
  journal directory cannot reserve the same path concurrently.
- Lost session-creation response, HTTP 408/429/5xx, bad session receipt,
  multipart interruption, failed final confirmation or process crash all
  leave the marker untouched. Retries from a newly created writer refuse
  the pathname **before GET/POST/source reads**.
- A confirmed upload receipt AND matching cloud size allows removal
  of the marker. This size check is not a bytewise cloud checksum.
- **Superseded by v20:** older v11 code released the marker on HTTP
  409. This was an unsafe, unverified inference about session state.
  Current SDK **retains the marker for 409 and every non-200
  upload-session creation response**. See
  `RW_V20_UNKNOWN_SESSION_CONFLICT_FAIL_CLOSED.md`.
- Read-only `InspectUncertainUpload` now recognizes markers left by an
  earlier process; it never clears a marker or retries upload.
- Removing a pending file is refused. Removing a folder is refused when
  this sandbox's journal directory contains any pending marker.

## Mandatory journal configuration for experimental rclone RW

Provision a **durable local host directory**, owned by the container
service user, with mode `0700`. Bind-mount it into the experimental
Docker container, outside ephemeral container layers and outside the
rclone VFS cache. Ensure it is preserved during rebuilds and restarts.

Example rclone config (illustrative paths only, not deployed):

```ini
[sberdisk_rw_test]
type = sberdisk_rw_test
token_file = /run/sberdisk/token.json
sandbox_root = /_go_sberdisk_rwtest_your_unique_sandbox
journal_dir = /var/lib/go-sberdisk/rw-journal
```

**SDK fail-closed:** the legacy `NewSandboxWriter` may still be used
for non-upload sandbox methods, but its `Upload` refuses all real cloud
POST operations with `ErrSandboxUploadJournalRequired` until a journal
is provided via `NewSandboxWriterWithJournal`. In-package offline mocks
remain explicitly exempt for regression testing.

**Fail-closed:** `sberdisk_rw_test` now refuses to initialize if
`journal_dir` is missing, relative, not a directory or (on Linux)
readable/traversable by group/others. It does not silently fall back
to the v10 in-memory-only path. The standalone cloud test CLI also
requires `-journal-dir` explicitly.

**All processes using the same sandbox root must share this exact
journal directory.** Use a separate directory per sandbox; otherwise
pending markers belonging to another root may conservatively block
folder deletion. A second process writing without this plugin/journal
is NOT protected by the marker protocol.

## Recovery policy

Do not delete `*.pending` markers simply because `GET /files` reports
a missing object: the remote server may still reserve the name. A
listing that matches expected size likewise does not prove content.
No undocumented abort, resume or upload-status endpoint is used.

There is intentionally **no automatic journal clearing** and no
command to force-retry an uncertain path. Manual cloud verification
and provider session-expiry semantics are still missing. An operator
can keep the marker, quarantine that pathname and use a *new, unique*
sandbox destination for later small tests without touching the blocked
name. Do not remove the original cloud object without explicit approval.

A loss of the persistent host volume, deleting markers, a new journal
directory or out-of-band writers defeats this guarantee. On Windows
directory fsync is unavailable in this implementation; Linux is the
target platform for crash durability. This is not a distributed
transaction system or guaranteed exactly-once cloud write.

## Test coverage

Local `httptest` cases cover:
1. 503 leaves a marker; a fresh writer refuses POST/GET; read-only
   inspection cannot release the marker.
2. Simulated crash after write-ahead reservation and before POST.
3. Historical v11 test asserted 409 could release the marker;
   **replaced in v20** by a restart test proving 409 retains it
   and blocks all later uploads before HTTP.
4. Complete mock file upload releases marker after cloud visibility;
   subsequent overwrite remains refused.
5. Two independent writers racing the same filename: only one can POST.
6. Journal directory private-permission and missing-directory gates.
7. Folder deletion blocked while an uncertain child is quarantined.
8. Existing cancellation, transport-failure, short-reader and 100 MB
   tests remain in the regression suite.

Commands, in offline Docker copy of the source:
```sh
GOPROXY=off GOSUMDB=off go test -race -count=10 -run TestSandbox -timeout=100s ./pkg/sberdisk
GOPROXY=off GOSUMDB=off go test -race ./...
GOPROXY=off GOSUMDB=off go vet ./...
```

The 100,000,000 byte single-file cap remains; no upload of the older
447.55 MiB fixture is permitted. Production RO mount and VPS untouched.

## Remaining release blockers

- Provider-side abort/status/session expiry contract unknown.
- Cloud object content isn't independently verified on recovery.
- Real cloud restart/failure test not yet performed.
- No automatic safe overwrite, in-place POSIX writes, or resume.
- A shared persistent journal volume is REQUIRED for all experimental
  RW writers; not a replacement for server-side idempotency.
- No claim of production-safe RW / POSIX-compliant remote filesystem.
