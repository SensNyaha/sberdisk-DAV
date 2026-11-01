# v31 — read-only healthcheck mocked call-contract regression

Date: 2026-11-01. No cloud access required.

The production `sberdisk-rocheck` now uses a restricted
`metadataReader` interface with only:
- `ProfileReachable(ctx)`
- `List(ctx, "/", 1, 1)`

No mutation method is exposed through the healthcheck call path.
The two requests execute in order and stop on the first failure.
Raw SDK errors are sanitized, including errors containing
sensitive paths, token-shaped data or upstream URLs.

`probeMetadata` tests with a dedicated fake verify:
- exactly the intended two GET-like methods and one-row listing
- no object name or path appears in successful boolean-only JSON
- profile GET error => no listing attempted
- root listing error => safe message, no upstream contents
- token/session-like text in injected upstream errors is not leaked

The CLI continues to require explicit `-read-cloud` and a
local absolute token file; it exposes no insecure TLS option.

Go race tests and go vet were run. Production Docker image
must be rebuilt after this SDK-independent change before
using the new healthcheck executable in a VPS deployment.
No VPS or real SberDisk account was accessed.
