#!/usr/bin/env bash
set -Eeuo pipefail
export RCLONE_CONFIG=/tmp/sberdisk-rwlab.conf
export RCLONE_PLUGIN_PATH=/opt/sberdisk-rwtest-v8
rclone=/opt/sberdisk-rwtest-v8/rclone
fuse=/mnt/sberdisk-rw-test
dir=strictname-v8-20261031
src=/tmp/sberdisk-strict-v8-src.bin
dst=/tmp/sberdisk-strict-v8-dst.bin
test ! -e "$fuse/$dir"
test ! -e "$src"
test ! -e "$dst"
head -c 1048576 /dev/urandom > "$src"
mkdir "$fuse/$dir"
cp "$src" "$fuse/$dir/probe.bin"
echo "STRICT_NAME_FUSE_1MIB_LOCAL_WRITE_ACCEPTED"
visible=0
for attempt in $(seq 1 22); do
 if timeout 12s "$rclone" lsf "rwlab:$dir/" --files-only --max-depth 1 2>/dev/null | grep -qx 'probe.bin'; then
  visible=1
  break
 fi
 sleep 2
done
if [[ "$visible" != 1 ]]; then
 echo "STRICT_NAME_FUSE_1MIB_NOT_VISIBLE"
 exit 31
fi
timeout 90s "$rclone" copyto "rwlab:$dir/probe.bin" "$dst" --retries=1
cmp "$src" "$dst"
echo "STRICT_NAME_FUSE_1MIB_INDEPENDENT_CLOUD_READBACK_PASS"
rm "$fuse/$dir/probe.bin"
rmdir "$fuse/$dir"
rm -f "$src" "$dst"
echo "STRICT_NAME_FUSE_1MIB_CLEANUP_PASS"
