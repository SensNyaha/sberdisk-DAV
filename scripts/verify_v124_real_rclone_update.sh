#!/bin/sh
# GET-only cloud follow-up for the existing one-use v124 writer fixture.
# This loads the ordinary read-only sberdisk backend, not the RW type.
set -eu
root="${SBERDISK_V124_ROOT:-}"
printf '%s\n' "$root" | grep -Eq '^/_go_sberdisk_rwtest_v124_[a-f0-9]{16}$' || exit 64
test -s /data/v124-run/old.bin && test -s /data/v124-run/new.bin || exit 65
mkdir -m 700 /data/v124-verification || { echo V124_VERIFY_ONE_USE_NO_RESET; exit 66; }
umask 077
export RCLONE_PLUGIN_PATH=/opt/rclone
config=/run/sberdisk/v124-ro.conf
cat > "$config" <<EOF
[ro]
type = sberdisk
token_file = /run/sberdisk/token.json
EOF
command() {
 /opt/rclone/rclone-host --config "$config" --retries 1 --low-level-retries 1 --checkers 1 --transfers 1 --stats 0 "$@"
}
remote="ro:${root#/}/case"
if ! command lsf "$remote" --files-only > /data/v124-verification/listing.txt 2> /data/v124-verification/listing.stderr.log; then
 echo V124_RO_LISTING_FAILED; exit 67
fi
backup=$(grep -E '^\.go-sberdisk-previous-[a-f0-9]{64}\.bin$' /data/v124-verification/listing.txt)
test "$(printf '%s\n' "$backup" | wc -l)" -eq 1
test "$(wc -l < /data/v124-verification/listing.txt)" -eq 2
grep -q 'updates require explicit replace_with_backup=true' /data/v124-run/default-rejection.log
cmp /data/v124-run/old.bin /data/v124-run/default-retained.bin
if ! command copyto "$remote/payload.bin" /data/v124-verification/new.bin > /data/v124-verification/new.stdout.log 2> /data/v124-verification/new.stderr.log; then
 echo V124_RO_NEW_READ_FAILED; exit 68
fi
if ! command copyto "$remote/$backup" /data/v124-verification/backup.bin > /data/v124-verification/backup.stdout.log 2> /data/v124-verification/backup.stderr.log; then
 echo V124_RO_BACKUP_READ_FAILED; exit 68
fi
cmp /data/v124-run/new.bin /data/v124-verification/new.bin
cmp /data/v124-run/old.bin /data/v124-verification/backup.bin
test "$(find /data/journal -name '*.pending' -type f | wc -l)" -eq 0
test "$(find /data/journal -name '*.replacement' -type f | wc -l)" -eq 1
grep -q '"phase":"complete"' /data/journal/*.replacement
oldsha=$(sha256sum /data/v124-run/old.bin | cut -d ' ' -f 1)
newsha=$(sha256sum /data/v124-run/new.bin | cut -d ' ' -f 1)
peak=$(cat /sys/fs/cgroup/memory.peak)
printf '{"actual_rclone_plugin":true,"initial_writer_harness_exit":1,"followup_cloud_readonly_backend":true,"no_update_replay":true,"default_update_rejected":true,"new_target_verified":true,"old_backup_verified":true,"retained_versions":2,"pending_markers":0,"deletion_stages":0,"old_sha256":"%s","new_sha256":"%s","memory_peak_bytes":%s}\n' "$oldsha" "$newsha" "$peak" > /data/v124-verification/result.json
sync /data/v124-verification/result.json
echo V124_FRESH_RO_BACKEND_NEW_AND_BACKUP_BYTES_PASS_NO_UPDATE_REPLAY
