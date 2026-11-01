# v33 — HTTP-level safety checks for the read-only health probe

Date: 2026-11-01. All HTTP testing used localhost Go
`httptest`; no real SberDisk token, POST or account access.

The v31 `metadataReader` test already restricts the health
command to two read-only methods and sanitizes exposed errors.

v33 adds SDK-level loopback HTTP tests:
- `ProfileReachable` issues one `GET /profile`.
- Root `List(ctx,"/",1,1)` issues one `GET /files` with
  exactly the expected parent, page and count.
- No POST/PUT/PATCH/DELETE or other mutation method.
- Redirect response 302 is NOT followed; the SDK's production
  `CheckRedirect` policy prevents forwarding Authorization
  to the separate redirected HTTP server.
- The error string does not expose the dummy Authorization.

The tests run repeatedly with the Go race detector, and
`go vet` passes.

The v33 validated production Docker image includes the latest
`sberdisk-rocheck` binary, not the earlier v28 version;
rebuild and test results are recorded in the local session.
No VPS deployment, token change, cloud read or cloud write.
