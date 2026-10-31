# Real SberDisk RW experiments in Docker Ubuntu — 2026-10-31

**Result: BASIC REAL FUSE READ-WRITE PASSED.**
This does not imply complete production RW readiness.

## Captured HAR protocol

Observed browser HAR confirmed separate hosts:
- `https://apigw.sberdisk.ru/files/create` — POST JSON; 201.
- `https://upload.sberdisk.ru/upload/multisessions` — POST JSON; 200.
- `https://upload.sberdisk.ru/upload/file/{sessionId}` —
  POST multipart/form-data; 200.
- `https://download.sberdisk.ru/download/file/{id}` —
  GET binary; 200.

All fields, data types, and multipart part names are recorded in
`docs/perf/sberdisk-upload-schema-redacted.json`. The browser's upload
content was not retained; no raw HAR, credential or personal filename
was committed.

Folder create request:
`{"filePath":"<parent>","fileName":"<new name>","autoRename":false}`,
response `operationId` plus `payload.message`.

Upload session:
`{"files":[{"id":1,"autoRename":true,"category":"Autoload",
"createsFolders":true,"filePath":"<full file path>",
"fileType":"<MIME>","size":<file bytes>}]}`.
Response `sessions` entries:
`id, sessionId, size, filePath, fileId`.
Multipart: form field `file`, browser file part name `blob`,
`Content-Type` equal to `fileType`, plus form field `path`
containing **the parent directory**, not the complete file path.
Upload response `message`.

## Security isolation and test artifacts

- Test environment: `go-sberdisk-live`, Ubuntu 24.04.5,
  `cpu.max=200000 100000`, `memory.max=2147483648`,
  `memory.swap.max=0`.
- Existing read-only native v6 mount remains at `/mnt/sberdisk`.
- SDK write operations require `SandboxWriter`, restricted to
  one unique root-level `/_go_sberdisk_rwtest_...` namespace,
  with first creation explicitly approved.
- Root is a dedicated test directory. Child folders and test files
  were created, verified and removed; empty test root retained.
- **TLS certificate verification was enabled** in every real
  successful write. Browser JWT kept in the container tmpfs `0600`.
- Production rclone backend `sberdisk` retains its fail-closed
  `ErrReadOnly`. Separate experimental plugin:
  `sberdisk_rw_test`, built from `plugin-rwtest`.

## Successful real cloud tests

1. SDK: create test root and child; upload a 16-KiB random binary;
   download; compare full SHA-256; delete file and child;
   result `SBERDISK_CLOUD_SANDBOX_RW_SMOKE_PASS`.
2. FUSE through experimental plugin v1: create folder, write small
   text fixture, read, verify cloud object using **another rclone
   process** and independent download through the fixed v2
   subpath-aware backend. SHA-256 matched; remove file and folder.
3. FUSE with plugin v2: two **parallel 4-MiB random binary writes**,
   independent cloud-to-local rclone copy and byte-for-byte
   comparison for BOTH files. Elapsed around 13 seconds, including
   cloud readback. All test data removed through FUSE.
   Result `PARALLEL_RW_CLOUD_FUSE_PASS`.
4. FUSE plugin v2: **32-MiB random file** uploaded and
   independently downloaded and compared, about 23 seconds
   including verification. Removed through FUSE.
   `RW_LARGE_EXIT=0`.
5. No OOM or cgroup memory-max events after these tests.
   Final `memory.events`: `oom=0`, `oom_kill=0`,
   `max=0`. The 2-vCPU/2-GiB/swap=0 limit was confirmed
   after the RW mount.

Test scripts:
- `integrations/rclone/testdata/live-rw-fuse-smoke.sh`
- `integrations/rclone/testdata/live-rw-fuse-parallel.sh`
- `integrations/rclone/testdata/live-rw-fuse-large.sh`

The initial independent file check failed because experimental v1
rejected nonempty rclone subpaths; **not due to missing cloud data**.
In version v2, subpaths and file-specific `fs.ErrorIsFile` handling
were corrected and independent downloads succeeded.

## Operational limitations before VPS

- **Overwriting or truncating an existing cloud file is blocked**.
  Server-side versioning/replace/autoRename semantics still need
  study; `Object.Update` intentionally returns an error.
- Rename, move and copy structures are known from HAR, but are not
  enabled in the FUSE RW test plugin yet.
- Upload was only observed as a single-part request; resumable
  multi-part or interrupted >1 GiB upload is unverified.
- Server TLS chain verification was intermittent: a first upload
  attempt failed with `x509: certificate signed by unknown authority`;
  a subsequent independent attempt succeeded without disabling TLS.
  A separate TLS probe also observed verification inconsistency on
  `download.sberdisk.ru`. Must resolve chain/root trust for
  reliable unattended operation, never silently bypass TLS.
- Uploads use the observed unofficial internal web API; formats
  might change, no public compatibility guarantees.
- `vfs-cache-mode=writes` requires free local SSD space for
  temporary writeback; do not infer this supports SQL databases.
- Failures, latency under load, idempotency, write conflicts,
  asynchronous receipt completion and interrupted uploads require
  additional tests before VPS migration.

**VPS deployment remains explicitly blocked.**

## Final staged plugin state (after upload timeout hardening)

A new versioned build `/opt/sberdisk-rwtest-v3` was compiled
with a dedicated upload HTTP transport (`ResponseHeaderTimeout=10m`),
leaving normal JSON read requests on their shorter timeout. It was
mounted only at `/mnt/sberdisk-rw-test` after safely unmounting the
prior experimental v2 mount. The real read-only v6 mount was
not changed.

A distinct real-cloud FUSE acceptance on v3 succeeded:
create a synthetic text file via mounted filesystem, copy it back
via a separate rclone process, compare exact bytes, then remove
file and directory. Result:
`FUSE_CLOUD_RW_V3_INDEPENDENT_READBACK_AND_CLEANUP_PASS`.

For reference, the earlier 2×4 MiB and 32 MiB data-integrity
tests were executed on v2, which has the same upload protocol but
used a shorter HTTP response header timeout.

The empty top-level cloud test root remains available only for
future RW test activities. Production `/mnt/sberdisk` continues in
`fuse.rclone ro`.
