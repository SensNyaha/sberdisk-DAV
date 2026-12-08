# Build/test in the user's existing Ubuntu 24.04 image.
# Go is copied from a pinned toolchain image; gcc + FUSE3 use Ubuntu's ABI.
FROM golang:1.26.11-trixie@sha256:e38b9d87c900de416a12351135e18daa9e477a79faa60fcb108f9b8279b85f8c AS toolchain
FROM ubuntu:24.04
ENV DEBIAN_FRONTEND=noninteractive
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates gcc libc6-dev fuse3 && rm -rf /var/lib/apt/lists/*
COPY --from=toolchain /usr/local/go /usr/local/go
ENV PATH=/usr/local/go/bin:$PATH
ENV GOPATH=/go
WORKDIR /project/integrations/rclone
CMD ["/bin/bash"]
