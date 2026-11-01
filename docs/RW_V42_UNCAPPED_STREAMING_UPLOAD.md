# v42 — removal of arbitrary 100 MB upload limit

Date: 2026-11-01. Explicit operator request: remove the previous
100,000,000 decimal-byte hard cap. No VPS deployment or real
SberDisk large-file upload performed.

## Scope

The experimental `SandboxWriter.Upload` no longer rejects files
solely for exceeding 100 MB. Both in-memory and on-disk quarantine
records accept nonnegative `int64` sizes; upload reconciliation
and read-only recovery no longer reject valid records over 100 MB.

The pre-session validator computes the exact multipart framing
and rejects only an unrepresentable HTTP `Content-Length`
(`size + multipart overhead > MaxInt64`) before any HTTP request,
reader consumption or journal mutation. A single multipart
boundary is reused for validation and actual `io.Pipe` streaming.

The source is consumed by bounded `io.CopyN` into an HTTP pipe;
it is **not** read in full into RAM or a local temporary file.
Readback/reconciliation also hashes via streaming; a saturating
`uploadSizePlusOne` avoids signed overflow at `MaxInt64`.

The read-only `sberdisk-rwinspect` and `sberdisk-rwreview`
commands retain their default 4 MiB download safety budget,
but `-max-download-bytes` is operator-configurable without
the previous 100 MB upper bound. Their timeout remains 5 min;
changing it would be a separate operational decision.

## Automated offline evidence

1. A 256 MiB declared upload reaches the **mock** session
   endpoint with the exact size, then receives HTTP 409.
   No source bytes are consumed and the unknown-outcome
   quarantine still blocks a second attempt.
2. The local HTTP multipart server receives a full **128 MiB**
   streaming file generated on demand without a local
   file or a `bytes.Repeat`-allocated input. Both ends
   calculate SHA-256 independently. The test verifies
   exact multipart `Content-Length` and that chunked
   Transfer-Encoding is not used.
3. An 8 GiB pending size persists in the durable journal and
   replay of the same path is still refused.
4. An `int64` Content-Length overflow is rejected before
   any network traffic or file reader access.
5. Existing crash quarantine, strict file names,
   no-overwrite, error handling and production RO tests
   continue to run under `go test -race`.

## Important limits that remain

- The SberDisk consumer upload service's maximum real
  object size is **not** established; this is an SDK policy
  change, not proof that the provider accepts a huge file.
- Multipart upload and session outcome still have no
  verified resumability, cancellation or server-side
  append/concat contracts.
- The experimental RW backend is sandbox-only and must
  not mutate personal paths.
- The existing `go-sberdisk-live` remains a separate,
  read-only FUSE mount.
- Older experiment scripts with real high-volume traffic
  retain explicit opt-in guards. Removing an SDK file
  size ceiling must not silently launch costly cloud tests.

Historical documents from v8–v27 describe the behavior
at that time. This document supersedes their stated
current SDK hard cap without rewriting the audit trail.
