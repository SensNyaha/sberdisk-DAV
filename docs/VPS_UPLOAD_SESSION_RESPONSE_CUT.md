# VPS truncated upload-session response test

Date: 2026-12-06 UTC

The new regression test `TestSandboxTruncatedSessionResponseQuarantinesPath`
models a provider that accepts the session-creation POST, sends HTTP 200 and
starts a JSON response, then closes the connection before the session record is
complete. The SDK returns an uncertain outcome, persists quarantine, and
refuses a second upload of that pathname without another session POST.

The test passed both in the Linux Docker race run (1.034s) and natively on the
VPS (1.086s). The VPS run used unit
`vps-session-response-cut-review3.service`, invocation
`357922b63a29433c82caf7c59f82f759`, user `sberdav`, `PrivateNetwork=yes`, one
CPU and a 1 GiB memory cap. It had no token, provider API access, mount, or
persistent state. The production read-only mount remained active. Test files
were removed from VPS `/tmp` after the run.

VPS test binary SHA-256:
`b831486d924e21f8fead8fdf7fcf7a438f3ae78d80391ee2de396bb764bed5af`.
Private log and result are retained under ignored
`dist/vps-session-response-cut-review/`.

The truncated session responses do not prove the provider discarded a session;
quarantine remains in place. HTTP/2 and multipart-body reset coverage follow.
Simultaneous process/FUSE kill and broader restart fault coverage remain open.

## HTTP/2 session response stream reset

On 2026-12-06 the same recovery contract was tested over negotiated HTTP/2
with a verified loopback TLS certificate. The fixture accepts the session
POST, sends HTTP 200 headers and a partial JSON body, then aborts the HTTP/2
stream. The test asserts the session POST used HTTP/2, receives a
`session_response` error with `ErrSandboxUploadOutcomeUncertain`, and cannot
repeat the pathname mutation.

The offline mutation endpoint guard now accepts both HTTP and HTTPS only for
loopback hosts with an explicit port and no userinfo, path, query or fragment.
The test uses the `httptest` client's trusted certificate; external HTTPS hosts
remain rejected. This change only opens an in-process test endpoint and does
not change production endpoints or TLS verification.

Five focused SDK tests passed under `-race` in Docker and on VPS. VPS unit
`vps-http2-session-cut-review.service`, invocation
`78081f323fbe4e9b951b2bec9ff04837`, ran as `sberdav` with `PrivateNetwork`, one
CPU and 1 GiB memory, without token or provider API access. It exited 0 in
1.127s; the production read-only unit remained active. VPS test binary SHA-256:
`12c04ae6457a58f3cbe883fe753dbade0def3c39d9f4955264a28575fac81b0b`.
Private evidence is under ignored `dist/vps-http2-session-cut-review/`.
After the five targeted cases, the complete `go test -race ./pkg/sberdisk -count=1`
package suite passed in Docker in 61.462s, and `go vet ./pkg/sberdisk` passed.


## Multipart request body reset

On 2026-12-06 a local provider fixture accepted the upload session, read only
32 KiB of a 4 MiB multipart file part, and reset the TCP connection. The SDK
reported a multipart transport failure with source progress evidence, kept
the pathname quarantined, and did not repeat either POST. The targeted race
case passed in 0.06s on the VPS.

The six focused cases (endpoint guard, lost and truncated session responses,
HTTP/2 session stream reset, lost multipart response, and partial multipart
body reset) passed under `-race` in Docker and on VPS. Unit
`vps-upload-cuts-review.service`, invocation
`d458957249f44d9b887143af46ca15f2`, ran as `sberdav` with `PrivateNetwork`, one
CPU and 1 GiB memory, no token/provider API, and exited 0 in 1.182s. The
production read-only unit remained active. VPS test binary SHA-256:
`6e84c8ebb963a956d3e9be6091612ec4655dda84817eca2098aa70929fd05402`.
Private evidence is under ignored `dist/vps-upload-cuts-review/`.

After adding the partial-body test, the complete `go test -race
./pkg/sberdisk -count=1` suite passed in Docker in 61.935s, and
`go vet ./pkg/sberdisk` passed. A server reset proves only that this client did
not finish the request; it does not prove whether the provider retained any
partial upload state. Simultaneous FUSE/owner kill remains open.