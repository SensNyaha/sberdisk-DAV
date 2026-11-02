# v60 — read-only cross-journal quarantine review

Date: 2026-11-02. Status: local Go implementation with SDK loopback
HTTP tests. **No requests were sent to real SberDisk** and production
FUSE remains read-only.

## Purpose

v58 has two independent durable failure barriers:

- Application `<manifest>.pending`: records exact create-only target,
  offset, length, SHA-256 from trusted stage, and original manifest hash
  **before** potentially mutating cloud POST.
- SDK `SandboxWriter` journal: records a path digest, expected size,
  optional source SHA-256 (possibly absent before stream completion) and
  creation time. Its quarantine is separate from the application intent.

A successful read-only v58 `sparse-reconcile` can legitimately clear
the application intent but leave an SDK upload-session quarantine. This
does NOT authorize removal of the SDK marker or a repeated upload.

v60 adds a **diagnostic review** of a currently pending application
stage-upload and the SDK marker for that exact cloud destination.
It does not commit any new part, clear either journal, retry POST,
delete orphan objects or upload bytes.

## CLI

```bash
sberdisk-chunkmerge -mode sparse-review \
  -manifest /private/jobs/movie.json \
  -stage-dir /private/stages/chunk001 \
  -sandbox-root /_go_sberdisk_rwtest_EXAMPLE \
  -journal-dir /private/sdk-journal \
  -token-file /private/token.json \
  -max-ingest-bytes 104857600
```

Unlike `pipeline-status` (local metadata only), `sparse-review`
performs **one authenticated cloud GET and full content hash** after
local checks pass, with an enforced read budget. It does NOT construct
an SDK SandboxWriter and does NOT require `-approve-cloud-writes`.

The output includes only:

- Pending mode/size and whether the trusted local sparse chunk passed
  independent complete SHA-256.
- Aggregate SDK marker count and the exact target's status:
  `recorded_match`, `recorded_unknown_source`,
  `recorded_conflict`, or `not_recorded`.
- Cloud status `verified`, `not_verified` or `not_checked`.
- `manual_review_required=true` **always**.

Raw cloud paths, JWTs, cookies, signed URLs, session IDs and individual
path digests are never included in the classification.

## Safety contract

1. Acquire the manifest OS `.guard`, validate exact pending intent,
   source digest and expected size, and reject wrong modes, stale
   manifest snapshots or cloud objects outside the isolated sandbox.
2. Acquire stage OS `sparse.guard`, verify all local bytes, then
   **retain this guard through SDK journal inspection, cloud GET,
   journal consistency rechecks and reader Close**.
3. Validate every SDK journal marker before examining the target's
   marker; a malformed unrelated marker fails closed.
4. Reject a recorded source SHA-256 or size conflict as
   `recorded_conflict`, without accessing cloud at all.
5. Missing SDK source SHA is `recorded_unknown_source`, not proof of
   original session content. Missing SDK marker is `not_recorded`,
   NOT proof of absent server-side sessions.
6. For consistent or absent SDK markers, independently use the
   **read-only** SDK `Verify` API to check full remote content and
   expected SHA-256. No provider mutation occurs.
7. Recheck application intent, manifest digest, aggregate SDK marker
   count and exact target marker contents after cloud readback.
   Changes fail with `ErrPendingOperation`.
8. Report `verified` as **current remote byte agreement only**.
   This is not evidence of remote immutability or a permission to
   clear upload-session quarantine / automatically retry.
9. No cloud call if the local stage is incomplete/corrupt, the read
   budget is exceeded, or SDK marker content contradicts the intent.
10. On network error, remote absence or mismatched remote digest,
    report `not_verified` while leaving both journals intact.
    Context cancellation returns an error.

All locks coordinate cooperating processes on one Linux host, not
other machines or out-of-band provider changes. SDK marker snapshots
are not a distributed transaction. The current SDK Verify adapter
does not establish provider revision immutability.

## Acceptance coverage

- Matching SDK marker, local stage and remote cloud bytes.
- SDK marker with unknown source hash; still manual review required.
- Conflicting or missing SDK marker, corrupted unrelated marker.
- Missing remote object, corrupted stage, bounded-read refusal,
  missing application intent, stale journal during readback.
- Stage guard held during remote verification and released afterwards.
- Real SberDisk Go SDK talking ONLY to a loopback HTTP mock:
  exactly one GET, zero POST/upload sessions, no journal deletion.
- `go test -race ./...`, tagged offline SDK tests, `go vet ./...`,
  Windows cross-compilation.

## Remaining work

Manual SDK session quarantine disposition still requires operator
review under existing SDK recovery contracts. This feature does
not implement automatic journal release, BitTorrent ingestion, verified
provider-wide locking, large-scale chunk lifecycle automation, or
production writable FUSE.
