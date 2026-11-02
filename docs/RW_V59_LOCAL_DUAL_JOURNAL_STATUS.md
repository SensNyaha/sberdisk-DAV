# v59 — local, non-secret, dual-journal sparse pipeline status

Date: 2026-11-02.
Scope: **offline-only** diagnostics for v56-v58 staging, manifest and
SandboxWriter journal. No provider HTTP operations are used. Production
FUSE remains read-only.

## Why this exists

v58 uses two independent crash barriers:

1. `<manifest>.pending` (application intent): recorded before any POST,
   cleared only after local manifest commit and independent cloud SHA256.
2. SDK SandboxWriter session journal, stored in the private
   `-journal-dir` and keyed by a privacy-preserving path digest.

When a full cloud object is accepted but its HTTP response is lost,
read-only `sparse-reconcile` may safely verify the cloud bytes and
clear the application intent, while the SDK session journal still
requires a *separate* review. The application must never confuse
these two states or erase an SDK marker to make a new upload work.

## New command

```bash
sberdisk-chunkmerge -mode pipeline-status \
  -manifest /private/jobs/movie.json \
  -stage-dir /private/stages/chunk001 \
  -sandbox-root /_go_sberdisk_rwtest_EXAMPLE \
  -journal-dir /private/sdk-journal
```

No `-token-file`, `-approve-cloud-writes`, network connection, or
provider read/write privilege is required.

Output contains:

- `PIPELINE_LOCAL`: manifest verified bytes, remaining bytes,
  number of parts, staged byte count, block count and ready flag
  (ready means the local trusted whole-chunk SHA256 matches).
- `JOURNALS_LOCAL`: whether the application has a pending intent;
  its **mode and size only**, not the target path; aggregate SDK
  pending count, total known bytes, count without source digest,
  number older than an operator-review threshold, and
  `unresolved` indicating any local pending markers.
- A mandatory reminder that empty local journals are NOT proof of
  absent remote provider sessions and are NOT authorization to retry.

All displayed fields avoid JWTs, Authorization cookie, raw cloud paths,
signed URLs, upload-session IDs and individual path hashes.

## Fail-closed semantics

- The function acquires the existing manifest OS `.guard` before
  inspecting manifest and application pending. If another cooperating
  writer is active, status returns `ErrManifestBusy`.
- The stage is checked under its existing `sparse.guard`; complete
  stages are independently SHA256-verified locally.
- SDK quarantine totals are computed via its existing validated local
  `InspectSandboxQuarantineHealth`, including strict marker checks.
  Malformed, unsafe or unreadable markers cause an error.
- The SDK review-age threshold is currently one hour, used only for
  local alert/reporting. **It is NOT a cloud session TTL** and never
  triggers automatic release, removal, retry, or upload.
- Manifest, stage and journal observations are separate snapshots, not
  an atomic distributed transaction. This is a diagnostic aid, not a
  global lock or an assertion that cloud objects have stayed immutable.

## Acceptance

- Empty manifest, incomplete then fully verified sparse stage.
- Both application and SDK journals simultaneously pending.
- SDK marker still pending after a completed application-level
  reconciliation: the report retains `unresolved=true`.
- Corrupt SDK marker is a hard error and cannot be silently skipped.
- Active manifest lock blocks observation.
- Linux CLI smoke with a 8192-byte offline stage and an empty SDK
  journal, no credentials and no network calls.
- Full repository race tests, tagged offline SDK integration, vet and
  Windows cross-compilation must pass before release.

This does not clear quarantine, build a torrent engine, perform live
SberDisk uploads or change production FUSE permissions.
