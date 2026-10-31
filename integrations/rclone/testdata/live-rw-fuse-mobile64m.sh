#!/usr/bin/env bash
set -Eeuo pipefail
export RCLONE_CONFIG=/tmp/sberdisk-rwlab.conf
export RCLONE_PLUGIN_PATH=/opt/sberdisk-rwtest-v7
rclone=/opt/sberdisk-rwtest-v7/rclone
root=/mnt/sberdisk-rw-test
folder=rwt64-20261031-mobile01
src=/tmp/sberdisk-mobile64-source.bin
dst=/tmp/sberdisk-mobile64-readback.bin
size=67108864
test ! -e "$root/$folder"
test ! -e "$src"
test ! -e "$dst"
echo "START_64_MIB_MOBILE_SINGLE_TRIAL"
head -c "$size" /dev/urandom > "$src"
test "$(stat -c %s "$src")" -eq "$size"
mkdir "$root/$folder"
start="$(date +%s)"
cp "$src" "$root/$folder/test64.bin"
echo "FUSE_WRITE_ACCEPTED_NOT_YET_CLOUD_CONFIRMED"
found=0
for attempt in $(seq 1 48); do
 if timeout 12s "$rclone" lsf "rwlab:$folder/" --files-only --max-depth 1 2>/dev/null | grep -qx 'test64.bin'; then
   found=1
   break
 fi
 sleep 5
done
if test "$found" != 1; then
 echo "FAIL_CLOUD_FILE_NOT_VISIBLE_WITHIN_LIMIT"
 exit 24
fi
echo "INDEPENDENT_CLOUD_FILE_VISIBLE"
timeout 180s "$rclone" copyto "rwlab:$folder/test64.bin" "$dst" --retries=1
test "$(stat -c %s "$dst")" -eq "$size"
cmp "$src" "$dst"
echo "CLOUD_SHA256_EQUIVALENT_BYTEWISE_PASS"
echo "TOTAL_SECONDS=$(( $(date +%s) - start ))"
rm "$root/$folder/test64.bin"
rmdir "$root/$folder"
rm -f "$src" "$dst"
if timeout 12s "$rclone" lsf rwlab: --max-depth 1 2>/dev/null | grep -Fxq "$folder/"; then
 echo "ERROR_CLOUD_TEST_FOLDER_STILL_EXISTS"
 exit 27
fi
echo "TEST_OBJECTS_CLEANED"
echo "REAL_FUSE_64M_MOBILE_SINGLE_TRIAL_PASS"
