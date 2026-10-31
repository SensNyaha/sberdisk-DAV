#!/usr/bin/env bash
set -Eeuo pipefail
src=/tmp/sberdisk-rwload-source
dst=/tmp/sberdisk-rwload-readback
fuse=/mnt/sberdisk-rw-test/rw-load
rclone=/opt/sberdisk-rwtest-v2/rclone
export RCLONE_CONFIG=/tmp/sberdisk-rwlab.conf
export RCLONE_PLUGIN_PATH=/opt/sberdisk-rwtest-v2
mkdir -p "$src" "$dst"
dd if=/dev/urandom of="$src/a.bin" bs=1M count=4 status=none
dd if=/dev/urandom of="$src/b.bin" bs=1M count=4 status=none
mkdir "$fuse"
echo FUSE_LOAD_FOLDER_CREATED
t0="$(date +%s)"
(cp "$src/a.bin" "$fuse/a.bin") &
p1=$!
(cp "$src/b.bin" "$fuse/b.bin") &
p2=$!
wait "$p1"
wait "$p2"
echo PARALLEL_WRITES_ACCEPTED_BY_FUSE
for attempt in $(seq 1 25); do
 if timeout 18s "$rclone" copy rwlab:rw-load/ "$dst" >/dev/null 2>&1; then
   if test -f "$dst/a.bin" && test -f "$dst/b.bin"; then
      if cmp -s "$src/a.bin" "$dst/a.bin" && cmp -s "$src/b.bin" "$dst/b.bin"; then
        break
      fi
   fi
 fi
 sleep 2
done
cmp "$src/a.bin" "$dst/a.bin"
cmp "$src/b.bin" "$dst/b.bin"
duration="$(( $(date +%s) - t0 ))"
echo PARALLEL_2X4M_REAL_CLOUD_SHA256_PASS
echo RW_TOTAL_ELAPSED_SECONDS="$duration"
rm "$fuse/a.bin" "$fuse/b.bin"
rmdir "$fuse"
echo FUSE_PARALLEL_TEST_CLEANED
rm -rf "$src" "$dst"
test ! -e "$fuse"
echo PARALLEL_RW_CLOUD_FUSE_PASS
