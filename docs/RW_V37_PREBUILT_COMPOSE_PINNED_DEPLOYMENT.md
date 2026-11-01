# v37 — no-build, no-pull Compose template for prebuilt RO gateway

Date: 2026-11-01. No deployment to the VPS or SberDisk API
requests performed.

## Motivation

The existing `deploy/ro-webdav/compose.yaml` is a **build**
template. It executes a full Go+rclone compilation when run with
`up --build`, which is unnecessary and potentially disruptive on
the intended 2 CPU / 2 GiB VPS.

v36 exported the verified rootless image to a portable 41.6 MB
`docker save` tar with SHA-256 and manifest. v37 supplies an
additional standalone Compose file that uses that image
**without a build step or registry pulls**.

## Compose deployment contract

`deploy/ro-webdav/compose.prebuilt.yaml`:
- `image: sberdisk-ro-webdav:v35-config-verified`
- `pull_policy: never`
- NO `build:` entry
- all other runtime settings match the hardened original
  `compose.yaml` exactly.

This includes:
- host listener bound **only to 127.0.0.1:8686** by default,
- rootless UID/GID 65532, read-only root filesystem,
- all Linux capabilities dropped, no-new-privileges,
- no FUSE device, host path autogeneration or extra secret mounts,
- two read-only secrets (JWT and bcrypt htpasswd) plus rclone.conf,
- strict TLS identity checking inside the SberDisk SDK,
- opt-in 5-minute GET-only metadata healthcheck,
- 1.5 CPU, 1200 MiB memory and 128 PID limits.

The gateway's actual startup further enforces v35's exact
`[sberdisk]` configuration and bcrypt file policy.

## Local automated release gate

```powershell
python scripts/check_v37_prebuilt_compose.py
python scripts/test_v37_prebuilt_compose.py
docker compose -f deploy/ro-webdav/compose.prebuilt.yaml config --quiet
```

The new Python gate renders both Compose files using the actual
Docker Compose parser and compares all service settings except
`image`, `pull_policy` and `build`, with independent
v35 security checks. A second mutation matrix deliberately
introduces 10 unsafe changes (registry pull, unexpected build,
public port, root user, writable root, privileged mode,
writable secrets, weakened healthcheck and altered image)
and verifies that each is rejected. All tests PASS.

No credentials, browser HAR, SberDisk JWT or cloud objects
are accessed by this gate.

## Future manual VPS workflow (not executed)

After separately authorizing deployment, first verify v36
`sha256sum` and load the tar by `docker load -i`. Confirm
the local image ID matches the trusted manifest. Then supply
the private files as group 65532, mode 0640, and validate
the exact prebuilt Compose file. Only after HTTPS reverse
proxy and network access controls are independently checked
should the operator consider:

```sh
docker compose -f deploy/ro-webdav/compose.prebuilt.yaml up -d
```

Do **not** use `docker compose ... up --build` on the target.
Without the expected preloaded image, Compose must refuse to
start rather than contacting a registry. Never publish
HTTP Basic authentication over an unencrypted public link.

No files were uploaded, deleted or renamed in SberDisk;
production `/mnt/sberdisk` remains read-only.
