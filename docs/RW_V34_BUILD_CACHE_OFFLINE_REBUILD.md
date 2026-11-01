# v34 — reliable offline Go compilation from a cached public dependency layer

Date: 2026-11-01. No SberDisk account access or VPS deployment.

## Problem and failed exploratory experiments

The earlier production Docker image repeatedly downloaded rclone
and its Go dependencies after normal source edits. Rebuilds on
the operator connection sometimes took over 200 seconds.

We investigated two approaches before establishing the corrected
design. Both MUST remain recorded as unsuccessful:
1. BuildKit cache mounts for `/go/pkg/mod` and
   `/root/.cache/go-build` were present in an online build,
   but an isolated `docker build --network none --no-cache`
   could not reuse the Go modules.
2. Using a distinct `BUILD_NONCE` to invalidate only the
   compile step also failed when switching the GLOBAL
   `docker build --network none` mode on this Docker Desktop
   builder. BuildKit considered earlier dependency RUN
   results inaccessible under the different network mode.

These failures are Docker build-cache behavior, not a defect
in the SberDisk API, rclone's read-only backend or provider TLS.

## v34 corrected Dockerfile

```dockerfile
FROM golang:1.26 AS build
WORKDIR /src
COPY go.mod go.sum ./
COPY integrations/rclone/go.mod integrations/rclone/go.sum ./integrations/rclone/
RUN --network=default cd integrations/rclone && go mod download

COPY pkg ./pkg
COPY internal ./internal
COPY integrations/rclone ./integrations/rclone
ARG BUILD_NONCE=normal
RUN --network=none echo "$BUILD_NONCE" >/dev/null && \
    cd integrations/rclone && \
    GOPROXY=off GOSUMDB=off CGO_ENABLED=0 \
    GOOS=linux GOARCH=amd64 go build ...
```

The dependency `go mod download` RUN has a FIXED normal network
mode, and its Docker layer depends on `go.mod`/`go.sum`, not
on Go application source files. If already cached, the build
does not need to re-fetch any Go module for source-only changes.

The actual Go compilation step has a FIXED `--network=none`
and both `GOPROXY=off` and `GOSUMDB=off` — even on the
FIRST online image build. A source edit or a nonsecret
`BUILD_NONCE` triggers a genuine recompilation with no
Go network access.

This is safer than relying on changing a global `--network`
flag and is the exact intended contract: dependency resolution
can use the public module proxy when the module graph changes;
the compiler never needs network.

## Verification

1. Prime the dependency layer with a regular Docker build.
2. Run `scripts/test_v34_offline_cached_build.ps1` with a
   NEW nonsecret BUILD_NONCE, keeping the same global Docker
   build networking. The dependency step must be cached while
   the final Go step recompiles under `RUN --network=none`.
3. Verify UID/GID 65532 and rerun rootless WebDAV
   authentication, GET, PROPFIND, HEAD, byte-range 206 and
   denied PUT/DELETE against the resulting runtime image.

The test does NOT prove a fresh image can be bootstrapped on
an air-gapped computer with no dependency cache. A fresh
builder or changed `go.mod`/`go.sum` needs a verified local
mirror or a one-time public Go module download.

## Security

The build context uses a Dockerfile-specific strict allowlist:
only Go source, module metadata and the entrypoint. No HAR,
JWT, cookies, browser profiles, or provider file data are
available inside either build stage. The final runtime image
contains neither Go module source/cache nor secrets.

No user cloud data was changed or accessed by v34.

## Final verified acceptance — 2026-11-01

After an earlier remote execution block, the original v34 test was
executed successfully without any cloud or VPS access:

- A new nonsecret `BUILD_NONCE=v34-recompile-20261101-b2` invalidated
  the actual Go compile RUN.
- BuildKit showed public `go mod download` layer **CACHED**.
- The compile RUN executed afresh with `--network=none`,
  `GOPROXY=off` and `GOSUMDB=off`: **13.5 seconds**, successful.
- Actual image `sberdisk-ro-webdav:v34-offline-verified` retained
  `65532:65532` runtime identity.
- v28 production-image checks passed (rootless, CA bundle,
  missing-secrets fail-closed, unauthorized RO probe rejected,
  loopback-only Compose and no auto-created secret binds).
- v29 actual image test passed in isolated Docker `--network none`:
  authenticated WebDAV GET/PROPFIND plus rejected PUT/DELETE.

`V34_FORCED_OFFLINE_GO_COMPILE_REUSED_STABLE_PUBLIC_DEPS_LAYER_PASS`

This is a **cached-dependency** offline compilation test, not a
proof that a fresh machine can bootstrap without internet.
