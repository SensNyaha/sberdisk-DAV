# Caller-bound upload provenance — 2026-11-18

Ordinary final paths will not contain a VolumeID. A matching path, provider
ID, size and SHA alone cannot prove that a particular Volume published that
object. The SDK now supplies the durable caller binding required by the
[ordinary publication contract](ORDINARY_PUBLICATION_PLAN.md). Volume route,
namespace format, completion and GC integration remained the next block at
this SDK checkpoint; the primitive does not complete P0-01 or production acceptance.

Subsequent work implemented the
[immutable Volume route/owner-aware adapter foundation](ORDINARY_PUBLICATION_VOLUME.md)
with real two-file publication and separate GET-only proof. Namespace,
completion/GC and default new-layout integration remain open.

`SandboxWriter.UploadOwnedFor` requires a journal and an opaque lowercase
SHA-256 caller context. It persists pending-upload format3, including that
context, before any upload POST. After the entire source is consumed its
checksum is persisted before multipart completion, as in the existing writer.
After confirmed provider metadata, an exclusive, fsynced owned-upload receipt
format2 retains the context, path digest, exact provider ID, size and source
SHA before pending release or success. Neither record contains raw paths,
payload, upload sessions or credentials. The context is an integrity binding,
not mutation/deletion authorization; callers must not use secret material.

`ReadSandboxOwnedUploadFor` performs bounded local receipt inspection and
requires format2 with the exact caller context. Matching legacy receipts are
never promoted, inferred from cloud contents or rebound to another caller.
The existing `Upload`/`UploadOwned` APIs retain their previous pending2 and
owned1 formats. Empty optional fields preserve legacy JSON. Mixed versions,
invalid/uppercase digests and unknown versions fail closed. Older SDK pending
decoders refuse format3; old strict receipt decoders refuse format2. Generic
content inspection can observe an uncertain upload but cannot create an owner
receipt or clear quarantine. The legacy candidate-adoption helper refuses
the new pending format.

## Concurrent pending-marker reads on Windows — 2026-12-07

The upload journal now serializes marker creation, reads, atomic replacement
and release within one SDK process. This makes local journal readers close
their handles before the atomic replacement starts. The update remains
write-temp, fsync, atomic rename, directory-sync; it does not fall back to
deleting the old marker before rename. A separate process that holds a marker
open can still make Windows reject replacement. That failure keeps the old
pending marker and quarantines the upload; cross-process journal access is
not claimed as supported.

Windows retries transient `ERROR_ACCESS_DENIED`/sharing violations for a
bounded 140 ms before returning an error. Persistent external handles still
fail closed. The focused inspection, concurrent-reader, persistent-handle and
early-multipart-response tests passed five repetitions on Windows with
`TEMP`/`TMP` directed to a writable workspace; `go vet ./pkg/sberdisk`
passed. A Linux/amd64 SDK test binary was cross-compiled (SHA-256
`e586cb4b5fc5d0b325b8f295d6154957eb5b07a2669607bb6b0195f4ec9fd5bf`). The
Windows sandbox's default temp path denied some file operations, and a
20-repeat run had intermittent `testing.TempDir` cleanup errors after the
assertions. These are retained as local test-environment limits. Full Linux
`pkg/sberdisk` and `pkg/chunkfs` suites passed on the VPS under
`PrivateNetwork`, 1 CPU/2 GiB and no swap; no credentials or provider API were
available. The complete ChunkFUSE run found one unrelated stale expectation
in the maximum ordinary completion pass-time test; it was corrected to the
implementation's 16-hour saturation at the 4 GiB publication ceiling, and
the focused test passed on VPS. A subsequent full ChunkFUSE rerun stalled in
`TestCompletionStockTransmissionSDKKernelFUSE` after both jobs published
their finals; the Go dump retained the main test goroutine waiting for the
subtest but could not capture the active FUSE goroutine. The same test had
passed in the preceding full run and passed again by itself in 9.45 seconds.
Full ChunkFUSE acceptance remains open; see `docs/VPS_KERNEL_PREFLIGHT.md`
for the terminal evidence and limits.
An experimental test that held a separate marker handle across replacement
failed with Windows `Access is denied`, even when that handle requested delete
sharing; the durable regression now verifies that this leaves the old marker
intact and succeeds after the handle closes. The focused Windows checks are a
dedicated CI job; its hosted result is pending.

