# v26 — practical read-only WebDAV gateway for the 1 TB SberDisk

Date: 2026-11-01. Gateway code and deployment template implemented.
**No VPS deployment, real SberDisk credential use, or cloud mutation.**

## What is built

`integrations/rclone/cmd/sberdisk-ro-webdav/main.go` is a custom
rclone v1.75.2 executable, importing:
- the existing strictly read-only `sberdisk` Go backend,
- rclone local backend for isolated functional acceptance,
- rclone's standard WebDAV server.

It does **not** import the experimental SberDisk RW backend.
The production backend's `Put`, `Mkdir`, `Rmdir`,
`Update` and `Remove` remain disabled.

`deploy/ro-webdav/` stages a Docker Compose app that:
- keeps the service on host **127.0.0.1:8686** by default;
- requires an htpasswd file plus an external token.json;
- runs with `--read-only --vfs-cache-mode off`;
- uses a read-only container root, memory limits 1200 MiB,
  CPU 1.5, all Linux capabilities dropped, no-new-privileges;
- requires NO privileged container, kernel FUSE device or mount;
- uses Dockerfile-specific strict build-context allowlist to
  exclude JWT, HAR, `private/`, browser profile and other secrets.

See `deploy/ro-webdav/README.md` for operator-only setup and
security cautions. **Never put the private token file or htpasswd
password in Git.** The WebDAV listener is HTTP INSIDE Docker
only. Use a trusted HTTPS reverse proxy on the same VPS; never
expose plaintext HTTP Basic authentication to the internet.

## Offline integration acceptance

`scripts/test_v26_webdav_offline.ps1` created a temporary new Docker
container with `--network none`, 2 vCPU and 2 GiB. It copied the
actual compiled rclone WebDAV executable plus a separate build-tag
restricted Go probe; neither contains tokens.

The test served a tiny file through the rclone local filesystem
backend, using rclone's own public bcrypt/bcrypt fixture:
- anonymous GET denied with HTTP 401
- authenticated GET returned exactly the fixture content
- authenticated WebDAV PROPFIND returned HTTP 207
- authenticated PUT rejected; no new backing file
- authenticated DELETE rejected; original backing file unchanged
- isolated test server/container terminated and removed.

Observed:
`V26_REAL_RCLONE_WEBDAV_AUTH_GET_PROPFIND_AND_DENY_WRITE_PASS`
and
`V26_RO_WEBDAV_LOCAL_LOOPBACK_ACCEPTANCE_PASS`.

## What this does NOT prove

- Does not verify SberDisk JWT freshness, public SberDisk access or
  latency on the target VPS.
- Does not verify compatibility with every Media Station X client;
  WebDAV support in an intended client must be independently tested.
- Does not provide automatic secure HTTPS certificates, external
  auth, or application-specific streaming playlist generation.
- Does not make SberDisk a POSIX filesystem or database store.

The deployment files are STAGED ONLY; production RO FUSE mount
remains untouched.
