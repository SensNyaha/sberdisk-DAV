# Reproducible isolated v103 runtime: build the disposable image once,
# then run the actual torrent acceptance with --network none, --cpus=2
# and --memory=2g. Do not bake any account credentials into this image.
FROM go-sberdisk-ubuntu-test:24.04
RUN apt-get update -qq && DEBIAN_FRONTEND=noninteractive apt-get install -y -qq --no-install-recommends transmission-cli && rm -rf /var/lib/apt/lists/*
