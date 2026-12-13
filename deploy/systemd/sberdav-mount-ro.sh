#!/bin/sh
set -eu

if [ "$#" -ne 4 ]; then
    echo 'Usage: sberdav-mount-ro RELEASE CONFIG MOUNTPOINT TOKEN_CREDENTIAL' >&2
    exit 2
fi

# Resolve the selector once so the host and plugin come from the same
# immutable release even if the operator switches the selector at startup.
release=$(readlink -e -- "$1")
plugin_dir="$release/plugins-ro"
if [ ! -x "$release/bin/rclone" ] ||
   [ ! -r "$plugin_dir/librcloneplugin_backend_sberdisk.so" ] ||
   [ ! -r "$2" ] || [ ! -d "$3" ] || [ ! -r "$4" ]; then
    echo 'SBERDAV_RO_MOUNT_INPUT_MISSING' >&2
    exit 1
fi

export RCLONE_PLUGIN_PATH="$plugin_dir"
export RCLONE_CONFIG_SBER_TOKEN_FILE="$4"
exec "$release/bin/rclone" mount sber: "$3" --config "$2" --read-only --vfs-cache-mode=off
