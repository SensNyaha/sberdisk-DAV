#!/usr/bin/env bash
set -Eeuo pipefail
export RCLONE_CONFIG=/tmp/sberdisk-rwlab.conf
export RCLONE_PLUGIN_PATH=/opt/sberdisk-rwtest-v7
rclone=/opt/sberdisk-rwtest-v7/rclone
source=/tmp/sberdisk-direct-small-source.bin
dest=/tmp/sberdisk-direct-small-readback.bin
remote=rwlab:har447m-20261031v4/direct-4m-20261031-v7.bin
dd if=/dev/urandom of="$source" bs=1M count=4 status=none
echo "DIRECT_SMALL_START"
"$rclone" copyto "$source" "$remote" --retries=1 --transfers=1 --checkers=1 --log-level INFO --log-file /tmp/sberdisk-direct-small-v6.log
echo "DIRECT_SMALL_UPLOAD_ACCEPTED"
"$rclone" copyto "$remote" "$dest" --retries=1 --transfers=1 --checkers=1
cmp "$source" "$dest"
echo "DIRECT_SMALL_INDEPENDENT_SHA256_PASS"
"$rclone" deletefile "$remote"
rm -f "$source" "$dest"
echo "DIRECT_SMALL_CLEANUP_PASS"
