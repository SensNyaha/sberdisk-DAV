# Read-only SberDisk WebDAV service (staging template)

This package exposes the **existing production read-only** Go+rclone
SberDisk backend through rclone's WebDAV server. It does not compile
the experimental `sberdisk_rw_test` backend, and it sets
`--read-only --vfs-cache-mode off` explicitly.

It has NOT been deployed to the VPS. All remote files remain read-only.

## Operator configuration

On the intended VPS, copy this repository and create `private/`
next to `compose.yaml`. Provision `private/sberdisk-token.json`
in the expected TokenFile format **outside Git**, and create a
bcrypt htpasswd file with at least one user. For example:

```sh
mkdir -p deploy/ro-webdav/private
chmod 700 deploy/ro-webdav/private
htpasswd -cB -C 10 deploy/ro-webdav/private/htpasswd viewer
chgrp 65532 deploy/ro-webdav/private/htpasswd
chmod 640 deploy/ro-webdav/private/htpasswd
# Copy a currently valid user-provided token.json to:
# deploy/ro-webdav/private/sberdisk-token.json
chgrp 65532 deploy/ro-webdav/private/sberdisk-token.json
chmod 640 deploy/ro-webdav/private/sberdisk-token.json
```

The htpasswd password must never be written to Git or CLI arguments.
Use the interactive `htpasswd -cB` prompt. **The gateway is non-root
UID/GID 65532:65532.** Secret files must be group-owned by numeric GID
65532 with mode 0640; do not use 0600 root-only secrets, because they
will fail closed at runtime. This group is private to the service.
Do not publish the secret files or add them to a build context.

## Validate configuration without starting

```sh
docker compose -f deploy/ro-webdav/compose.yaml config --quiet
```

Launch only after separately approving production deployment:

```sh
docker compose -f deploy/ro-webdav/compose.yaml up --build -d
```

Connect a trusted HTTPS reverse proxy on the **same VPS** to
`http://127.0.0.1:8686`. Do NOT expose plaintext HTTP Basic
authentication publicly. Only `127.0.0.1` is published by Docker.
Use HTTPS, proper authentication and rate limits at the reverse proxy.

WebDAV readers can use directories/files; writes should fail.
Secret/config bind mounts use `create_host_path: false` to avoid
creating accidental empty host directories when files are absent.
The container root filesystem is read-only, unprivileged, and the
WebDAV binary itself does not link the RW backend.
Live SQLite/PostgreSQL data must remain on local SSD. No FUSE device,
SYS_ADMIN capability or durable VFS cache is required for this
read-only gateway.

The service healthcheck runs the separate **opt-in read-only**
`sberdisk-rocheck` binary every 5 minutes, making only two GETs
(profile and first page of root listing). It does not prove that
ALL objects are accessible, nor does it prove upload safety.
The healthcheck verifies TLS identity; a missing CA chain yields
an unhealthy service rather than an insecure TLS fallback.

The entrypoint now validates the pinned backend and private bcrypt-only
htpasswd before starting any listener. Unknown settings, insecure TLS,
weak password hash costs, invalid permissions or missing secrets fail closed.
The service already runs as non-root UID/GID 65532:65532. See
`docs/RW_V35_ROOTLESS_STARTUP_CONFIG_GATE.md`.

## Prebuilt image instead of compiling Go on the 2 GiB VPS

For a prebuilt, offline-transferred image use ONLY
`deploy/ro-webdav/compose.prebuilt.yaml`, not the `build:`
template. It has `pull_policy: never` and no `build:`
action. Validate the trusted image's SHA-256 and ID first,
then run the offline static audit:

```sh
python scripts/check_v37_prebuilt_compose.py
docker compose -f deploy/ro-webdav/compose.prebuilt.yaml config --quiet
```

The actual `up -d` command is reserved for a separately
authorized VPS deployment, after HTTPS reverse proxy setup.
See `docs/RW_V36_PREBUILT_ROOTLESS_IMAGE_EXPORT.md` and
`docs/RW_V37_PREBUILT_COMPOSE_PINNED_DEPLOYMENT.md`.
