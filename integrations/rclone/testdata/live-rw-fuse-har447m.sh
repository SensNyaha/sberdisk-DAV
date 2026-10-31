#!/usr/bin/env bash
set -Eeuo pipefail
# Operator is on a metered mobile connection: do not run >100 MB fixtures.
# This historical stress test needs an explicit fresh opt-in after broadband returns.
if [[ "${SBERDISK_ALLOW_TEST_OVER_100MB:-}" != "YES" ]]; then
  echo "BLOCKED: large test exceeds current 100 MB per-file limit"
  exit 66
fi
export RCLONE_CONFIG=/tmp/sberdisk-rwlab.conf
export RCLONE_PLUGIN_PATH=/opt/sberdisk-rwtest-v4
rclone=/opt/sberdisk-rwtest-v4/rclone
root=/mnt/sberdisk-rw-test
folder=har447m-20261031v4
source_file=/tmp/sberdisk-har447m-source.bin
readback=/tmp/sberdisk-har447m-readback
bytes=469287776
if [ -e "$root/$folder" ]; then
 echo "REFUSING_EXISTING_TEST_FOLDER";exit 10
fi
if [ "$(df -Pk /tmp | awk 'NR==2{print $4}')" -lt 3145728 ]; then
 echo "INSUFFICIENT_LOCAL_DISK_FOR_TEST";exit 11
fi
echo "TEST_LIMITS"
cat /sys/fs/cgroup/cpu.max /sys/fs/cgroup/memory.max /sys/fs/cgroup/memory.swap.max
echo "GENERATING_RANDOM_FILE_BYTES=$bytes"
dd if=/dev/urandom of="$source_file" bs=1048576 count=447 status=none
head -c 574304 /dev/urandom >> "$source_file"
test "$(stat -c %s "$source_file")" -eq "$bytes"
source_hash="$(sha256sum "$source_file" | cut -d ' ' -f1)"
echo "LOCAL_SOURCE_READY"
mkdir "$root/$folder"
echo "SANDBOX_SUBFOLDER_CREATED"
started="$(date +%s)"
cp "$source_file" "$root/$folder/blob.bin"
echo "FUSE_COPY_RETURNED"
found=false
for attempt in $(seq 1 70); do
  if timeout 25s "$rclone" lsf "rwlab:$folder/" --files-only --max-depth 1 2>/dev/null | grep -qx 'blob.bin'; then
    found=true;break
  fi
  sleep 5
done
if [ "$found" != true ]; then echo "UPLOAD_NOT_VISIBLE_FROM_FRESH_RCLONE";exit 12;fi
echo "REMOTE_FILE_VISIBLE"
mkdir -p "$readback"
timeout 850s "$rclone" copy "rwlab:$folder/" "$readback" --transfers=1 --checkers=1 --retries=1
test "$(stat -c %s "$readback/blob.bin")" -eq "$bytes"
actual_hash="$(sha256sum "$readback/blob.bin" | cut -d ' ' -f1)"
if [ "$source_hash" != "$actual_hash" ]; then
 echo "INDEPENDENT_DOWNLOAD_SHA256_MISMATCH";exit 13
fi
echo "REAL_447_55_MIB_UPLOAD_DOWNLOAD_SHA256_PASS"
echo "TOTAL_RW_ROUNDTRIP_SECONDS=$(( $(date +%s) - started ))"
rm "$root/$folder/blob.bin"
rmdir "$root/$folder"
if timeout 30s "$rclone" lsf "rwlab:" --max-depth 1 2>/dev/null | grep -Fxq "$folder/"; then
 echo "CLOUD_DIRECTORY_NOT_CONFIRMED_REMOVED";exit 14
fi
rm -f "$source_file"
rm -rf "$readback"
echo "RW_BIG_FILE_TEST_CLEANED"
echo "SBERDISK_REAL_469287776_BYTE_FUSE_RW_PASS"
