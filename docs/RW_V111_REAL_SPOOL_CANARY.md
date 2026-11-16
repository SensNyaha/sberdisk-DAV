# v111 — bounded production spool and real-provider host canary

Date: 2026-11-15. This is a development milestone, not a v1 release.

Follow-up: [v112](RW_V112_REAL_FUSE_AND_TRANSMISSION.md) proves a separately
scoped 9-MiB real publication, Linux FUSE and stock Transmission. The failed
v111 run below remains preserved; its POST was not replayed or reclassified.

## Change

The production final-body spool previously validated its declared size only
after copying the complete input. A faulty or nonterminating source could
therefore exceed the admitted SSD reservation. `chunkfs.SpoolFinalBody` now
reads/writes at most the declared size plus one sentinel byte, rejects a
longer/shorter or SHA-256-mismatched input, closes its source and removes
scratch on failure. Linux finalization uses this same exported helper.
The 32-MiB per-final admission policy remains; the sentinel costs one byte.

`cmd/sberdisk-spool-canary` exercises this helper from the Windows host,
without transferring the existing JWT to Linux/Docker. Its fixed fixture
is **9,437,283 bytes** (9 MiB + 99), ten immutable source objects of at most
1 MiB, and one create-only ordinary final file. It shares the production
network admission wrapper (four logical operations, 8 MiB/s).

Actions:

| Action | Cloud behavior |
| --- | --- |
| `preflight` | TLS-verified authenticated `GET /profile` only |
| `prepare` | Create a new strictly named sandbox, four child directories, then upload/read/byte-compare ten deterministic chunks |
| `publish` | Verify receipt and journal; download/independently verify chunks into the bounded spool before one final upload; independently verify whole-file SHA-256 and three Range reads |
| `verify` | Only read and verify the ordinary final file |
| `inspect` | Only read exact fixture objects and safe local pending metadata; never construct a writer or clear quarantine |

There is no deletion action. `prepare` and `publish` require
`-approve-write`. The root must match
`/_go_sberdisk_rwtest_v111_<16 lowercase hex digits>`; no arbitrary account
folder can be selected. A receipt is exclusive before the first mutation.
An exclusive final intent is written after spool validation and before
the final upload. A lost response cannot trigger another final POST.
All actions have an eight-minute context. Logs omit credentials, signed
URLs, session IDs and private paths. Safe error classes retain HTTP status
and deadline information when present in the SDK error chain.

This host canary is an SDK contract test. Windows state does not implement
the Linux FUSE cross-process volume lock or directory-fsync guarantees.
The fixture does not establish general large-file or production RW support.

## Actual SberDisk observations

The user authorized continued real-API development on 2026-11-15.

1. The existing private JWT was accepted by `/quote`, `/files` and the new
   Go client's `/profile`. TLS verification remained enabled throughout.
2. A fresh unique canary scope and private local receipt were reserved.
   The SDK created its root and four child directories.
3. The **first 1-MiB source upload** returned an uncertain-outcome error.
   Preparation stopped. It was not retried, and no final POST was started.
4. A separately executed read-only inventory found zero of the ten source
   objects visible and no final object. One SDK pending marker remains,
   expected size 1,048,576 bytes, without a complete-source SHA-256 record.
   Absence of that record does not prove that no HTTP body bytes were sent.
5. An independent read-only quota/root check found the sandbox and the
   same available capacity and Trash byte counts as before the test:

| API metric | Before | After |
| --- | ---: | ---: |
| Available bytes | 1,087,237,051,826 | 1,087,237,051,826 |
| Trash bytes | 115,956,433 | 115,956,433 |

These observations do not prove that a server-side session or name
reservation is absent. The journal is deliberately preserved. The initial
generic error did not retain a recoverable HTTP/transport cause in its
output; no specific provider failure status is claimed. A separate
credential-free GET to the upload host returned 401 with successful TLS
verification, proving reachability but not authenticated upload success.

No cloud deletion, old-v104/v105 retry, production mount change or VPS
deployment was performed. The new directories and uncertain upload are
left intact. Do not erase the receipt, reuse its scope or reset its journal.

Safe output from this run:

```text
V111_LIVE_AUTH_TLS_VERIFIED_PASS
V111_LIVE_FAILED uncertain_upload_no_retry
V111_PENDING_UPLOAD expected_bytes=1048576 source_fully_read=false
V111_LIVE_READONLY_INVENTORY_PASS verified_chunks=0 expected_chunks=10 final_verified=false pending_uploads=1
```

**Real 9-MiB spool publication remains unverified.** The production helper
and finalization are validated offline; the live fixture stopped before
source preparation completed.

## Tests and build

- Root `go test -race -count=1 ./...`, `go vet ./...`, CLI build and gofmt.
- rclone `backend` and `backendrw`: race tests and vet.
- Linux chunkfuse module: race tests and vet.
- Windows amd64 canary cross-build using Go 1.26.10.
- New tests: nonterminating oversized source stops at size+1 and cleans
  scratch; corrupt cloud chunk never creates final intent or POST; lost
  final response retains intent and refuses another POST; independent
  read-only final verification still works; rebound/corrupt receipt causes
  zero cloud I/O; diagnostics preserve status without leaking URLs.
- Actual kernel FUSE and stock Transmission against loopback-only HTTPS:
  v97 two-file and v103 two-concurrent-torrent/four-file acceptance passed,
  including byte verification, final publication, source GC and remount.
  v106 9-MiB and v108 34-MiB SDK finals and v110 network admission passed.
  No selected test skipped. Runtime: `--network none --cpus=2 --memory=2g
  --memory-swap=2g`; observed cgroup peak **935,981,056 bytes**.

Build the host fixture from the repository root:

```powershell
$env:GOOS = 'windows'
$env:GOARCH = 'amd64'
go build -o .\dist\sberdisk-v111-spool-canary.exe .\cmd\sberdisk-spool-canary
```

The executable takes `-action`, `-root`, `-state` and `-token-file`.
Use an existing private credential file and an absolute private state
path. Generate a new 16-hex random suffix only for an explicitly bounded
new test, and preserve its scope/state pairing outside release artifacts.
Never invoke `publish` on the failed run described above: its source
upload remains unresolved. `inspect` is the supported follow-up.

## Next acceptance work

- Add safe stage/cause diagnostics to the SDK's uncertain-upload errors
  without logging URLs or removing its one-use quarantine.
- Investigate the authenticated upload-session/transport failure through
  read-only checks and existing pending state, without replaying POST.
- Once a supported real upload is established, complete a separately
  authorized fresh bounded spool fixture, then Linux real-provider FUSE
  restart/Transmission acceptance.
- Automatic SSO renewal, permanent-trash quota reclamation, giant objects
  and the full v1 contract remain incomplete.
