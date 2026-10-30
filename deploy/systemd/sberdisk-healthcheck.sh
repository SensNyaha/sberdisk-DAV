#!/usr/bin/env bash
# Non-destructive and credential-safe health probe for native rclone plugin.
# It checks the mount and a live directory listing without leaking names.
set -euo pipefail
mount_path="${SBERDISK_MOUNT_PATH:-/mnt/sberdisk}"
bin="${SBERDISK_RCLONE_BIN:-/opt/sberdisk-plugin-current/rclone}"
export RCLONE_PLUGIN_PATH="${RCLONE_PLUGIN_PATH:-/opt/sberdisk-plugin-current}"
export RCLONE_CONFIG="${RCLONE_CONFIG:-/home/sberdisk/.config/rclone/rclone.conf}"
if [[ ! -x "$bin" || ! -r "$RCLONE_CONFIG" ]]; then
    echo 'SBERDISK_HEALTH_NOT_CONFIGURED'
    exit 1
fi
filesystem=$(findmnt -n -T "$mount_path" -o FSTYPE)
if [[ "$filesystem" != "fuse.rclone" ]]; then
    echo 'SBERDISK_HEALTH_NOT_MOUNTED'
    exit 1
fi
if ! timeout 25 "$bin" lsf sber: --max-depth 1 >/dev/null 2>&1; then
    echo 'SBERDISK_HEALTH_API_FAILED'
    exit 1
fi
echo 'SBERDISK_HEALTH_OK'
