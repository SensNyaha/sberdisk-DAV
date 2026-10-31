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
Journal records only source bytes consumed by the client, not a proof
of what the remote server acknowledged.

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
