#!/bin/sh
# Live provider acceptance, opt-in only. Run in a disposable container whose
# token was securely provided by the operator, never copied from production.
# Never upload personal user files: 256 KiB synthetic fixture, unique sandbox.
set -eu
test "${SBERDISK_V43_APPROVE_CLOUD_WRITES:-}" = YES || {
 echo V43_CLOUD_WRITES_NOT_APPROVED; exit 64;
}
root="${SBERDISK_V43_SANDBOX_ROOT:-}"
case "$root" in
 /_go_sberdisk_rwtest_v43[a-zA-Z0-9_]*) ;;
 *) echo V43_UNSAFE_SANDBOX_ROOT; exit 64 ;;
esac
test "${#root}" -ge 31 || exit 64
test -s /run/sberdisk/token.json || { echo V43_TOKEN_UNAVAILABLE; exit 65; }
test -d /rw-journal && test -d /rw-cache || exit 65
test -x /opt/sberdisk-v43/rclone && test -x /opt/sberdisk-v43/sberdisk-rwtest || exit 65
export RCLONE_PLUGIN_PATH=/opt/sberdisk-v43
export RCLONE_CONFIG=/tmp/v43-rclone.conf
rclone=/opt/sberdisk-v43/rclone
sdk=/opt/sberdisk-v43/sberdisk-rwtest
test "$($rclone --config "$RCLONE_CONFIG" config show rwlab | grep -c sberdisk_rw_test)" -eq 1 || exit 65
# The SDK smoke creates ONLY this unique sandbox and cleans its probe file.
"$sdk" -approve-test-cloud-writes -sandbox-root "$root" -journal-dir /rw-journal -token-file /run/sberdisk/token.json
echo V43_LIVE_SANDBOX_SDK_UPLOAD_AND_DELETE_PASS
command() { "$rclone" --config "$RCLONE_CONFIG" --cache-dir /rw-cache --retries 1 --low-level-retries 1 --checkers 1 --transfers 1 "$@"; }
command mkdir rwlab:alpha
command mkdir rwlab:beta
echo V43_LIVE_PLUGIN_MKDIR_PASS
test ! -e /tmp/v43-cloud-src.bin
dd if=/dev/urandom of=/tmp/v43-cloud-src.bin bs=1024 count=256 2>/dev/null
command copyto /tmp/v43-cloud-src.bin rwlab:alpha/source.bin
command copyto rwlab:alpha/source.bin /tmp/v43-cloud-uploaded.bin
cmp -s /tmp/v43-cloud-src.bin /tmp/v43-cloud-uploaded.bin
echo V43_LIVE_PLUGIN_UPLOAD_AND_SHA256_READBACK_PASS
# Same-directory server-side rename.
command moveto rwlab:alpha/source.bin rwlab:alpha/renamed.bin
command copyto rwlab:alpha/renamed.bin /tmp/v43-cloud-renamed.bin
cmp -s /tmp/v43-cloud-src.bin /tmp/v43-cloud-renamed.bin
echo V43_LIVE_PLUGIN_RENAME_AND_SHA256_PASS
# Cross-directory, same-basename server-side copy.
command copyto rwlab:alpha/renamed.bin rwlab:beta/renamed.bin
command copyto rwlab:beta/renamed.bin /tmp/v43-cloud-copied.bin
cmp -s /tmp/v43-cloud-src.bin /tmp/v43-cloud-copied.bin
echo V43_LIVE_PLUGIN_COPY_AND_SHA256_PASS
# Cross-directory, same-basename move.
command moveto rwlab:beta/renamed.bin rwlab:renamed.bin
command copyto rwlab:renamed.bin /tmp/v43-cloud-moved.bin
cmp -s /tmp/v43-cloud-src.bin /tmp/v43-cloud-moved.bin
echo V43_LIVE_PLUGIN_MOVE_AND_SHA256_PASS
# ONLY exact synthetic targets, after all successful verifications.
command deletefile rwlab:renamed.bin
command deletefile rwlab:alpha/renamed.bin
command rmdir rwlab:alpha
command rmdir rwlab:beta
test "$(find /rw-journal -type f -name '*.pending' | wc -l)" -eq 0 || {
 echo V43_PENDING_QUARANTINE_RETAINED; exit 72;
}
echo V43_LIVE_PLUGIN_DELETE_AND_CLEANUP_PASS
echo V43_LIVE_RCLONE_PLUGIN_RW_CYCLE_PASS
# An empty unique sandbox root is intentionally retained.
