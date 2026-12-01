# Experimental SberDisk RW v12 — read-only recovery diagnostics

2026-10-31. **Offline validation only**. No SberDisk cloud writes,
no intentional dropped live sessions, no VPS deployment or live remount.

## Implementation

v11 used an opaque hashed filename with a short v1 marker string.
v12 writes a JSON v2 marker *before session creation*, fsynced with
the parent directory. Each entry holds:
- schema version 2, existing salted-by-sandbox (not secret HMAC)
  SHA-256 digest of the full cloud path (the pathname itself is NOT saved);
- expected byte size (max 100,000,000 decimal bytes);
- creation UTC timestamp;
- source SHA-256, only when the entire source was read from the
  streaming uploader successfully.

After the multipart stream finishes, the SHA-256 is atomically
recorded by writing, fsyncing and renaming a private 0600 temp
file over the existing marker. If this update or any other step
crashes, the original `.pending` marker persists and blocks retries.
No JWT, raw path, user file bytes, session ID, signed download URL
or cookie is stored in the journal.

Legacy v11 markers (`sberdisk-sandbox-pending-v1`) are recognized,
remain quarantined and report unknown size/checksum. They are NEVER
silently upgraded with guessed metadata. An invalid or truncated
marker is an explicit error and cannot be overwritten by a new
upload (O_EXCL protection).

## Read-only recovery

### 2026-12-01 writer-free commands

`sberdisk-rwinspect` and `sberdisk-rwreview` use the verified-TLS
GET-only SDK client. Their SDK entry points check the download cap
against the same pending record used for the proof, and re-read that
record before issuing a successful report. The verification reads
at most the expected length plus one byte to detect excess data.
All pending records and ownership receipts stay in place.

The prepared version 4 regression proved a matching body through GET,
checked the unchanged original marker and rejected a different marker
installed during readback. The over-limit controls did not reach
local candidate input or HTTP. Full SDK race passed in 52.645s,
full rclone race and vet passed, and both CLI programs built.
Focused ChunkFUSE recovery race and vet passed. The one-CPU,
network-isolated test container recorded zero memory events.
The built Linux inspector inventoried a local version 4 marker and
refused a three-byte read limit for that four-byte marker before
credential use. Its local marker bytes stayed identical.

### Inspection outcomes

`InspectUncertainUploadVerified(ctx, full)`:
1. Checks the marker exists and its expected size is safe.
2. Reads cloud file metadata using GET /files.
3. Returns `not_visible` if missing; this does NOT release a
   server-reserved upload session.
4. Returns `metadata_mismatch` for a folder, unexpected ID/path
   or wrong size.
5. Returns `source_checksum_unavailable` for v11 records or
   a failed/incomplete source stream; no content proof is claimed.
6. If SHA-256 exists and metadata matches, independently streams
   at most expectedSize+1 bytes using the existing GET download.
   SHA-256 and exact size must match to return
   `content_sha256_verified`.
7. Returns `content_mismatch` for altered, truncated or
   overlong downloads. Signed download URL 401/403 is refreshed
   with a single read-only metadata lookup, checking the object ID.

**Even verified content never clears the quarantine.** This does not
prove that the provider released the upload session or that
automatic retry would be safe. No undocumented session APIs used.

Current writers can also record `multipartAcknowledged` after reading
a complete successful multipart response. The flag is written and
synced in the same pending marker before the first visibility GET.
Existing markers remain readable and bind their previous fields. A
marker without this flag leaves the response boundary unproven.
Ownership still requires the separate exact provider-ID receipt.

Single-path inspection now checks that the pending marker is a private
regular file and that the opened file matches the directory entry.
Linux rejects a symlink or group/other access before any provider
request. The existing journal formats and missing-marker result are
preserved.

The regression reproduced one GET for each invalid marker on the prior
SDK. Both cases now cause zero requests and preserve the marker. SDK and
rclone race and vet passed. The focused FUSE race passed in 22.088s,
including the multipart response SIGKILL cuts, cold recovery after
multipart HTTP 502 and the stock automatic lifecycle. ChunkFUSE vet and
the CLI build passed with zero cgroup memory events.

## Operator CLI

The separate `sberdisk-rwinspect` command is read-only, and
cannot clear markers or upload/delete/rename cloud files.

Offline inventory (never performs network activity):

```sh
sberdisk-rwinspect -sandbox-root /_go_sberdisk_rwtest_UNIQUE \
  -journal-dir /var/lib/go-sberdisk/rw-journal
```

Look up one already known cloud path (path not echoed):

```sh
sberdisk-rwinspect -sandbox-root /_go_sberdisk_rwtest_UNIQUE \
  -journal-dir /var/lib/go-sberdisk/rw-journal \
  -path /_go_sberdisk_rwtest_UNIQUE/cycle/file.bin
```

Explicit opt-in cloud **READ** (no mutation). By default refuses
to download an object larger than 4 MiB:

```sh
sberdisk-rwinspect -sandbox-root /_go_sberdisk_rwtest_UNIQUE \
  -journal-dir /var/lib/go-sberdisk/rw-journal \
  -path /_go_sberdisk_rwtest_UNIQUE/cycle/file.bin \
  -token-file /run/sberdisk/token.json -read-cloud \
  -max-download-bytes 4194304
```

Increasing `-max-download-bytes` beyond 100,000,000 is refused.
Only enable read-cloud on an explicit sandbox pathname and when
metered network volume is acceptable. Credentials are not printed.
A missing checksum returns diagnostics without downloading.

## Testing

- `go test -race -count=10 -run TestSandbox ./pkg/sberdisk`
- `go test -race ./...`
- `go vet ./...`
- `integrations/rclone`: tests and vet of `backendrw`,
  `cmd/sberdisk-rwtest`, `cmd/sberdisk-rwinspect`

Mock tests cover marker v1 compatibility and v2 metadata,
privacy, HTTP 503 after full-body multipart, restart quarantine,
read-only GET counting (no POST), byte-verified GET, altered
content, truncated response, wrong metadata, missing object,
missing source hash and corrupt marker. Actual cloud readback
and a real rclone FUSE restart are **not yet validated for v12**.

## Outstanding limitations

- Journal identifies records by SHA-256 of known paths, not by
  reconstructable cloud filenames. This protects plaintext file
  names, but operators must provide the original path for targeted
  reconciliation.
- The local digest can be missing if source transfer failed early.
  The CLI does not invent it or silently fall back to size-only proof.
- No automatic session expiry/abort/retry/overwrite.
- Durable local journal MUST persist on a private host-mounted volume.
- Production SberDisk backend and /mnt/sberdisk remain read-only.
- The 447.55 MiB artifact is never sent in v12.
