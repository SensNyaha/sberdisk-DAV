# v94 — pinned SDK loopback proof + guarded SberDisk FUSE backend

Date: 2026-11-03.

## Result and security boundary

The existing chunkfs SberDiskAdapter was exercised against the **real SDK
HTTP protocol implementation** through an isolated in-process HTTPS mock.
Go tests map only the three official HTTPS hostnames into an ephemeral
local TLS test server using a test-private DialContext. No requests can
escape to public Internet from this test fixture. Test-only
InsecureSkipVerify is used solely for the mock server's self-signed
certificate; no insecure-TLS option is exposed in the FUSE application.

**No writes or deletes were sent to the real SberDisk account.**
Existing read-only rclone remains unchanged.

The CLI now has an explicit opt-in \`-backend sberdisk\` behind strict
guards. The default remains the v90–v92 offline emulator.

## What was verified

\`TestV94PinnedSDKLoopbackChunkFinalGC\` does all of:

1. Instantiate the production official-host SDK client and the
   \`NewSandboxWriterWithJournal\` persistent upload-session writer.
2. Redirect SDK connections only to the local HTTPS mock while preserving
   expected Origin, Language and Authorization cookie headers.
3. Perform random-offset writes through \`chunkfs.Volume\` using the
   **SberDiskAdapter**, causing the normal SDK multipart session and file
   upload requests with accurate Content-Length.
4. Independently download/verify immutable cloud-emulator chunks.
5. Stream one ordinary final object, independently verify full SHA256
   and size, and perform separately journaled chunk GC using the normal
   SDK deletion API and independent GETs.
6. Close and reopen the volume; range-read the entire final object.
7. Ensure the SDK upload-session journal has no pending markers and
   the mock contains exactly one final object.

Observed result: **15 SDK uploads, 14 SDK deletes and one 49,169-byte
verified normal final object**. All tests run with Go race detection.

The first version of the mock mistakenly serialized all HTTP requests
under one mutex. Streaming the final file required GETs to read its
source chunks, causing an artificial deadlock. The mock now releases
its metadata lock while consuming the incoming multipart stream.
This change reproduces the concurrency that the real cloud adapter
requires and the full loopback test passes.

## Guarded cloud mode

The **only** newly supported live mode is a named, existing
\`/_go_sberdisk_rwtest_<unique>\` sandbox under the account root.

A production-capable mount requires all of:

- \`-backend sberdisk -multi\`, with no \`-offline-cloud\` argument;
- \`-sandbox-root\` for that exact top-level test directory;
- an existing private Linux \`-state\` directory (mode 0700), separate
  from the SDK journal and token file;
- a separate existing private \`-sdk-journal-dir\` (mode 0700);
- an existing regular \`-token-file\` (mode 0600) with Authorization
  cookie JSON; credentials are read on demand but never printed;
- \`-approve-live-writes\` for mounting a writable sandbox or
  finalizing a real object;
- \`-approve-live-cleanup\` **and** \`-approve-chunk-delete\` for actual
  source-chunk deletion. Writing permission alone cannot trigger GC;
- \`-max-live-file-bytes\` no larger than **100,000,000 decimal bytes**.

The SDK uses official HTTPS endpoints with TLS verification enabled by
default, no unreviewed insecure skip-verify option, and disallows HTTP
redirect forwarding of account cookies. At startup the selected
top-level sandbox must be independently verified with an authenticated
read-only GET as an existing folder. It is never auto-created.

\`tree.json\` now persistently binds each namespace to its backend
type AND storage scope (an offline-emulator root directory or the exact
SberDisk sandbox). Reusing a state directory against a different
backend, emulator root or live sandbox fails closed. Previously
persisted v91/v92 offline-only trees remain backward-compatible with
offline mode, but cannot be silently promoted to live mode.

The single-file \`chunkfs.Volume\` enforces \`MaxSizeBytes\` on both
WriteAt and Truncate, including reopening any existing oversized
state. Live namespace constructors pass the decimal 100 MB limit to
every newly created or reopened file volume.

A live namespace also reserves at least **2 GiB** of actual local
filesystem free space plus staging overhead before accepting
additional dirty writes; this is separate from the existing per-file
and aggregate staging payload limits. The current admission estimate
is conservative but is not a substitute for full physical quota and
filesystem metadata accounting.

FUSE \`statfs\` no longer returns the go-fuse default zero available
blocks. In offline mode it reports local filesystem statistics;
in live guarded mode it provides a conservative configured per-file
test ceiling, not an invented server/account capacity figure.

## Command shape (NOT executed against real cloud)

The example below is only a reference for a separately approved,
disposable sandbox test. No real account authorization is conveyed
merely by this document.

\`\`\`sh
# Prepare state/SDK journal as distinct private directories yourself.
# Token file must be a regular mode-0600 JSON file.
# Supply an already existing sandbox; the command never creates it.
/tmp/chunkfuse-v94 \
  -backend sberdisk -multi \
  -mountpoint /mnt/sberdisk-test \
  -state /private/chunkfs-state \
  -sdk-journal-dir /private/sdk-session-journal \
  -token-file /private/token.json \
  -sandbox-root /_go_sberdisk_rwtest_UNIQUE1234 \
  -block-bytes 262144 \
  -stage-max-bytes 1048576 \
  -total-stage-max-bytes 67108864 \
  -max-live-file-bytes 100000000 \
  -approve-live-writes
\`\`\`

After unmounting, a separate \`-action finalize\` must receive a
trusted expected file size, SHA256, and \`-confirm-client-complete\`.
It also requires \`-approve-live-writes\`. A subsequent
\`-action cleanup\` requires both independent deletion approvals.
Read-only recovery has separate actions \`recover-final\` and
\`recover-cleanup\`, with no automatic duplicate mutating request.

## Test evidence and reproduction

\`\`\`sh
cd /project
go test -race -count=1 -run TestV94PinnedSDKLoopbackChunkFinalGC -v ./pkg/chunkfs
go test -race -count=1 ./...
go vet ./...
cd integrations/chunkfuse
GOMODCACHE=/go/pkg/mod GOPROXY=off GOSUMDB=off go test -race -count=1 ./...
GOMODCACHE=/go/pkg/mod GOPROXY=off GOSUMDB=off go build -o /tmp/chunkfuse-v94 .
sh testdata/v90_offline_random_fuse.sh
sh testdata/v91_offline_multifile_fuse.sh
sh testdata/v92_offline_final_publish_gc.sh
\`\`\`

Checks include rejected unsafe paths, bad sandbox names, absent
approvals, an unprotected token file, cross-sandbox journal reuse,
WriteAt/Truncate beyond 100 MB, local disk-free headroom and live
backend fail-closed behavior. All are offline tests.

## Still blocked before a production release

1. No real SberDisk cloud-backed chunk FUSE session has been executed;
   the new guarded command is staged but unverified against real
   provider streaming/range semantics or quotas.
2. For now live test files are capped at 100,000,000 bytes.
   The actual provider maximum for one ordinary final object is not
   known. Browser JS limit near 9.77 GiB may not equal backend limit.
3. \`/files/delete\` may move chunks to the cloud trash rather than
   purge them permanently; **cloud quota reclamation is unverified**.
   Do not claim source chunks have been permanently removed from the
   SberDisk account.
4. No real qBittorrent or Transmission app binary was available
   inside the offline Ubuntu development container. POSIX behavior is
   tested with deterministic random-offset Go probes and genuine
   kernel FUSE only; a real client acceptance test remains.
5. SDK metadata/range latency and excessive read-modify-upload
   amplification have not been benchmarked against live networking.
   Physical metadata/temporary-file accounting and persistent
   per-session transfer quotas need further engineering.
6. The known cloud upload session uncertainty protocol requires
   manual read-only reconciliation before any repeat; no blind retry
   can be made safe without further provider-side guarantees.

No real cloud upload, deletion, trash purge, provider-side compose or
torrent-peer network traffic was run in v94.
