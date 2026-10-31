# v21 — local quarantine inventory and operational alerts

No SberDisk HTTP requests, credentials, pending marker writes or
automatic upload retries. This version exposes aggregate **local**
pending upload health for a monitoring service on a 2 vCPU/2 GiB VPS.

## The new SDK API

`InspectSandboxQuarantineHealth(root, journalDir, now, reviewAge, maxPending)`
scans existing private journal markers and returns:

- `pendingTotal`: number of pending quarantine markers.
- `pendingBytesKnown`: sum of known pending sizes, no file bodies read.
- `legacyV1`: legacy markers with no recorded source size.
- `missingSourceSha256`: markers without an original source digest.
- `unknownAge`: markers without a timestamp.
- `futureTimestamp`: marker timestamps after the supplied UTC now.
- `overReviewAge`: markers older than a configurable human review
  interval, **NOT an upload-session expiration time**.
- `alert`: alert if count exceeds maxPending or any record requires
  review due to age, missing timestamp, legacy schema, or future clock.

Corrupt markers fail the entire inventory call closed, rather than
being silently skipped. The function **never clears, rewrites, or
retries** any pending upload. It never contacts SberDisk.

## CLI for monitoring

`integrations/rclone/cmd/sberdisk-rwhealth`

Example (local journal only, no token required):

```sh
sberdisk-rwhealth \
  -sandbox-root '/_go_sberdisk_rwtest_EXACT_UNIQUE_ROOT' \
  -journal-dir /persistent/sberdisk/journal \
  -review-after 24h -max-pending 0 -format json

sberdisk-rwhealth \
  -sandbox-root '/_go_sberdisk_rwtest_EXACT_UNIQUE_ROOT' \
  -journal-dir /persistent/sberdisk/journal \
  -review-after 24h -max-pending 0 -format prometheus
```

Metrics names are static and contain no cloud path, bearer token,
cookie, URL, session ID or individual path hash:

```text
sberdisk_rw_quarantine_pending_total
sberdisk_rw_quarantine_pending_bytes_known
sberdisk_rw_quarantine_legacy_v1
sberdisk_rw_quarantine_missing_source_sha256
sberdisk_rw_quarantine_review_age_exceeded
sberdisk_rw_quarantine_unknown_age
sberdisk_rw_quarantine_future_timestamp
sberdisk_rw_quarantine_alert
```

The optional `-exit-on-alert` returns a nonzero exit status after
printing the snapshot so it can be used by cron/systemd monitoring.
The tool is read-only. No new server deployment was made.

## Acceptance

SDK unit tests cover empty journal, v1+v2 combined inventory,
old markers, nonexistent digest, missing source checksums, clock
skew, input validation, corrupt pending markers and no marker
deletion. The CLI tests both JSON and text metrics.

The acceptance script `scripts/test_v21_quarantine_health.ps1`
can mount a retained v18/v22 isolated FUSE test journal volume
**read-only** into a `--network none` container. It verifies
there is still exactly one pending 1 MiB quarantine record,
flags it for review, and does not alter the evidence.

## Safety

An alert is not a reason to clear a pending marker; a 1000-day-old
marker still does not prove server upload-session expiration.
The operator must still resolve session state through verified
provider semantics and explicit authorization. No destructive
recovery CLI is supplied.
