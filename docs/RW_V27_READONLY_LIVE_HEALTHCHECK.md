# v27 — opt-in live READ-ONLY SberDisk metadata healthcheck

Date: 2026-11-01. Code built and locally tested; no real
SberDisk token was inspected or used for a cloud request.

## Motivation

The v26 staging Docker image healthcheck initially ran only
`rclone version`. That establishes binary startup, not whether
the SberDisk account credentials, TLS trust chain or remote
file listing are actually functional.

## New command

`integrations/rclone/cmd/sberdisk-rocheck`

This intentionally small Go binary uses the existing SDK with
default **strict TLS certificate verification**. It requires
the deliberate `-read-cloud` flag and an absolute `-token-file`
path. A successful probe makes exactly two GET-only calls:

1. `GET https://apigw.sberdisk.ru/profile`
2. `GET https://apigw.sberdisk.ru/files`, parent=/,
   first page and count=1 (no content download)

It prints only:
```json
{"profileReachable":true,"rootListReachable":true,"readOnly":true}
```

It never prints JWTs, URLs, raw object names, user profile,
folder names, object counts or remote API response bodies.
Failures produce generic sanitized diagnostics. The healthcheck
exposes **no** insecure TLS bypass flag, upload-session status
guess, POST/PUT/PATCH/DELETE or journal-cleanup operation.

Example for future authorized RO operation:

```sh
sberdisk-rocheck \
  -read-cloud \
  -token-file /run/secrets/sberdisk-token.json
```

No real token was opened during the v27 acceptance. All fail-closed
CLI option tests passed (`-read-cloud` missing, missing/relative
token path, unexpected positional argument, attempt to use
`-insecure-skip-verify`).

## Docker Compose healthcheck integration

The v26 staged Compose template now builds and includes this
read-only healthcheck binary; it executes the two GET calls
every **5 minutes** inside the private container.
A failed probe marks the container unhealthy and does not
automatically refresh credentials, restart upload sessions,
or mutate any cloud object.

A failed cloud metadata check must be diagnosed (token expiry,
CA trust, network) before production deployment. Because TLS
verification is strict, `x509: unknown authority` must be
resolved by installing the correct CA trust chain, not by
disabling certificate identity checking.

The service remains published only on host 127.0.0.1 and
still requires htpasswd. HTTPS termination is an external,
operator-owned prerequisite for access from other devices.

## Boundaries

No real VPS deployment, no actual SberDisk cloud requests,
and no production FUSE remount occurred in this stage.
The next real-data check should be explicitly authorized,
READ-ONLY, and should not require a new upload session.
