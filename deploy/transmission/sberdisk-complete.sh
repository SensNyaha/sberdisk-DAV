#!/bin/sh
set -eu

# Set these in the Transmission service environment. Only its v1 infohash
# and configured destination are consumed; no name is evaluated as shell.
: "${SBERDISK_COMPLETION_QUEUE:?private completion queue is required}"
exec "${SBERDISK_CHUNKFUSE_BIN:-/usr/local/bin/sberdisk-chunkfuse}" \
  -action enqueue-completion -completion-queue "$SBERDISK_COMPLETION_QUEUE"
