#!/bin/bash
set -Eeuo pipefail
export RCLONE_CONFIG=/tmp/sberdisk-rwlab.conf
export RCLONE_PLUGIN_PATH=/opt/sberdisk-rwtest-v4
fuse=/mnt/sberdisk-rw-test
rclone=/opt/sberdisk-rwtest-v4/rclone
test ! -e "$fuse/v4-small-diagnostic/x.txt"
mkdir -p "$fuse/v4-small-diagnostic"
printf 'small exact length test\n' > "$fuse/v4-small-diagnostic/x.txt"
sleep 8
timeout 60s "$rclone" copy "rwlab:v4-small-diagnostic/" /tmp/sberdisk-v4-small-readback --retries=1
cmp "$fuse/v4-small-diagnostic/x.txt" /tmp/sberdisk-v4-small-readback/x.txt
echo SMALL_V4_INDEPENDENT_CLOUD_READBACK_OK
rm "$fuse/v4-small-diagnostic/x.txt"
rmdir "$fuse/v4-small-diagnostic"
rm -rf /tmp/sberdisk-v4-small-readback
echo SMALL_EXACT_CONTENT_LENGTH_RW_CLEANED
