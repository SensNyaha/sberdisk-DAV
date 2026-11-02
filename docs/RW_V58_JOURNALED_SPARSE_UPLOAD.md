# v58 — journaled sparse-stage upload and read-only reconciliation

Date: 2026-11-02.
Scope: new Go upload bridge + persisted intent + explicit CLI opt-in,
reconciliation, offline SDK tests including an aborted HTTP response.
**All validation occurred offline. No real SberDisk upload, download, or
mutation was performed during development. Production FUSE remains RO.**

## What v58 adds

v56 assembled a chunk from out-of-order local blocks, and v57 exposed
an independently verified streaming reader without a second full-sized
SSD spool. v58 joins that reader to the preexisting SDK
`SandboxWriter`, but only in an explicitly approved **test sandbox**.

One logical chunk is uploaded per invocation. The package does not
automatically retry, delete orphan files, skip local validation,
or upgrade ordinary read-only rclone clients to a writable mode.

The CLI adds:

- `sparse-upload`: explicit cloud mutation, requiring
  `-approve-cloud-writes`, `-manifest`, `-stage-dir`,
  `-chunk-path`, `-sandbox-root`, `-token-file`, and a persistent
  private `-journal-dir` for the SDK writer. Do not invoke this command
  on live cloud until separately authorized and validated.
- `sparse-reconcile`: **read-only recovery** with `-manifest`,
  `-stage-dir`, `-chunk-path` not needed, `-sandbox-root`, and
  `-token-file`. It constructs no SandboxWriter and requires no
  `-approve-cloud-writes` option.
- `plan` now emits the warning for an unresolved `.pending` even
  if the manifest still has zero parts.

The default `-max-ingest-bytes` is 100 MiB per object. Real cloud
traffic greater than 100 MB was NOT exercised.

## Durable mutation protocol

1. Acquire the manifest's stable, nonblocking OS `.guard`.
2. Require no existing `<manifest>.pending`; load and validate the
   current manifest.
3. Open the v57 `SparseVerifiedReader`, obtaining the stage's own
   OS lock and independently confirming complete trusted local SHA256.
4. Validate the exact create-only destination inside a unique
   `/_go_sberdisk_rwtest_...` sandbox; reject duplicate IDs, overlapping
   ranges and out-of-bounds source sizes.
5. Persist a new, create-only `<manifest>.pending` with
   `mode=stage-upload`, destination path, offset, size, trusted SHA256
   and SHA256 of the current manifest. File mode is 0600 and both file
   and directory are fsynced **before any cloud POST is attempted**.
6. Call the existing SDK `SandboxWriter.Upload`. The SDK independently
   maintains its own persistent upload-session journal; it performs
   create-only session work and streaming multipart upload.
7. Require BOTH successful `Upload` and successful reader `Close`
   before treating the local stream as complete. A crash or failed
   upload result leaves the `.pending` barrier in place.
8. Download and independently hash the entire remote target via
   `Store.Verify` (no upload retry). Only a matching remote content
   SHA256/size authorizes a manifest update.
9. Recheck original manifest digest and exact pending intent while the
   same manifest OS lock is held. Save the augmented manifest atomically
   and fsync it; remove pending only once `CompleteIntent` verifies
   the exact newly committed cloud object.

Original local blocks and other remote parts are never removed.

## Recovery after an ambiguous upload

Do **NOT** rerun `sparse-upload` while a pending marker exists. The
server might already have the full object despite a lost HTTP response.

Use `sparse-reconcile`, which:

- Locks the manifest and rechecks its original digest and pending mode.
- Requires the same complete local sparse stage with matching
  offset, size and trusted SHA256.
- Rehashes all local bytes without cloud writes.
- Performs ONE independent read-only GET/SHA256 verification against
  the pending cloud target.
- Atomically commits the verified object to the manifest and clears the
  application-level pending barrier only after those checks pass.

If the object is missing, corrupted, the local stage is gone, limits are
exceeded or network reads fail, the marker and original manifest remain
unchanged. No automatic retry or deletion is permitted.

If a process dies after `SaveAtomic` but before deleting pending, the
existing `recover-committed` mode can release a matching already
committed stage-upload intent **without cloud access**.

**Two journals exist:** v58's `<manifest>.pending` is the application
integrity barrier; SDK `SandboxWriter` also has a persistent session
quarantine. Even after `sparse-reconcile` clears the application
barrier, the SDK upload journal may still have a pending session.
Its disposition requires the SDK's separately reviewed recovery
procedure. Never erase it manually or treat the absence of the
application pending file as proof that the SDK journal is clear.

## Boundaries

- Only the Linux private local metadata filesystem is accepted for
  the full safety workflow. Windows NTFS ACL guarantees are NOT
  security-validated; compiling a Windows binary is not acceptance.
- The OS stage and manifest locks coordinate cooperating processes on
  ONE host; they are not cloud-wide or distributed locks.
- An operator must explicitly select the unique sandbox, exact target
  and durable journal. The CLI's `-approve-cloud-writes` flag is
  mandatory for `sparse-upload`.
- Credentials used for read-only reconciliation still carry ordinary
  provider privileges; *the adapter*, not the credential, enforces
  no-mutation behavior.
- This is an experimental per-chunk upload bridge, **not** automatic
  torrent ingestion, BitTorrent piece authentication, provider-side
  append, unrestricted writable FUSE or confirmed large-file merging.

## Offline tests

- Unit: successful upload and independent readback; ambiguous response;
  duplicate POST quarantine across fresh calls; missing or corrupted
  remote target; failed independent verification; resource limit,
  malformed target, incomplete stage, stale/uncertain manifest; post-save
  crash recovery; compaction recovery mode refusing stage-upload.
- Hard process exit: a subprocess writes a full mock remote object,
  exits before saving the new manifest and without releasing locks;
  parent recovers via a read-only verification, with no reupload.
- Actual SDK loopback HTTP: successful journaled upload with one session,
  one multipart POST, one independent GET; a server accepting the entire
  multipart object and then deliberately dropping the response; the
  subsequent new call makes NO second POST and read-only reconciliation
  commits exactly once.
- All test uploads were to a 127.0.0.1 HTTP emulator or local mock
  filesystem. No live provider requests were sent.
