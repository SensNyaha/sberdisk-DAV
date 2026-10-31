# Experimental SberDisk RW v19 — read-only candidate evidence

Date: 2026-10-31. **No real SberDisk upload and no automatic
quarantine release.** Production `/mnt/sberdisk` and the VPS remain
unchanged. All acceptance traffic used 127.0.0.1 HTTP mock servers.

## Gap closed since v18

A crash or lost response during `POST /upload/multisessions` can
happen BEFORE the SDK has read any file payload. The pre-session
journal still contains a durable `.pending` marker and the expected
size, but `SourceSHA256` is empty. The earlier
`InspectUncertainUploadVerified` was unable to do an exact
content comparison in that situation.

Meanwhile, the actual Linux FUSE test in v18 proved the original
1 MiB source data survived in the rclone VFS disk cache across
container deletion/recreation. v19 can use this **local candidate**
to calculate SHA-256, compare it to read-only remote content, and
produce a non-secret evidence record.

**Caution:** the VFS cache file is only a *candidate*. Without
a matching source digest recorded at the time of the first upload,
an equal candidate/cloud digest does NOT prove which bytes were
included in the original remote upload session. Even a full match
does NOT prove server-side session expiry/cancellation and does
NOT permit automatic resubmission.

## New SDK API

`SandboxWriter.InspectUncertainUploadWithCandidate(ctx, full, reader)`
returns `UploadCandidateReview`:

- `pending`: existing v2 journal metadata (digest only, no raw path).
- `candidateStatus`: `candidate_origin_unproven`,
  `candidate_matches_recorded_source_sha256`,
  `candidate_size_mismatch`, or
  `candidate_conflicts_with_journal_sha256`.
- `candidateSize` and `candidateSha256`: local source evidence.
- `cloud`: optional existing read-only verification status;
  only populated after local size and digest checks pass.
- `quarantineRetained` and `manualReviewRequired`: must remain true
  on every successful report.

Safety rules:

1. Validate sandbox scope, existing private v2 journal entry and
   known source size. Reject unknown v1 sizes; max is still 100 MB.
2. Hash only `expectedSize+1` local bytes; a size or recorded-digest
   mismatch returns a local status **before any remote GET**.
3. When a usable local candidate exists, reuse the established
   SDK remote metadata GET, bounded streaming download, SHA-256
   and identity/revision re-check. It never invokes a POST.
4. Re-read the journal afterward and fail if another actor
   changed or removed the marker.
5. NEVER delete the marker, update its checksum, retry an upload,
   cancel a session or mutate a cloud object.

`InspectUncertainUploadVerified` retains its original semantics;
both methods share one common read-only internal verification
implementation. The existing recovery regression tests still pass.

## New operator CLI

`integrations/rclone/cmd/sberdisk-rwreview` is read-only and
requires explicit `-read-cloud`, a private token file, and
a local cached candidate file. The candidate must be a regular,
non-symlink file strictly inside `<vfs-cache-dir>/vfs/` (NOT
`vfsMeta/`), and the journal and VFS cache directories must pass
the storage preflight. No file paths, JWTs, signed URLs or cookies
are printed in the JSON result.

Example for operator-controlled read-only verification (DO NOT
use for background automated marker cleanup):

```sh
cd integrations/rclone
go run ./cmd/sberdisk-rwreview \
  -sandbox-root '/_go_sberdisk_rwtest_EXACT_UNIQUE_ROOT' \
  -journal-dir /persist/sberdisk/journal \
  -vfs-cache-dir /persist/sberdisk/cache \
  -path '/_go_sberdisk_rwtest_EXACT_UNIQUE_ROOT/filename.bin' \
  -candidate-file '/persist/sberdisk/cache/vfs/REMOTE_NAME/ROOT/filename.bin' \
  -token-file /run/sberdisk/token.json \
  -max-download-bytes 4194304 \
  -read-cloud
```

The example paths are placeholders. This command was NOT run
against live cloud credentials during v19. The default readback
budget is only 4 MiB; larger candidate reviews require a deliberate
explicit limit, up to the SDK hard cap of 100 MB.

## Offline acceptance on retained v18 FUSE evidence

A separate build-tagged binary:
`integrations/rclone/cmd/sberdisk-v19-review-lab` must be
built with `-tags sberdisk_offline_lab`. It uses the real,
unaltered v18 `a5` journal and 1 MiB FUSE cache fixture in
**read-only Docker volume mounts**. The container uses
`--network none`, 2 vCPU / 2 GiB, no JWT and no FUSE device.

Reproduction script:
`scripts/test_v19_readonly_evidence.ps1`.

| Remote HTTP mock behavior | Verification | POSTs | Marker |
|---|---|---:|---|
| Same 1 MiB content | `content_sha256_verified` | 0 | Retained |
| File absent | `not_visible` | 0 | Retained |
| Remote bytes differ | `content_mismatch` | 0 | Retained |
| Object ID changes during download | `object_changed_during_readback` | 0 | Retained |

All four scenarios **PASS**. Candidate provenance is correctly
reported as `candidate_origin_unproven` (initial session-creation
failure prevented journal source SHA-256). The original v18
`.pending` marker and event log were byte-for-byte identical
before and after review.

SDK tests also cover candidate too short/long, a candidate
conflicting with a recorded source SHA-256, a candidate whose
digest agrees with the journal, and legacy v1 markers. All
untrusted or inconsistent candidate cases fail closed without
any remote GET. After every mock review, a new SDK writer still
refuses another upload for the same filename before network.

## Manual decision protocol (NO automatic release)

1. Preserve the journal marker and VFS cache data; record the
   privacy-preserving `pathDigest`, timestamp, size and hashes.
2. Inspect the cached file and object using read-only operations.
   An absent remote file **does not** prove an accepted server-side
   session was cancelled or expired.
3. If remote bytes match, treat it as candidate-based evidence
   only; verify authoritative provider-side session state and
   upload ownership independently before any consequential action.
4. If bytes mismatch, revision changes, original hash is missing,
   or provider state is unknown, leave the marker and pending VFS
   data untouched. Do not retry the same path.
5. This version provides NO command to clear a marker or change
   an existing object. Continue only with a different explicitly
   authorized, unique sandbox path when appropriate.

## Still not production RW

Real SberDisk session expiration, status, abort, idempotency
and atomic replace semantics remain unverified. Host power-loss
durability and large-scale/concurrent VFS restart races also
need separate acceptance. A matching digest is not sufficient
evidence to safely resume a cloud upload or host mutable
database data on the FUSE mount.
