# Build context: repository root; only public Go source and module sums.
FROM golang:1.26.11-trixie@sha256:e38b9d87c900de416a12351135e18daa9e477a79faa60fcb108f9b8279b85f8c AS build
WORKDIR /src
COPY go.mod go.sum ./
# Immutable public module dependencies are downloaded only when go.mod
# or go.sum change. Keep this step on a fixed normal network mode so
# BuildKit can reuse its layer across subsequent source-only rebuilds.
# The actual Go compilation below ALWAYS uses --network=none.
COPY integrations/rclone/go.mod integrations/rclone/go.sum ./integrations/rclone/
RUN --network=default cd integrations/rclone && go mod download
COPY pkg ./pkg
COPY internal ./internal
COPY integrations/rclone ./integrations/rclone
# Test-only, NONSECRET nonce to force a genuine fresh Go compilation
# without invalidating the separate verified dependency layer.
ARG BUILD_NONCE=normal
RUN --network=none echo "$BUILD_NONCE" >/dev/null && cd integrations/rclone && \
  GOPROXY=off GOSUMDB=off CGO_ENABLED=0 GOOS=linux GOARCH=amd64 \
  go build -trimpath -ldflags="-s -w" -o /out/sberdisk-ro-webdav ./cmd/sberdisk-ro-webdav && \
  GOPROXY=off GOSUMDB=off CGO_ENABLED=0 GOOS=linux GOARCH=amd64 \
  go build -trimpath -ldflags="-s -w" -o /out/sberdisk-rocheck ./cmd/sberdisk-rocheck && \
  GOPROXY=off GOSUMDB=off CGO_ENABLED=0 GOOS=linux GOARCH=amd64 \
  go build -trimpath -ldflags="-s -w" -o /out/sberdisk-roconfig-check ./cmd/sberdisk-roconfig-check

FROM ubuntu:24.04
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=build /out/sberdisk-ro-webdav /usr/local/bin/sberdisk-ro-webdav
COPY --from=build /out/sberdisk-rocheck /usr/local/bin/sberdisk-rocheck
COPY --from=build /out/sberdisk-roconfig-check /usr/local/bin/sberdisk-roconfig-check
COPY deploy/ro-webdav/entrypoint.sh /usr/local/bin/sberdisk-entrypoint
RUN chmod 0555 /usr/local/bin/sberdisk-entrypoint
USER 65532:65532
ENV HOME=/tmp XDG_CACHE_HOME=/tmp
EXPOSE 8686
ENTRYPOINT ["/usr/local/bin/sberdisk-entrypoint"]