No cloud request schema, endpoint, TLS validation, overwrite rule or POST
retry behavior changed. A lost session/multipart response or local receipt
failure retains the original pending3 record. A new writer, including one
with a different context, cannot repeat that upload. Fresh independent
cloud integrity/reference proofs remain necessary before source deletion.

## Real observations and retained failures

All runs used separate disposable SDK scopes with verified production TLS,
bounded requests and 4096-byte content, without deletion or purge. The main
torrent volume, including its ledger, remained byte-identical: cumulative
39,498,671/75,000,000 bytes and1479 operations, without reset.

1. Initial canary FAIL9.18s: the test guard incorrectly allowed session POST
   only on the API host, whereas the existing SDK uses `upload.sberdisk.ru`.
   It rejected the request before delegation; the writer conservatively kept
   pending3 without a source SHA. Separate readonly-volume GET-only review
   PASS6.67s proved the folders exist, file absent and original quarantine
   unchanged. Its initial tmpfs `docker cp` export failed; the same completed
   result was exported through exact-path `docker exec cat`, without replay.
2. Corrected-host canary FAIL24.55s after confirmed upload/owner receipt:
   the test's independent reader called the ID download endpoint, which
   returned422. The production adapter already prefers the metadata download
   URL. Separate GET-only review using that URL PASS13.08s, with exact file
   ID/4096 bytes/SHA, caller match, foreign caller refusal, pending0 and all
   original local bytes unchanged. The original writer actor remains FAIL.
3. A fresh, one-use canary using the corrected ordinary SDK reader passed
   uninterrupted in30.78s (host30.95s). Exactly four POSTs created root,
   output folder, upload session and multipart object. Pending3 was observed
   before the upload POSTs; receipt2 and independent 4096-byte whole-content
   read passed, foreign caller was refused and receipt bytes stayed unchanged.
   Writer guard observed12 API/upload requests, no rejected route, pending0.
   This is a new fixture, not an upload replay or recovery of either failure.

Every helper was terminal before exact idle runtime stop; all runtimes exited
without OOM and discarded their tmpfs JWT. Healthy peak memory was17,420,288
bytes. Exact private roots, IDs, policy inputs and runtime artifacts remain
ignored under `dist/upload-owner-*`; no credentials or runtime files are
committed. Both confirmed canary files and the initial pending marker remain
retained. This is not Volume/namespace ordinary-layout or real crash proof.

## Validation and test-owner lifetime

Full root race/vet passed601 named tests/8 gated skips; native rclone
race/vet passed57/2. Subsequent guard, GET-review and lost-response test-only
changes passed focused race1.135s and SDK vet. Coverage includes context
durability before POST, matching legacy refusal, receipt collision, applied
upload with lost response, fresh-writer no replay, invalid input/privacy and
mixed codec refusal. The production SDK code was unchanged after the full
root baseline. The final real helper was separately built and vetted.

The initial full chunkfuse race run retained FAIL632.739s (333 passes/49
gated skips): the offline stock launcher sent its buffered terminal result
before deferred `TransferBudget.Close`, racing the cold reader's lock.
Both rotated and retained test launchers now close that budget before sending
terminal status and include close errors. Production mount behavior is
unchanged. Three stock single/multichunk/retired-allowance race scenarios then
passed40.819s without sleep/retry around reopen. The final full chunkfuse
race passed558.283s (host560.69s),334 named passes/49 gated skips; vet and
current production CLI build passed. The failed full-run log remains
separate from this final run. No production source changed after the full
root/rclone baselines; subsequent SDK edits only added/corrected tests.
