# v29 — actual rootless production image serves authenticated RO WebDAV

Date: 2026-11-01. **Network-disabled, strictly local test.**

Unlike the earlier v26 acceptance that used the development image,
v29 tested the exact production Docker image
`sberdisk-ro-webdav:v28-build`.

The isolated container ran with:
- `--network none`, 2 CPU / 2 GiB
- `--user 65532:65532`
- `--read-only --cap-drop ALL --security-opt no-new-privileges`
- only memory-backed `/tmp` and `/fixture` writable
- the test shell script and prebuilt local Go probe mounted
  **read-only** from the authorized operator computer
- only rclone's PUBLIC **test** htpasswd entry bcrypt/bcrypt
- no SberDisk JWT, account, cloud network or production mount

Server:
`/usr/local/bin/sberdisk-ro-webdav serve webdav /fixture`
with local backend, `--addr 127.0.0.1:8686`,
`--htpasswd`, `--read-only`, and `--vfs-cache-mode off`.

The actual Go HTTP client verified:
- unauthenticated GET → 401
- authenticated GET → exact fixture bytes
- authenticated WebDAV PROPFIND → 207
- authenticated PUT → rejected, no new object
- authenticated DELETE → rejected, source unchanged

PASS:
```text
V26_REAL_RCLONE_WEBDAV_AUTH_GET_PROPFIND_AND_DENY_WRITE_PASS
V29_ACTUAL_PRODUCTION_IMAGE_READONLY_DAV_PASS
V29_ACTUAL_PRODUCTION_ROOTLESS_WEBDAV_OFFLINE_ACCEPTANCE_PASS
```

A first setup attempt tried to `docker cp` into a read-only
container and failed, as intended by Docker. The final test
correctly bind-mounted the fixtures **read-only**; the container
rootfs remained immutable. An intermediate test was stopped
by the explicitly enabled test-only runtime gate. Both early
failed test containers were retained rather than silently deleted.
The successful `a3` test container was removed.

Reproduce with `scripts/test_v29_production_image_webdav.ps1`.

The production image **still has no cloud credentials** in the
build and has not been started against SberDisk. This test proves
read-only WebDAV semantics, not live SberDisk availability.
