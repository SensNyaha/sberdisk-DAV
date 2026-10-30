# Release candidate audit — 2026-10-30

This artifact is **pre-v1**, **read-only**, not full production v1.

| Milestone | Implemented | Tested | Blocked |
|---|---|---|---|
| M0 starter audit | Read existing docs/code, preserved SDK and CLI | Go 1.26.10 test, vet, race and Linux/Windows CLI builds pass | None for starter |
| M1 SDK | ListAll, Find, QuoteRaw, Download stream, Range fail-closed, HTTP errors/retries, 401 refresh hook | Go mocked tests pass | Mutation HTTP bodies unknown; no production live test |
| M2 auth | Manual import, AuthManager 5-day threshold, atomic file, mTLS private-overlay auth-agent and remote pull | JWT manager unit tests and loopback mTLS mock test pass | Browser SSO renewal, chromedp, real Tailnet/NAT tests not done |
| M3 rclone | Native read-only fs.Fs/fs.Object Go backend and dynamic Go .so plugin | v1.75.2 / Go 1.26.10; live SberDisk lsf, FUSE mount, 4 KiB streaming and random 4 MiB read passed; mocked tests, vet and race pass | Read-write API, whole-file transfers at scale and long-running reliability unverified |
| M4 deployment | CLI auth-agent/remote-pull; docs, CI, examples, systemd templates | CLI compile and mocked auth tests pass | CI not run on GitHub; systemd/VPN live not tested |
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
