# v20 — Unknown upload-session lifecycle: HTTP 409 is NOT cancellation proof

Date: 2026-10-31. Strictly offline SDK contract hardening.

## Finding

The live SberDisk upload API session-status, expiry, abort and
idempotency semantics have not been observed or documented in
sufficient detail. Existing SDK previously treated HTTP 409 from
`POST /upload/multisessions` as a *definitive* refusal of
session creation and released its private durable journal marker.

**That inference is not defensible.** A 409 can indicate that an
older accepted session already reserves the same cloud pathname,
even if the file is currently not visible via GET. Releasing the
marker could permit a second POST for the same pathname after
container recreation. Neither an absent object nor time elapsed
proves provider-side session expiration.

## Correction

In `pkg/sberdisk/sandbox_writer.go` any non-200 reply from
`POST /upload/multisessions`, **including 409**, is classified
as `ErrSandboxUploadOutcomeUncertain` and the durable marker
is retained. The status is still available via
`IsStatus(err, 409)` for read-only diagnostics; raw response
bodies, paths, tokens and session IDs are not forwarded.

The SDK now conservatively handles 400, 401, 403, 404, 408,
409, 412, 422, 425, 429, and 5xx alike for *this session POST*.
This does not mean those HTTP statuses have the same general
semantics elsewhere. It means the provider-specific session
creation result remains unproven.

A confirmed successful multipart upload followed by matching
remote metadata can still release its own journal marker as
before. The v20 change affects only uncertain upload-session
responses and avoids inferring idempotency or cancellation.

## Acceptance

`TestV20SessionStatusMatrixFailClosedAcrossRestart` uses
14 localhost-only HTTP mock responses. For each:
1. A private v2 marker is committed before the initial POST.
2. Exactly one session POST receives the specified HTTP status.
3. Three separately created SDK writers attempt the same pathname.
4. All three attempts are rejected before any new HTTP GET/POST.
5. The marker is retained; raw server body never leaks.

`TestV20OldJournalMarkerDoesNotMeanSessionExpired` ensures
a marker dated **2019-01-01** still prevents new requests in
2026. Time alone is a *review/alert trigger*, never a session
expiration or quarantine-release trigger.

v22 separately exercises actual Linux FUSE remount and VFS
writeback with a synthetic HTTP 409, on a newly isolated
loopback-only backend. No real cloud session was created.

## Still unknown

- SberDisk server session cancellation, expiry and status APIs.
- Whether same-path upload creation is idempotent across retries.
- Whether /files listing can omit a pending/reserved session.
- The actual server's HTTP 409 semantics and response shape.

Therefore, **no automatic quarantine clearing or second POST**
is permitted for a 409. A safe resolution mechanism requires
verified provider semantics and explicit human authorization.
