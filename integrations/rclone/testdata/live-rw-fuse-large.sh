#!/usr/bin/env bash
set -Eeuo pipefail
export RCLONE_CONFIG=/tmp/sberdisk-rwlab.conf
export RCLONE_PLUGIN_PATH=/opt/sberdisk-rwtest-v2
rclone=/opt/sberdisk-rwtest-v2/rclone
fuse=/mnt/sberdisk-rw-test
source=/tmp/sberdisk-rw-large-src.bin
target=/tmp/sberdisk-rw-large-down
dd if=/dev/urandom of="$source" bs=1M count=32 status=none
mkdir -p "$target"
mkdir "$fuse/large-smoke"
t0="$(date +%s)"
cp "$source" "$fuse/large-smoke/blob.bin"
echo LARGE_32M_LOCAL_FUSE_WRITE_ACCEPTED
for attempt in $(seq 1 25); do
 if timeout 100s "$rclone" copy rwlab:large-smoke/ "$target" >/dev/null 2>&1; then
   if test -f "$target/blob.bin" && cmp -s "$source" "$target/blob.bin"; then
     break
   fi
 fi
 sleep 3
done
cmp "$source" "$target/blob.bin"
echo LARGE_32M_INDEPENDENT_CLOUD_READBACK_PASS
echo LARGE_32M_ELAPSED_SECONDS="$(( $(date +%s) - t0 ))"
rm "$fuse/large-smoke/blob.bin"
rmdir "$fuse/large-smoke"
rm -rf "$source" "$target"
echo LARGE_32M_CLOUD_FUSE_CLEANUP_PASS
