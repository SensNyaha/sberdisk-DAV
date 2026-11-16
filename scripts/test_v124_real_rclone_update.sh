#!/bin/sh
# One-use real-cloud test of the actual dynamically loaded native backend.
# No cloud deletion, rollback, journal reset or implicit retry is performed.
set -eu
test "${SBERDISK_V124_APPROVE_WRITES:-}" = YES || exit 64
root="${SBERDISK_V124_ROOT:-}"
printf '%s\n' "$root" | grep -Eq '^/_go_sberdisk_rwtest_v124_[a-f0-9]{16}$' || exit 64
test -s /run/sberdisk/token.json || exit 65
test -x /opt/rclone/rclone-host || exit 65
test -d /data/journal && test -d /data/cache || exit 65
mkdir -m 700 /data/v124-run || { echo V124_ONE_USE_SCOPE_EXISTS_NO_RESTART; exit 66; }
umask 077
export RCLONE_PLUGIN_PATH=/opt/rclone
config=/run/sberdisk/rclone.conf
cat > "$config" <<EOF
[createonly]
type = sberdisk_rw_test
token_file = /run/sberdisk/token.json
sandbox_root = $root
journal_dir = /data/journal
vfs_cache_dir = /data/cache
replace_with_backup = false

[rw]
type = sberdisk_rw_test
token_file = /run/sberdisk/token.json
sandbox_root = $root
journal_dir = /data/journal
vfs_cache_dir = /data/cache
replace_with_backup = true
EOF
command() {
 /opt/rclone/rclone-host --config "$config" --cache-dir /data/cache --retries 1 --low-level-retries 1 --checkers 1 --transfers 1 --stats 0 "$@"
}
run() {
 stage="$1"; shift
 if ! command "$@" > "/data/v124-run/$stage.log" 2> "/data/v124-run/$stage.stderr.log"; then
  echo "V124_STAGE_FAILED_$stage"; exit 67
 fi
}
head -c 65549 /dev/urandom > /data/v124-run/old.bin
head -c 131109 /dev/urandom > /data/v124-run/new.bin
sha256sum /data/v124-run/old.bin /data/v124-run/new.bin > /data/v124-run/source-sha256.txt
run mkdir mkdir createonly:case
run initial-copy copyto /data/v124-run/old.bin createonly:case/payload.bin
run initial-read copyto createonly:case/payload.bin /data/v124-run/old-readback.bin
cmp /data/v124-run/old.bin /data/v124-run/old-readback.bin
echo V124_REAL_PLUGIN_INITIAL_COPY_BYTES_PASS
if command copyto /data/v124-run/new.bin createonly:case/payload.bin --ignore-times > /data/v124-run/default-rejection.log 2>&1; then
 echo V124_DEFAULT_MODE_UNEXPECTEDLY_OVERWROTE; exit 68
fi
run default-retained copyto createonly:case/payload.bin /data/v124-run/default-retained.bin
cmp /data/v124-run/old.bin /data/v124-run/default-retained.bin
test "$(find /data/journal -name '*.replacement' -type f | wc -l)" -eq 0
test "$(find /data/journal -name '*.pending' -type f | wc -l)" -eq 0
echo V124_REAL_PLUGIN_DEFAULT_REJECTS_UPDATE_ORIGINAL_RETAINED
run replacement copyto /data/v124-run/new.bin rw:case/payload.bin --ignore-times
run replacement-read copyto rw:case/payload.bin /data/v124-run/new-readback.bin
cmp /data/v124-run/new.bin /data/v124-run/new-readback.bin
run listing lsf rw:case --files-only
backup=$(grep -E '^\.go-sberdisk-previous-[a-f0-9]{64}\.bin$' /data/v124-run/listing.log)
test "$(printf '%s\n' "$backup" | wc -l)" -eq 1
test "$(wc -l < /data/v124-run/listing.log)" -eq 2
if grep -q '^\.go-sberdisk-new-' /data/v124-run/listing.log; then
 echo V124_CANDIDATE_NAME_STILL_PRESENT; exit 69
fi
run backup-read copyto "rw:case/$backup" /data/v124-run/backup-readback.bin
cmp /data/v124-run/old.bin /data/v124-run/backup-readback.bin
test "$(find /data/journal -name '*.pending' -type f | wc -l)" -eq 0
test "$(find /data/journal -name '*.replacement' -type f | wc -l)" -eq 1
oldsha=$(sha256sum /data/v124-run/old.bin | cut -d ' ' -f 1)
newsha=$(sha256sum /data/v124-run/new.bin | cut -d ' ' -f 1)
peak=$(cat /sys/fs/cgroup/memory.peak)
printf '{"actual_rclone_plugin":true,"default_update_rejected":true,"new_target_verified":true,"old_backup_verified":true,"retained_versions":2,"pending_markers":0,"deletion_stages":0,"old_sha256":"%s","new_sha256":"%s","memory_peak_bytes":%s}\n' "$oldsha" "$newsha" "$peak" > /data/v124-run/result.json
sync /data/v124-run/result.json
echo V124_REAL_RCLONE_PLUGIN_UPDATE_NEW_AND_BACKUP_BYTES_PASS_NO_DELETE
