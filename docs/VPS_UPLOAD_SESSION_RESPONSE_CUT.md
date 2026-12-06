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

This covers truncation of the successful session-creation response body. It
does not prove the provider did not retain the session, and quarantine remains
in place. Full active HTTP/2, multipart mid-body, simultaneous process/FUSE
kill, and broader restart fault coverage remain open.
