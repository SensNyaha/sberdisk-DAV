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

FROM alpine:3.21
RUN apk add --no-cache ca-certificates && addgroup -g 65532 -S sberdisk && adduser -u 65532 -S -G sberdisk sberdisk
COPY --from=build /out/sberdisk-ro-webdav /usr/local/bin/sberdisk-ro-webdav
COPY --from=build /out/sberdisk-rocheck /usr/local/bin/sberdisk-rocheck
COPY deploy/ro-webdav/entrypoint.sh /usr/local/bin/sberdisk-entrypoint
RUN chmod 0555 /usr/local/bin/sberdisk-entrypoint
EXPOSE 8686
ENTRYPOINT ["/usr/local/bin/sberdisk-entrypoint"]
