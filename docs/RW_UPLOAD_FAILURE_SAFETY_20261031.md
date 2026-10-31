# Offline reliability hardening: concurrent, interrupted, and failed uploads

Date: 2026-10-31. Experimental SDK / rclone `sberdisk_rw_test` only.

## Safety boundary

- Production `/mnt/sberdisk` stays READ ONLY using unchanged plugin v6.
- `/mnt/sberdisk-rw-test` stays unmounted outside explicit
  experiments; no cloud writes were performed during these tests.
- The existing sandbox ceiling of **100,000,000 bytes per file**
  remains enforced before any HTTP request or source-file read.
- Previously tested real cloud fixtures: 16 KiB SDK strict-name
  and 1 MiB FUSE strict-name PASS; 64 MiB VFS test PASS.
  This round did **not** repeat them over metered mobile Internet.

## In-process path reservation

`SandboxWriter` now tracks in-flight uploads using a
`sync.Mutex`-protected map of exact absolute destination paths.
This solves a previously possible intra-process check-then-upload
race: two goroutines could both observe a missing file and create
separate upload sessions for the same path.

For an upload of a path already in progress in **this particular
SandboxWriter instance**, a second call returns an error before
listing or creating a session. A deferred release runs on
success, HTTP errors, cancellation, and any other return.
The operation remains create-only, and server-returned paths
must exactly match the requested path (`autoRename=false`).

**Not a distributed lock:** another process / plugin instance can
race with this one. SberDisk is not a POSIX transactional
filesystem. There is no verified server-side compare-and-swap,
upload idempotency key, session cancellation endpoint, or
atomic overwrite. Do not promise conflict-free distributed writes.

## Fault-injection tests (localhost httptest only)

`pkg/sberdisk/sandbox_writer_reliability_test.go`:

1. Concurrent same-destination uploads: first request waits
   inside the fake session endpoint; the second immediately
   returns the in-process conflict error. Counts confirm
   one GET and one session POST, zero multipart POSTs. **Historical
   assertion superseded by v20:** after HTTP 409 the pathname
   is quarantined, and subsequent requests are blocked before
   HTTP until provider session state can be established.
2. Cancellation during multipart streaming: abort client context
   after file POST begins; upload returns an error, with
   precisely one session and one file POST, no blind retry.
   The mock server bounds its own wait for client disconnect.
3. A pre-cancelled context performs zero network requests.
4. Fake HTTP 503 after receiving multipart content: propagates
   HTTP 503 with no automatic repeat and without echoing the
   provider's response body.
5. A file reader shorter than the declared size produces an
   error rather than a false success, with no automatic retry.
6. Existing remote file: SDK refuses to overwrite before
   reading any source bytes or creating a session.

The first tenfold race stress attempt uncovered a **test harness
hang** (httptest handler could wait indefinitely for request
context cancellation after consuming only part of the stream).
The fake server now times out its own wait and returns a
non-successful status; the subsequent 10-run `-race` stress
test passed. The complete SDK suite passed three times
under `-race` following the fix.

## Remaining issues / production gate

- A timeout during file POST leaves its server-side outcome
  uncertain. Never blindly resend an identical payload.
  There is no verified cloud session cancellation mechanism.
- Internal reservation only prevents parallel same-name uploads
  through the SAME SDK writer, not across hosts and processes.
- `Object.Update` remains disabled; direct SDK upload refuses
  existing objects; no overwrite/rename atomicity is claimed.
- Reliable resume after network disconnection is NOT implemented.
- Unofficial API, intermittent server certificate-chain issues,
  and future API changes still require caution.
- The historical 447.55 MiB stress fixture still sits in
  an old separate local VFS cache and was not uploaded.
- No VPS changes; do not deploy this experimental RW backend.

## Regression commands

```bash
cd /project
go test -race -count=10 -run TestSandbox -timeout=70s ./pkg/sberdisk
go test -race -count=1 ./...
go vet ./...
cd integrations/rclone
go test -race ./backend ./backendrw ./mockrw
go vet ./backend ./backendrw ./mockrw
```
