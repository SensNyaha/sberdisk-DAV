#!/bin/bash
set -u
# Do not print file names or contents (private user data).
find /mnt/sberdisk -maxdepth 1 -type f -print0 > /tmp/sberdisk-probe-paths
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
