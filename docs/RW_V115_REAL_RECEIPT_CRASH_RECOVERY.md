# v115 — real upload receipt loss, SIGKILL and read-only recovery

Date: 2026-11-16 (the private journal timestamps are UTC).
This adds two SDK corrections and evidence for one precisely controlled
crash boundary. Full v1 and arbitrary interrupted-upload recovery remain open.

## Corrections

Previously, `SandboxWriter.Upload` persisted its source SHA-256 only after
the HTTP send returned. A process killed while awaiting the receipt could
leave a durable pending reservation without the already-consumed source
digest. The producer now fsyncs that digest after copying the complete
declared source and **before sending the trailing multipart fields/boundary**.
The HTTP response, cloud visibility and success checks still happen later.
A source digest is evidence of local input, not evidence of remote success;
no error or content match clears quarantine or authorizes another POST.

The real test then found another defect: `GET /files` reports `filePath`
as the **parent directory**, whereas upload-session responses use the full
destination path. The recovery verifier incorrectly required a full path
and returned `metadata_mismatch` before downloading the correct object.
The verifier now checks the exact basename and accepts that requested
parent; legacy empty/full-path representations remain compatible. It still
rejects unrelated parents, changed IDs, changed revisions and wrong sizes.
The same check covers metadata refresh after an expired download URL.

## Actual crash and investigation

`pkg/sberdisk/sandbox_receipt_crash_live_test.go` is Linux-only, skips by
default, and requires separate live-test/write opt-ins. It reserves a new
exact v115 disposable root and an exclusive private state directory. It
creates/fsyncs an independent **256-KiB (262,144-byte)** random fixture and
receipt before uploading. It never resets an existing run or deletes files.

Only the test wraps the SDK's original verified-TLS upload transport.
There is no proxy, TLS interception, certificate bypass or production fault
option. The wrapper allows at most one session POST and one multipart POST.
After the actual provider returns HTTP 200 and a complete valid receipt,
the wrapper checks the already-durable source digest and fsyncs a private
crash-boundary receipt containing only safe observations. It then sends
**SIGKILL to its own helper process**, before returning the HTTP response
to `Upload`. The parent checks the exact SIGKILL wait status and receipt;
timeout alone is never counted as a crash.

The first parent run established that boundary, then **failed** its fresh
process readback with `metadata_mismatch` (31.25 seconds overall). Read-only
diagnosis confirmed: positive ID, correct name/size, `filePath == parent`.
No session/multipart POST was replayed. After correcting the path check,
only the verify helper was run against the **same file, fixture and journal**.
That new process passed in **15.21 seconds**:

```text
V115_REAL_PROVIDER_200_RECEIPT_WITHHELD_SELF_SIGKILL_CONFIRMED
# Initial read-only phase failed; investigate/fix without re-uploading.
V115_FRESH_PROCESS_REMOTE_SHA256_NO_POST_QUARANTINE_RETAINED_PASS
--- PASS: TestV115RealProviderReceiptSIGKILL (15.21s)
PASS
```

The latter PASS is the resumed **verify phase**, not a claim that the first
uninterrupted parent run passed. Its durable `verification.json` records:

- 262,144 bytes verified, six GET requests and zero upload requests.
- Remote SHA-256 matched both the pending journal's original source hash
  and a separately rehashed local fixture.
- Pending marker unchanged byte-for-byte before/after verification.
- Duplicate `Upload` calls rejected before network/source access, including
  after a content match. The transport separately refused non-GET recovery.

Fixture SHA-256:
`2520b1e72aa0a9f92f164e308e361c3c979882f6d0be291cf57c7529674766a5`.

The original version-2 pending record still contains that source hash and
expected size. It is intentionally retained, not rewritten as success.
The actual provider got exactly one session POST and one multipart POST.
This is an ordinary SDK object, not a chunkfs final or a FUSE recovery test.

## Quota, runtime and regression

Independent read-only quota probes with normal TLS validation showed:

| Measurement | Bytes |
| --- | ---: |
| Available before (v114 closing checkpoint) | 1,087,146,673,289 |
| Available after | 1,087,146,411,145 |
| Difference / retained fixture | 262,144 |
| Trash, before and after | 115,956,433 |

The dedicated runtime used 2 vCPU, 2 GiB RAM, zero swap and a read-only
root filesystem. Its measured cgroup peak was **23,494,656 bytes** for
this small non-race live scenario. This does not bound arbitrary workloads.
Only the existing service JWT entered a private 0600 tmpfs file; no SSO
profile was transferred. No credentials, session URLs or response bodies
were printed. TLS validation stayed enabled. After confirming no test
writer remained, the runtime was stopped; the persistent named data volume,
fixture, crash receipt, verification receipt and pending marker were kept.
No cloud object, old uncertain state or Trash object was deleted.

Offline regression passed:

- Full root `go test -race`, `go vet` and Windows CLI cross-build.
- Full chunkfuse module race/vet with actual kernel FUSE and stock
  Transmission against loopback fixtures after the producer correction.
- Ordinary/experimental rclone backend race/vet after both corrections.
- New receipt-wait test checks that the source digest is durable before a
  response exists; malformed receipts/restart cannot replay POST.
- Short source and journal-persistence failure tests retain quarantine,
  record no trusted digest and do not complete multipart framing.
- Recovery tests use actual parent-style metadata and reject unrelated
  initial parents and a parent change during remote readback, alongside
  existing ID/revision/content mismatch cases.

## Scope still unproven

This demonstrates loss of a **successful receipt before SDK observation**.
It does not demonstrate a killed multipart body half-way through transfer,
lost session-creation response, real pending-FUSE recovery, or cancellation
of an unknown server session. Quarantine still requires operator review;
content equality does not prove that every server-side session expired.
Real Transmission crash/resume, multi-GB/concurrent live workloads, source
pruning/final-only FUSE reads, automatic SSO/NAT acceptance and ordinary
rclone RW remain open. Do not replay this upload to make the original
parent test green; use retained state and read-only inspection.
