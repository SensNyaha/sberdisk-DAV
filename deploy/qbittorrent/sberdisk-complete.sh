#!/bin/sh
set -eu

# Configure qBittorrent's completion command as:
#   /usr/local/bin/sberdisk-qbittorrent-complete %I
# qBittorrent expands %I to the v1 infohash before launching this program.
# Never evaluate torrent-controlled values as shell syntax.
: "${SBERDISK_COMPLETION_QUEUE:?private completion queue is required}"
cli=${SBERDISK_CHUNKFUSE_BIN:-/usr/local/bin/sberdisk-chunkfuse}

if [ "$#" -ne 1 ]; then
	exit 2
fi
hash=$1
case "$hash" in
	''|*[!0123456789abcdefABCDEF]*) exit 2 ;;
esac
if [ "${#hash}" -ne 40 ]; then
	exit 2
fi

exec "$cli" -action enqueue-completion \
	-completion-queue "$SBERDISK_COMPLETION_QUEUE" \
	-completion-infohash "$hash"
