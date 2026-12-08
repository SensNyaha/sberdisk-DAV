# The offline release builder is Linux/amd64 only. Pin the platform manifest,
# not the mutable multi-architecture tag.
FROM amd64/golang:1.26.10@sha256:3eca740eb349175cc59f462d409fc324a8239ab3ffdf73d8e63175a041c08b6b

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
