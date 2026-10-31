# SberDisk sandbox RW v10 — unknown upload outcome quarantine

Date: 2026-10-31. **Offline validation only** — no SberDisk cloud writes
in this version, no traffic over the operator's metered mobile network.

## Background

The unofficial upload endpoint `/upload/multisessions` can reserve a
filename even when the client does not receive a definitive completion
response. The original 447.55 MiB FUSE failure demonstrated that a
later session request could return a different basename after
server-side auto-renaming. The v8 strict-name mode uses
`autoRename=false` and refuses unexpected file paths; it was
verified via a real 16 KiB SDK test and 1 MiB FUSE test.

However, after a connection drop during upload, a new independent call
to `SandboxWriter.Upload` could previously create another session for
the same pathname. Because the server's cancellation and session
lookup semantics are not documented or verified, that is unsafe.

## New v10 protections

- `ErrSandboxUploadOutcomeUncertain` is an exported Go sentinel.
- `SandboxWriter` keeps a mutex-protected map of **uncertain
  pathnames** in memory. These are distinct from the existing
  in-flight same-path reservation map.
- Historical v10 behavior quarantined response loss or HTTP 5xx,
  but considered 409 a definitive rejection. **Superseded by v20:**
  409 cannot prove whether an older provider session is still
  reserving the pathname. Current SDK quarantines **all non-200**
  upload-session creation responses, including 409, and retains
  the durable v11+ marker across restarts.
- As soon as the server responds HTTP 200 to session creation,
  **any later failure** (invalid session correlation, multipart
  cancellation, upload HTTP 503, short source, failure to decode
  receipt, or failure to observe the new object) quarantines
  that exact pathname.
- Subsequent `Upload` calls for an uncertain pathname fail
  **before cloud listing or HTTP POST**, even if the subsequent
  caller presents fresh credentials or a new Go context.
- `IsStatus(err, 503)` and `errors.Is(err, context.Canceled)`
  continue working through `errors.Join` wrapping with
  `ErrSandboxUploadOutcomeUncertain`.
- Multipart transport errors do not print sensitive session
  URLs/IDs. For network failure after the session creation request,
  the error message is intentionally sanitized.
- This safeguard never guesses an undocumented resume, abort,
  idempotency, overwrite or atomic-replace endpoint.

## Read-only manual reconciliation

`InspectUncertainUpload(ctx, full, expectedSize)` operates ONLY on
a pathname already quarantined within that writer, and only within
the dedicated sandbox root. It performs `GET /files` listing/lookup,
NOT any upload, delete, retry, or session mutation.

Possible values:
- `not_visible`: filename absent from cloud listing; **this does
  not prove that the server released a reserved upload session**.
- `metadata_matches_unverified_content`: cloud entry exists and
  is a file of the expected size. **No SHA-256/content proof**.
- `metadata_mismatch`: object exists but is a folder or has a
  different byte count.

This operation **never clears the quarantine**. No automatic
`resume`, `retry`, or `clear` operation has been introduced.

## Important limits

This quarantine is **per Go SandboxWriter instance, in memory only**.
It does NOT survive container restart, process restart, or creation
of a new rclone backend instance. It is NOT a distributed lock.
Therefore it is a local safety improvement, not a proof of
exactly-once upload semantics and not a complete crash recovery
solution. A future durable transaction journal would have to be
specified and verified separately.

- Production rclone backend `sberdisk` stays read-only.
- Experimental sandbox `sberdisk_rw_test` has not been mounted for
  this version; old 447.55 MiB VFS cache stays untouched.
- Existing 100,000,000 **decimal byte** limit remains in force.
- `autoRename=false`, creation-only, no overwrite and strict
  sandbox root enforcement remain in force.
- No VPS deployment or credential extraction.

## Tests

New and expanded localhost-only `httptest` fault cases under
`pkg/sberdisk/sandbox_writer_reliability_test.go`:

- Simulated HTTP 503 for session creation: quarantine and no
  repeated request/multipart.
- Simulated lost session-creation TCP response (hijacked socket):
  quarantine, no second session, no upload POST.
- Simulated lost multipart TCP response after session accepted:
  quarantine, no second upload, session ID / auth not logged.
- Cancellation after multipart start: context cancellation still
  identified and a fresh caller context cannot bypass quarantine.
- HTTP 503 after receiving multipart bytes: original status
  preserved, no second send, no response-body leak.
- Read-only reconciliation for absent, matching-size and
  wrong-size metadata; repeated attempts still blocked.
- Prior 100 MB limit, in-flight concurrency rejection, short
  source, no overwrite and cloud namespace checks remain tested.

Stress command:
`go test -race -count=10 -run TestSandbox -timeout=100s ./pkg/sberdisk`

PASS. This file contains no user file names, tokens, or session IDs.

## Remaining production gates

Need verified provider-side session expiration/abort/status protocol,
or a defensible durable journal plus explicit operator resolution.
Need independent bytewise validation of any reported completed file,
interrupted-session expiry tests, and protection against multiple
processes writing the same key. None of these are asserted in v10.
