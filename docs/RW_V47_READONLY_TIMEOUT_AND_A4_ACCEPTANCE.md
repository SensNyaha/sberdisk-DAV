# v47 — real RW a4: rename/upload pass, copy read timeout and recovery

Date: 2026-11-02.

## Real-provider evidence supplied by operator (a4)

The isolated container was successfully configured and verified the
existing empty unique sandbox root.

Definite PASS:
- `V43_EXISTING_EMPTY_SANDBOX_VERIFIED`
- `V43_LIVE_PLUGIN_MKDIR_PASS` (both alpha and beta read back)
- `V43_LIVE_PLUGIN_UPLOAD_AND_SHA256_READBACK_PASS` (256 KiB fixture)
- `V43_LIVE_PLUGIN_RENAME_AND_SHA256_PASS`

The next attempted `rclone copyto` to `beta/renamed.bin` stopped at
`GET /files?parent=.../beta` with `http2: timeout awaiting response
headers` after about 33 s. This is a read-only metadata GET failure,
not proof that `POST /files/copy` succeeded or failed. No server-side
copy, move or delete PASS can be claimed.

Both a4 evidence volumes were inspected in separate network-disabled
read-only containers: zero pending journal files, zero cache files.
A read-only listing of the LIVE `go-sberdisk-live` FUSE mount
showed `alpha/renamed.bin` present, `alpha/source.bin` absent,
both `alpha` and `beta` directories present, and no
`beta/renamed.bin` at the time of inspection. FUSE listings may
be cached; this is useful corroboration, not an authoritative proof
that a remote asynchronous copy was never accepted. The a4 sandbox
is **not empty** and MUST NOT be resumed by the old empty-root script.

The existing production FUSE remained `fuse.rclone ro`.

## Fix — idempotent metadata GET only

- `Client.request` is GET-only and now retries **one** transport
  timeout if its caller context is still active. No write mutation
  is replayed or retried. No retry on unrelated network failures.
- `Client.getJSON` metadata timeout budget is now 70 s so two
  30 s response-header attempts can complete; existing 30 s
  response-header timeout is retained per attempt.
- Failures strip nested `*url.Error` wrappers before reporting
  them, so `parent=` values, filenames and signed URLs are not
  exposed in ordinary transport-error logs.
- New offline tests simulate the timeout, a double timeout and
  a non-timeout failure; also verify that private GET URL and
  parent are not included in the error text.

## Offline acceptance

`go test -race ./...`, `go vet ./...` in SDK and selected rclone
packages, plus the four v47-specific tests: **PASS**.

No real SberDisk POST was sent while developing v47.

## Safe next cloud step

The a4 sandbox still has test files and folders. Do not repeat
the a4 copyto in place without an independently confirmed server
state. Run a fresh, isolated a5 sandbox after this patch:

```powershell
.\scripts\test_v43_live_plugin_rw_manual.ps1 -TokenFile "D:\Users\mikhail.makarov\Desktop\Сортированные файлы\Личные озабоченности\sberdisk-v43-private\token.json" -SandboxRoot "/_go_sberdisk_rwtest_v43nov2026unique02" -TestId "v43nov2026a5" -ApproveCloudWrites
```

No `-ResumeExistingSandbox` is appropriate for this new root.
The test writes 16 KiB via SDK and 256 KiB via plugin.
It does not touch a4 or personal files. The a4 synthetic
artifacts can be reconciled and cleaned separately only after
an explicit read-only state check and approval.

The v47 code change does not establish reliable general-purpose
cloud RW behavior; the remaining copy/move/delete acceptance
requires actual server confirmation.
