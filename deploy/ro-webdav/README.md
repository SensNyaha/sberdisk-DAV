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
htpasswd -cB deploy/ro-webdav/private/htpasswd viewer
chmod 600 deploy/ro-webdav/private/htpasswd
# Copy a currently valid user-provided token.json to:
# deploy/ro-webdav/private/sberdisk-token.json
chmod 600 deploy/ro-webdav/private/sberdisk-token.json
```

The htpasswd password must never be written to Git or CLI arguments.
Use the interactive `htpasswd -cB` prompt.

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
Live SQLite/PostgreSQL data must remain on local SSD. No FUSE device,
SYS_ADMIN capability or durable VFS cache is required for this
read-only gateway.

The service healthcheck runs the separate **opt-in read-only**
`sberdisk-rocheck` binary every 5 minutes, making only two GETs
(profile and first page of root listing). It does not prove that
ALL objects are accessible, nor does it prove upload safety.
The healthcheck verifies TLS identity; a missing CA chain yields
an unhealthy service rather than an insecure TLS fallback.

For additional hardening: run under non-root UID once the secret
file ownership and 0600/0640 permissions are reconciled.
