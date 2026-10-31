# SberDisk strict-name sandbox RW, mobile-data guard — 2026-10-31

## Confirmed live cloud behavior

An observed browser HAR used `autoRename=true` on upload sessions.
Repeated uploads after an interrupted session can yield a different
`sessions[].filePath` than requested, even when the destination file
does not yet appear in `GET /files`. The older 447.55 MiB test was
blocked because the API returned a different basename in the same
directory (four more characters).

For experimental cloud sandbox writes, the SDK now sends
`autoRename=false` to demand strict filename preservation. The
response is still validated against the complete requested path.
**Do not silently accept another name.**

A live smoke test performed once in the dedicated sandbox:

- **16 KiB** binary via direct Go SDK, `autoRename=false`.
- Create session, send multipart, wait for metadata, independently
  download and compare SHA-256, delete test file/subfolder.
- Outcome: `SBERDISK_CLOUD_SANDBOX_RW_SMOKE_PASS`;
  `STRICT_NAME_LIVE_EXIT=0`; about 13 seconds.

A separate *real FUSE* smoke test using plugin v8:

- 1 MiB random binary, isolated VFS cache and new test folder.
- Copy through `/mnt/sberdisk-rw-test`, confirm cloud listing
  with a separate rclone process, independent cloud-to-local
  download and exact byte-by-byte comparison, remove file/folder.
- Outcome: `STRICT_NAME_FUSE_1MIB_INDEPENDENT_CLOUD_READBACK_PASS`,
  `STRICT_NAME_FUSE_1MIB_CLEANUP_PASS`,
  `STRICT_V8_FUSE_EXIT=0` (approximately 20 seconds).
- No files beyond the user's 100 MB cap were generated or sent.
- Experimental FUSE was unmounted. Production
  `/mnt/sberdisk` still `fuse.rclone ro`;
  `SBERDISK_HEALTH_OK`; cgroup `oom=0` and `oom_kill=0`.
- The historical 447.55 MiB cached file was left untouched
  in its separate local VFS cache, not requeued or retransmitted.

## Safety and regression guards

`SandboxWriter.Upload` now enforces
`SandboxMaxUploadBytes = 100_000_000` **decimal bytes**. Oversized
files are rejected immediately, before any HTTP, session creation
or source read. The cap applies to every experimental cloud
sandbox writer including rclone FUSE. It does not modify the
read-only production backend.

Offline race tests:

- `TestSandboxMobile100MBHardCapNoNetworkIO`: oversized input
  causes `ErrSandboxUploadTooLarge`, zero HTTP requests.
- `TestSandboxUploadSessionConflictSinglePOSTNoFileTransfer`:
  a simulated 409 session creation produces exactly one POST
  and zero multipart POSTs; credentials and response body do
  not enter the error string.
- `TestSandboxWriterRejectsServerAutoRenameWithoutTransferringBytes`
  verifies the fail-closed path check.
- Existing multipart `Content-Length`, correct session correlation,
  sandbox scoping, create/read/download/delete and negative
  validation tests remain passing.

## Remaining limitations before any VPS release

- Reliable behavior of interrupted uploads and server-side
  reservation expiry not established.
- Existing file overwrite and atomic replacement NOT supported;
  `Object.Update` intentionally refuses to overwrite.
- API endpoints are unofficial; TLS chain verification has
  intermittently failed on some servers (not bypassed here).
- Sustained RW traffic and true multi-GB upload are not validated.
  The previously failed 447.55 MiB test is STILL a failure,
  not reclassified as success by these 16 KiB / 1 MiB tests.
- Current mobile network: keep tests tiny. NEVER send files
  larger than 100 MB while the operator has this constraint.

Test source: `integrations/rclone/testdata/live-rw-fuse-strict-v8-1m.sh`.
