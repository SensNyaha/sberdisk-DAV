# Release candidate audit — 2026-10-30

This artifact is **pre-v1**, **read-only**, not full production v1.

| Milestone | Implemented | Tested | Blocked |
|---|---|---|---|
| M0 starter audit | Read existing docs/code, preserved SDK and CLI | Go 1.26.10 test, vet, race and Linux/Windows CLI builds pass | None for starter |
| M1 SDK | ListAll, Find, QuoteRaw, Download stream, Range fail-closed, HTTP errors/retries, 401 refresh hook | Go mocked tests pass | Mutation HTTP bodies unknown; no production live test |
| M2 auth | Manual import, AuthManager 5-day threshold, atomic token file, mTLS auth-agent, browser-login/browser-renew via dedicated Chrome profile | Unit tests, mTLS mock and Windows/Linux builds pass; helper -CheckOnly works | Actual Sber ID browser login and headless automatic refresh not live-tested; real private-overlay connectivity still pending |
| M3 rclone | Native read-only fs.Fs/fs.Object Go backend and dynamic Go .so plugin | Live listing/FUSE and 96/96 read operations under 2 vCPU / 2 GiB: ~212.5 MiB, 0 errors, 0 OOM; ranged, random, full-file, parallel and memory-pressure probes | RW SberDisk backend, true multi-hour endurance and outage handling not verified |
| M4 deployment | mTLS auth-agent/pull; browser SSO helper; CI; immutable Go plugin updates; systemd mount/health templates | Windows helper check-only, live Ubuntu FUSE recovery and health probe passed | GitHub CI, systemd on real VPS and VPN/mTLS topology not live-tested |
| M5 packaging | ZIP source and compiled Linux/Windows binaries | Release archive file validation and secret-pattern checks | Not tagged v1, no publishing |

## Binary checks

- `sberdisk-linux-amd64` built with Go 1.26.10.
- `sberdisk-windows-amd64.exe` cross-built (not executed on Windows).
- `rclone-sberdisk-linux-amd64` compiled with rclone v1.75.2 and Go 1.26.10.
- Custom rclone emits a nonfatal metadata warning: `no overview data found for "sberdisk"`.

## Write-safety policy

Unverified writes (`POST /files/create`, rename/delete, upload session,
move) are not attempted or represented as functional. No destructive live
operations occurred in this development pass.

## Authorization policy

Renewed JWT from normal user authentication can be stored on the trusted PC.
The mTLS agent can deliver **only** the SberDisk Authorization JWT to VPS;
it cannot renew Sber ID by itself. The browser-based renewal logic remains
an explicit acceptance blocker; user MFA is never bypassed.

## Service verification policy

A user-supplied JWT was imported securely into the clean Docker Ubuntu
container. Live SberDisk API listings and read-only FUSE streaming/random
reads were verified on 2026-10-30. JWT was never committed. Browser SSO
renewal, production persistence, write operations and full-file transfer
validation remain release blockers. See docs/LIVE_ACCEPTANCE.md.
This remains a pre-v1 engineering candidate, not stable v1.

## Ubuntu 24.04 dynamic-plugin integration (same day)

A real Ubuntu 24.04.5 container (`go-sberdisk-ubuntu`) was launched on
Docker Desktop / WSL2 with `/dev/fuse`, `SYS_ADMIN`, FUSE3 and GCC.
The rclone host was compiled WITHOUT the SberDisk backend, while
`librcloneplugin_backend_sberdisk.so` was compiled separately on Ubuntu.

Registration test:
- No `RCLONE_PLUGIN_PATH`: `sberdisk` provider absent.
- With `RCLONE_PLUGIN_PATH`: provider registered; no plugin-load errors.

Integration test using only a local, TLS-verified mock API:
- rclone `lsf -R`: PASS.
- rclone `copy`: PASS, exact fixture bytes verified.
- rclone `mount --read-only`: PASS; `findmnt` reports `fuse.rclone`.
- Read root/nested files through mounted filesystem: PASS.
- Attempt to write: denied with `EROFS` (read-only filesystem).

**Not a live SberDisk mount.** DNS override
`apigw.sberdisk.ru -> 127.0.0.1` is confined to the mock container.
No user JWT or Sber ID SSO state was provided or accessed. Production
tests require a separate clean container and a fresh user-authorized JWT.
The mock mount remains active inside `go-sberdisk-ubuntu` for inspection.

## RW lab milestone — 2026-10-31

The observed POST method/routes/success statuses for five SberDisk
mutations have been recorded, but **request and response payload
contracts are still missing**. The SDK remains fail-closed; no
production write HTTP requests have been performed.

An isolated and independently built `sberdisk_mockrw` Go plugin
passed actual rclone FUSE write/create/rename/overwrite/delete tests
on a network-disconnected Docker Ubuntu container with 2 vCPU/2 GiB.
The acceptance includes an 8 MiB data integrity check after FUSE remount.
The real native plugin continues in read-only mode in a separate container.
See `docs/RW_DOCKER_ACCEPTANCE.md`.

DO NOT call this real SberDisk read-write acceptance or production v1;
VPS migration remains blocked by the user-requested Docker real RW gate.

### 2026-10-31 — second HAR, SDK mutation contracts

A user-supplied HAR confirmed request and response payloads for
rename/move/copy/delete, including `fileIds:string[]` and
`operationId` receipts. These four builders and a guarded loopback
HTTP test executor now have race-tested fixtures; production SberDisk
remains read-only, no live POST performed. Create/upload schemas are
still unverified and therefore VPS release remains blocked.
