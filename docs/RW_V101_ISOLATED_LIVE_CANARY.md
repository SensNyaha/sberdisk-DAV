# v101 — isolated cloud canary: random writes → verified final → separately gated GC

Date: 2026-11-03. **Implemented and fully exercised against localhost HTTPS mocks.**
Actual SberDisk mutation has **NOT** been performed in v101.

## Goal

Provide a single narrowly scoped, reproducible acceptance test for the actual
SberDisk provider without mounting any real user folder, downloading torrents,
creating an account-wide folder or automatically deleting prior cloud objects.

The canary runs **only inside an existing dedicated
`/_go_sberdisk_rwtest_<unique>` test sandbox**. Real provider credentials
are never embedded in source, tests, flags or logs. The Linux CLI uses the
existing verified-TLS official-host SDK and the previously implemented
sandbox writer's durable upload-session journal.

## New actions (Linux chunkfuse, `-backend sberdisk -multi`)

- `-action canary-write`: requires `-approve-live-writes`.
  Accepts `-canary-id v101<8..24 lowercase letters/digits>`;
  default `-canary-bytes 2097152` (2 MiB); allowed range 1..8 MiB
  and must also satisfy `-max-live-file-bytes`.
  Exclusively creates `<state>/canary-<id>` with a durable fixture receipt;
  existing IDs/paths fail closed, including failed or interrupted runs.
  Produces deterministic non-sensitive test data (SHA256-derived), random
  block order and an overwrite after `fsync` to create a retired
  immutable generation. It checks local logical readback, streams a
  normal final object and independently reads/verifies that whole object.
  **NO CLOUD DELETE** occurs in this action. Source chunks are left
  available for separate inspection and cleanup approval.
- `-action canary-check`: read-only with respect to cloud mutations.
  Reopens private journals, requires a committed verified final receipt,
  performs independent remote SHA256/size readback, then checks logical
  range reads. It can run before and after cleanup.
- `-action canary-cleanup`: requires both
  `-approve-live-cleanup` AND `-approve-chunk-delete`.
  Reconfirms final-object SHA256 before invoking the existing journaled
  per-object `GarbageCollect` with independent absence checks.
  It removes **only** active and retired immutable block objects of
  the one named canary VolumeID. Cloud trash purging is NOT attempted.
  Post-GC logical range reads must still match the independent fixture.
- `-action canary-recover-final`: read-only reconciliation after an
  uncertain final multipart POST; verifies an already-existing final
  object, never retries upload.
- `-action canary-recover-cleanup`: read-only reconciliation after
  a potentially committed DELETE with a lost response. It checks
  chunk absence but does NOT issue a duplicate DELETE.

Each action acquires the existing namespace-independent volume lock and
the same durable v99 TransferBudget ledger (default 500 MB, absolute max
1,000,000,000 decimal admitted application payload bytes). The ledger
is pinned to the exact sandbox and cannot be reset by a restart. Size
maxima are also enforced by the underlying cloud adapter.

The initial state directory entry is fsynced before writing the
canary manifest and before any cloud POST. Re-running the same test ID
never blindly repeats an uncertain upload, even if the previous process
was killed after creating the local receipt.

## Separately approved Linux runbook (NOT EXECUTED IN THIS STAGE)

Provide authentication to the Linux process using an **authorized**
operator-managed private path: a regular 0600 JSON file. Do not paste
the Authorization cookie into ChatGPT, command-line arguments, a script,
a project source file, Git, logs or a shared Docker image. Do not
attempt to bypass credential access restrictions.

Create a NEW empty private state directory and a separate private
SDK upload journal directory, both mode 0700. Use a single already
existing dedicated cloud test sandbox, independently confirmed by
read-only account queries. Pick a new one-off canary ID.

The commands below are illustrative. Replace ALL placeholders before
use. They DO NOT themselves authorize a test.

