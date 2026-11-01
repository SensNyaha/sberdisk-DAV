# Build context: repository root; no JWT, HAR or browser state copied.
FROM golang:1.26 AS build
WORKDIR /src
COPY go.mod go.sum ./
COPY pkg ./pkg
COPY internal ./internal
COPY integrations/rclone ./integrations/rclone
RUN cd integrations/rclone && CGO_ENABLED=0 GOOS=linux GOARCH=amd64 \
  go build -trimpath -ldflags="-s -w" -o /out/sberdisk-ro-webdav ./cmd/sberdisk-ro-webdav && \
  go build -trimpath -ldflags="-s -w" -o /out/sberdisk-rocheck ./cmd/sberdisk-rocheck

# Ubuntu 24.04 is pinned as a base family and already validated in
# the test environment. No package-manager execution in runtime layer.
FROM ubuntu:24.04
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=build /out/sberdisk-ro-webdav /usr/local/bin/sberdisk-ro-webdav
COPY --from=build /out/sberdisk-rocheck /usr/local/bin/sberdisk-rocheck
COPY deploy/ro-webdav/entrypoint.sh /usr/local/bin/sberdisk-entrypoint
RUN chmod 0555 /usr/local/bin/sberdisk-entrypoint
# Rootless service user. Host-mounted token and htpasswd must have
# group ID 65532 and mode 0640; config can be 0644.
USER 65532:65532
ENV HOME=/tmp XDG_CACHE_HOME=/tmp
EXPOSE 8686
ENTRYPOINT ["/usr/local/bin/sberdisk-entrypoint"]
