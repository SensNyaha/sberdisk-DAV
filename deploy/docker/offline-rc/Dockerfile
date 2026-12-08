# The offline release builder is Linux/amd64 only. Pin the platform manifest,
# not the mutable multi-architecture tag.
FROM golang:1.26.11-trixie@sha256:e38b9d87c900de416a12351135e18daa9e477a79faa60fcb108f9b8279b85f8c

WORKDIR /src

# Resolve every module graph while building the image. The actual release build
# runs later with --network=none and GOPROXY=off.
COPY go.mod go.sum ./
RUN go mod download

COPY integrations/chunkfuse/go.mod integrations/chunkfuse/go.sum ./integrations/chunkfuse/
RUN cd integrations/chunkfuse && go mod download

COPY integrations/rclone/go.mod integrations/rclone/go.sum ./integrations/rclone/
RUN cd integrations/rclone && go mod download

COPY . .

ENV GOTOOLCHAIN=local
CMD ["sh", "scripts/build_offline_rc.sh"]