```sh
B=/usr/local/bin/chunkfuse
STATE=/private/v101-state
JOURNAL=/private/v101-sdk-journal
TOKEN=/operator-private/token.json
ROOT=/_go_sberdisk_rwtest_UNIQUE1234
ID=v101fresh12345678

# READ ONLY, without approvals. Verify root and account quota first.
"$B" -backend sberdisk -multi -action preflight \
 -state "$STATE" -sdk-journal-dir "$JOURNAL" \
 -token-file "$TOKEN" -sandbox-root "$ROOT" \
 -max-live-file-bytes 100000000

# 2 MiB NEW disposable file, uploads are explicitly authorized.
"$B" -backend sberdisk -multi -action canary-write \
 -state "$STATE" -sdk-journal-dir "$JOURNAL" \
 -token-file "$TOKEN" -sandbox-root "$ROOT" \
 -canary-id "$ID" -canary-bytes 2097152 \
 -block-bytes 262144 -stage-max-bytes 1048576 \
 -max-live-file-bytes 100000000 \
 -max-live-transfer-bytes 100000000 \
 -approve-live-writes

# READ ONLY verification; must use identical scope/budget/block flags.
"$B" -backend sberdisk -multi -action canary-check \
 -state "$STATE" -sdk-journal-dir "$JOURNAL" \
 -token-file "$TOKEN" -sandbox-root "$ROOT" \
 -canary-id "$ID" -block-bytes 262144 \
 -max-live-file-bytes 100000000 \
 -max-live-transfer-bytes 100000000

# Explicit, separately authorized deletion of THIS canary's chunks.
# Do not run if cloud output is uncertain or final verification failed.
"$B" -backend sberdisk -multi -action canary-cleanup \
 -state "$STATE" -sdk-journal-dir "$JOURNAL" \
 -token-file "$TOKEN" -sandbox-root "$ROOT" \
 -canary-id "$ID" -block-bytes 262144 \
 -max-live-file-bytes 100000000 \
 -max-live-transfer-bytes 100000000 \
 -approve-live-cleanup -approve-chunk-delete
```

If a cloud POST/DELETE response is lost, do not rerun
`canary-write`. Use the separate read-only recovery action for the
specific pending type; if the object is still missing/present, stop
and inspect the local SDK session journal and provider state.

## Verified by automated tests

`integrations/chunkfuse/canary_test.go`:
- Production SDK over a pinned localhost HTTPS emulator; a 2-MiB
  sparse and overwritten canary is assembled as one ordinary file.
- Remote source chunks are still present immediately after write.
  Post-final cleanup leaves exactly one ordinary final object.
- Final content remains byte-exact after restart and after all
  canary source chunks are gone.
- No SDK upload-session markers remain pending.
- Captured: **34 SDK uploads, 33 SDK deletes, one 2,097,152-byte
  final object, 35,848,192 pessimistic reserved payload bytes**.
- Invalid IDs/sizes/commands cannot create or mutate cloud state.

`integrations/chunkfuse/canary_fault_test.go`:
- Final POST succeeds server-side, but response is lost: no repeated
  final POST; `canary-recover-final` reads and commits verified output.
- One source DELETE succeeds server-side but response is lost:
  no repeated DELETE; `canary-recover-cleanup` checks absence and
  cleanup resumes safely.
- An exhausted cloud transfer budget stops further cloud writes and
  quarantines the immutable PUT intent. The same ID cannot start again;
  the budget persists across restart.

`backend_live_test.go`:
- Independent approvals are mandatory for canary write and cleanup.
- Check/reconciliation actions require no cloud mutation approvals.

## What remains unverified

- Actual 2-MiB canary over REAL SberDisk HTTPS (live credentials could
  not be safely provisioned inside the separate network-enabled
  container in the earlier v100 investigation).
- Real provider throttling, eventual consistency, signed URL lifetime,
  206-range behavior, clock/timeout sensitivity and limits for large
  single ordinary output objects.
- Effect of `/files/delete` on the account trash: a successful
  deletion may mean move-to-trash, not immediate permanent erasure or
  quota reclamation.
- Full live torrent download into the cloud mount on the
  final 2-vCPU/2-GiB RAM/40-GiB SSD VPS.

All v101 code changes are backwards-compatible with the default
offline-only FUSE mode. The existing production RO rclone mount is
not modified.
