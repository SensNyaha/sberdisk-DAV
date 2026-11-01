#!/bin/sh
# Ensure the custom rclone host registers every CLI verb used by the
# opted-in SberDisk cloud acceptance, without accessing cloud resources.
set -eu
rclone="${1:?path to custom rclone host required}"
test -x "$rclone"
help_output="$("$rclone" --help 2>&1)"
for name in config copyto deletefile lsf mkdir moveto rmdir; do
  if ! printf '%s\n' "$help_output" | grep -Eq "^[[:space:]]+$name[[:space:]]"; then
    printf 'MISSING_RCLONE_VERB=%s\n' "$name" >&2
    exit 1
  fi
done
echo V45_RCLONE_HOST_ALL_LIVE_CYCLE_VERBS_REGISTERED_PASS
