# v28 — rootless, immutable production WebDAV container image

Date: 2026-11-01. **Built and tested locally, not deployed to VPS.**

The staged production Docker image for read-only SberDisk WebDAV
has been built for real using the repository Dockerfile:

```powershell
docker build --file deploy/ro-webdav/Dockerfile \
  --tag sberdisk-ro-webdav:v28-build .
```

The Go builder compiled standalone rclone v1.75.2 WebDAV and the
strict-TLS read-only metadata healthcheck. The runtime image
uses Ubuntu 24.04 and copies the CA certificate bundle, two Go
binaries and the static entrypoint. Nothing on the host is
reconfigured by this build.

Security improvements:
- non-root UID/GID 65532:65532 by default, also specified in Compose
- read-only rootfs, no additional Linux capabilities, no-new-privileges
- 64 MiB tmpfs for volatile process files; no writable cache
- one host loopback-only published port 127.0.0.1:8686
- bind-mounted token/config/htpasswd strictly read-only
- `create_host_path: false` for all three bind mounts so missing
  sensitive files are NOT automatically replaced by directories
- private token and htpasswd files must have group ID 65532 and
  0640 mode; root-only 0600 secret files would be unreadable
- Dockerfile-specific ignore list prevents sending private/ or
  HAR/browser files in the Docker build context

The first deliberately `--network none` Docker build did not
succeed, because no Go module cache was provisioned inside the
builder image and `proxy.golang.org` was unreachable. A normal
build with download access completed successfully. This is
a build-environment constraint, not a SberDisk API problem;
reproducible offline builds would require a verified vendored
dependency cache.

The acceptance script
`scripts/test_v28_gateway_image.ps1` ran the REAL image with
`--network none --read-only --cap-drop ALL`. It checked:
1. UID=65532, GID=65532, CA bundle and both executable binaries
2. missing private config/credentials => immediate fail-closed exit
3. missing explicit `-read-cloud` => healthcheck rejects invocation
4. Compose JSON: loopback publication, no privileged user, cap-drop,
   no writable bind mounts and no Docker host-path auto-creation

All tests passed. **No real JWT opened, no SberDisk GET/POST,
no VPS deployment, no production FUSE change.**
