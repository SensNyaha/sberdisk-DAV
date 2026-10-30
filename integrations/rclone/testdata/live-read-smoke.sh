#!/bin/bash
set -u
MOUNT_ROOT=${MOUNT_ROOT:-/mnt/sberdisk}
# Do not print file names or contents (private user data).
find "$MOUNT_ROOT" -maxdepth 1 -type f -print0 > /tmp/sberdisk-probe-paths
if [ ! -s /tmp/sberdisk-probe-paths ]; then
  echo NO_ROOT_FILES
  exit 2
fi
# Select first file, preserve potentially unusual file names using NUL.
IFS= read -r -d '' selected < /tmp/sberdisk-probe-paths
rm -f /tmp/sberdisk-probe-paths
if head -c 4096 "$selected" > /dev/null; then
  echo LIVE_FUSE_READ_4K_OK
else
  echo LIVE_FUSE_READ_4K_FAILED
  exit 1
fi
if dd if="$selected" of=/dev/null bs=65536 skip=64 count=1 status=none; then
    echo LIVE_FUSE_RANDOM_READ_4M_OK
else
    echo LIVE_FUSE_RANDOM_READ_4M_FAILED
    exit 1
fi
