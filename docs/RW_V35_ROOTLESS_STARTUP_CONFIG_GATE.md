# v35 — strict startup configuration validation for the rootless read-only WebDAV image

Date: 2026-11-01. Development and **offline** test only.

## Problem addressed

The WebDAV service already used `--read-only` and an isolated,
loopback-bound port, but the startup script only verified that
the operator-supplied `rclone.conf`, token and htpasswd existed
and were nonempty. An accidentally edited `rclone.conf` could
set `insecure_skip_verify = true`, point to another credential
path, or register a different backend. An htpasswd file could
also contain an outdated weak hash.

## Implementation

New `integrations/rclone/cmd/sberdisk-roconfig-check`:
- Validates exactly one `[sberdisk]` section with pinned
  `type = sberdisk`,
  `token_file = /run/secrets/sberdisk-token.json` and
  `insecure_skip_verify = false`.
- Rejects duplicate or unknown keys, extra sections,
  explicit TLS bypass and substituted token paths.
- Requires nonempty bounded (256 KiB) regular JWT secret
  with no world permissions or group-write bit.
  **No JWT bytes are read or decoded.** It opens/closes
  the descriptor only to confirm readability by UID 65532.
- Requires a nonempty private htpasswd file containing only
  bcrypt accounts with cost 10–12 and unique safe usernames;
  avoids unbounded/CPU-intensive password verification costs.
- Any failure terminates the gateway before it binds an HTTP
  listener. It prints a generic error, NEVER configuration
  values, credentials, object paths or hashed passwords.

The standalone release image builds this CLI in the
same Go stage as `sberdisk-ro-webdav` and `sberdisk-rocheck`,
with a pinned cached public-module layer and an actual
`RUN --network=none` compilation.

## Confirmed acceptance

1. Go tests under `-race -count=4` and `go vet` passed.
   Tests include unexpected sections, overwritten options,
   changed cloud backend, insecure TLS, weak/expensive bcrypt,
   duplicate users, world-readable token, writable htpasswd,
   path symlink and absent credentials.
2. New production-shaped Docker image
   `sberdisk-ro-webdav:v35-config-verified`
   compiled successfully using CACHED public dependencies
   and isolated `RUN --network=none` Go compilation.
3. Real image with UID/GID 65532, immutable rootfs and
   Docker `--network none` accepted correctly configured
   SYNTHETIC token and bcrypt htpasswd stored in isolated
   Docker named volumes.
4. When the synthetic config instead set
   `insecure_skip_verify = true`, the **same image's normal
   entrypoint** exited 2 with
   `RO_GATEWAY_UNSAFE_CONFIGURATION` BEFORE serving WebDAV.
   No token, cookie, API path or test credentials leaked.
5. v28/v29 image security and authenticated WebDAV offline
   smoke tests both passed on this new image.

Primary script:
`scripts/test_v35_roconfig_in_image.ps1` and two
synthetic-only fixture scripts under
`integrations/rclone/testdata/`.

First exploratory script run (`a1`) reached positive proof
but its negative-case fixture preparation failed due PowerShell
to POSIX shell quoting. The harness was corrected to use
an explicit checked-in synthetic fixture script. A later
fresh run `sberdisk-v35-config-a4` passed BOTH branches.
Earlier evidence volumes were not silently deleted.

## Operator procedure

For the target VPS, generate bcrypt with the deliberate
cost and permissions:

```sh
htpasswd -cB -C 10 deploy/ro-webdav/private/htpasswd viewer
chgrp 65532 deploy/ro-webdav/private/htpasswd
chmod 0640 deploy/ro-webdav/private/htpasswd
chgrp 65532 deploy/ro-webdav/private/sberdisk-token.json
chmod 0640 deploy/ro-webdav/private/sberdisk-token.json
```

**Do not** store passwords, token contents or HARs in source
control or pass passwords as shell arguments. Use interactive
password input. The image expects exact `config/rclone.conf`
fields; unreviewed options fail closed.

No remote cloud requests, VPS deployment or production FUSE
changes were made in v35.
