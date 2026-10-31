#!/usr/bin/env bash
set -Eeuo pipefail
export RCLONE_CONFIG=/tmp/sberdisk-rwlab.conf
export RCLONE_PLUGIN_PATH=/opt/sberdisk-rwtest-v3
fuse=/mnt/sberdisk-rw-test
rclone=/opt/sberdisk-rwtest-v3/rclone
test -d "$fuse/v3-check"
test -z "$(ls -A "$fuse/v3-check")"
printf 'cloud RW v3 verified\n' > "$fuse/v3-check/check.txt"
sleep 4
mkdir -p /tmp/sberdisk-v3-independent
"$rclone" copy rwlab:v3-check/ /tmp/sberdisk-v3-independent
cmp "$fuse/v3-check/check.txt" /tmp/sberdisk-v3-independent/check.txt
echo V3_INDEPENDENT_READBACK_PASS
rm "$fuse/v3-check/check.txt"
rmdir "$fuse/v3-check"
rm -rf /tmp/sberdisk-v3-independent
echo FUSE_CLOUD_RW_V3_INDEPENDENT_READBACK_AND_CLEANUP_PASS
