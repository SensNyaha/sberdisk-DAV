#!/usr/bin/env bash
set -Eeuo pipefail
# Operator is on a metered mobile connection: do not run >100 MB fixtures.
# This historical stress test needs an explicit fresh opt-in after broadband returns.
if [[ "${SBERDISK_ALLOW_TEST_OVER_100MB:-}" != "YES" ]]; then
  echo "BLOCKED: large test exceeds current 100 MB per-file limit"
  exit 66
fi
export RCLONE_CONFIG=/tmp/sberdisk-rwlab.conf
export RCLONE_PLUGIN_PATH=/opt/sberdisk-rwtest-v7
rclone=/opt/sberdisk-rwtest-v7/rclone
src=/root/.cache/rclone/vfs/rwlab/_go_sberdisk_rwtest_20261031a1b2c3d4/har447m-20261031v4/blob.bin
remote=rwlab:har447m-20261031v4/direct-447m-20261031-v7.bin
dest=/tmp/sberdisk-direct-447m-readback.bin
bytes=469287776
test "$(stat -c %s "$src")" -eq "$bytes"
test ! -e "$dest"
start="$(date +%s)"
echo DIRECT_447M_START
timeout 1350s "$rclone" copyto "$src" "$remote" --transfers=1 --checkers=1 --retries=1 --log-level INFO --log-file=/tmp/sberdisk-direct-447m-v7-upload.log
echo DIRECT_447M_UPLOAD_ACCEPTED
timeout 1100s "$rclone" copyto "$remote" "$dest" --transfers=1 --checkers=1 --retries=1 --log-level INFO --log-file=/tmp/sberdisk-direct-447m-v7-download.log
test "$(stat -c %s "$dest")" -eq "$bytes"
cmp "$src" "$dest"
echo DIRECT_447M_INDEPENDENT_READBACK_SHA256_PASS
echo DIRECT_447M_ELAPSED_SECONDS="$(( $(date +%s) - start ))"
"$rclone" deletefile "$remote"
rm -f "$dest"
echo DIRECT_447M_CLOUD_CLEANUP_PASS
