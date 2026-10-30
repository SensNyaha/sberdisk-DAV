# Live rclone plugin acceptance — 2026-10-30

## Verified configuration

- Clean Ubuntu 24.04.5 container: `go-sberdisk-live`.
- Dynamically loaded Go plugin: `/opt/sberdisk-plugin-v4/librcloneplugin_backend_sberdisk.so`.
- Matching host binary: `/opt/sberdisk-plugin-v4/rclone` (rclone v1.75.2, Go 1.26.10).
- Active read-only FUSE mount: `/mnt/sberdisk`.
- Credentials live in container tmpfs, mode `0600`; no secrets in Git.
- For this environment, `insecure_skip_verify = true` is enabled **only for the SberDisk backend**. This does not verify server identity and exposes JWT to an on-path impersonator.

## Actual live cloud results

1. The external `.so` plugin loads as provider `sberdisk`.
2. `rclone lsf sber:` succeeds against the real API.
3. `rclone mount ... --read-only` exposes `fuse.rclone`.
4. Reading 4 KiB at offset zero of a real cloud file succeeds.
5. Reading 64 KiB starting at a 4 MiB offset succeeds.
6. Both tests discard file bytes locally and never print file names.
7. No writes, deletes or upload calls were issued.

This covers read-only listing, FUSE streaming and random reads.
Whole-file transfer/retry/resume at scale, persistent uptime and RW
operations are **not** covered by these checks.

## Confirmed download contract

A bare `GET /download/file/{id}` on `apigw.sberdisk.ru` returned HTTP 422.
The `/files` response instead includes a `downloadUrl` pointing to
`https://download.sberdisk.ru/...`. A request to that URL without the
SberDisk Authorization cookie returned 401. Sending the same
Authorization cookie specifically to `download.sberdisk.ru` succeeded.

SDK behavior:

- Validates `https` and the exact host `download.sberdisk.ru`.
- Rejects unexpected ports, URL credentials and fragment components.
- Does not follow redirects to third-party hosts.
- Does not forward SSO or `api_session` cookies.
- Sanitizes transport errors so a signed URL is not copied into logs.
- Requires HTTP 206 and a matching `Content-Range` for nonzero offsets.

## Immutable Go plugin deployments

A Go plugin is a compiled `.so` artifact built with
`go build -buildmode=plugin`. It is not a generic C ABI library.
Host rclone and the .so MUST use the same Go toolchain and module
dependency graph. Unlike an ordinary executable, a loaded Go plugin
should never be overwritten in place; updating the same file while a
rclone mount was active caused an observed plugin-loader crash.

The verified deployment stores each release in a new directory:
`/opt/sberdisk-plugin-v4`. A symlink
`/opt/sberdisk-plugin-current` references the selected version.
Stop the old mount, stage a complete new host+plugin pair in a fresh
directory, verify registration, then switch the symlink and start a
new mount. Never replace a loaded .so in place.

The helper `deploy/docker/ubuntu-rclone-test/connect-live.ps1` uses
`/opt/sberdisk-plugin-current`, and prompts for JWT locally.
The existing mount needs no login rerun until the token expires.

## Open blockers for full v1

- Browser-based Sber ID session renewal (chromedp) and attended
  re-authentication fallback: not yet implemented/tested.
- Write API bodies and semantics not confirmed; remote remains RO.
- Full-file download and range-resume at scale are not verified.
- External mTLS agent and headless VPS operation not live-validated.
- There is a harmless rclone provider overview warning on startup.

Do not commit JWT, api_session, signed download URLs, HAR captures,
log files or browser state.

## Subsequent hardening (not yet deployed to the live mount)

A v5 Go plugin was built separately with a bounded retry mechanism:
if a per-file signed URL returns HTTP 401/403, the backend re-fetches
the parent listing, validates the same file ID, and retries with the
refreshed URL once. Unit tests passed. The live container intentionally
continues using the proven v4 module until a controlled unmount and
versioned deployment; the v5 retry has not been live-validated.

The tracked PowerShell helpers support safe release staging,
idempotent read-only remounts, and masked JWT renewal without
embedding SberDisk as a standalone executable. See the Docker
test README for exact commands.
