#!/usr/bin/env bash
set -Eeuo pipefail
mount=/mnt/sberdisk-rw-test
rclone=/opt/sberdisk-rwtest-v1/rclone
export RCLONE_CONFIG=/tmp/sberdisk-rwlab.conf
export RCLONE_PLUGIN_PATH=/opt/sberdisk-rwtest-v1
dir="$mount/fuse-smoke"
mkdir "$dir"
echo FUSE_MKDIR_OK

printf 'SberDisk native RW FUSE acceptance 2026-10-31\n' > "$dir/probe.txt"
sleep 5
test "$(cat "$dir/probe.txt")" = "SberDisk native RW FUSE acceptance 2026-10-31"
echo FUSE_WRITE_AND_READ_OK

wanted="$(printf 'SberDisk native RW FUSE acceptance 2026-10-31\n' | sha256sum | cut -d ' ' -f 1)"
actual=""
for i in $(seq 1 10); do
  if actual="$("$rclone" cat rwlab:fuse-smoke/probe.txt 2>/dev/null | sha256sum | cut -d ' ' -f 1)"; then
    if test "$actual" = "$wanted"; then break; fi
  fi
  sleep 1
done
test "$actual" = "$wanted"
echo REAL_CLOUD_SHA256_VIA_FRESH_RCLONE_OK

rm "$dir/probe.txt"
rmdir "$dir"
echo FUSE_REMOVE_AND_RMDIR_OK
echo SBERDISK_REAL_CLOUD_FUSE_RW_ACCEPTANCE_PASS
