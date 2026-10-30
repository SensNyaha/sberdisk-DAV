# Build/test in the user's existing Ubuntu 24.04 image.
# Go is copied from a pinned toolchain image; gcc + FUSE3 use Ubuntu's ABI.
FROM golang:1.26 AS toolchain
FROM ubuntu:24.04
ENV DEBIAN_FRONTEND=noninteractive
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates gcc libc6-dev fuse3 && rm -rf /var/lib/apt/lists/*
COPY --from=toolchain /usr/local/go /usr/local/go
ENV PATH=/usr/local/go/bin:$PATH
ENV GOPATH=/go
WORKDIR /project/integrations/rclone
CMD ["/bin/bash"]
