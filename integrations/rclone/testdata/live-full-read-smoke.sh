#!/usr/bin/env bash
# Full-file smoke test through the REAL mounted rclone Go plugin.
# No remote names, data or file hashes are printed or stored.
set -euo pipefail
root="${MOUNT_ROOT:-/mnt/sberdisk}"
best=9223372036854775807
selected=''
while IFS= read -r -d '' file; do
    bytes=$(stat -c %s "$file") || continue
    if (( bytes > 0 && bytes < best && bytes <= 8388608 )); then
        selected="$file"
        best="$bytes"
    fi
done < <(find "$root" -maxdepth 1 -type f -print0)
if [[ -z "$selected" ]]; then
    echo 'NO_ELIGIBLE_FILE_8M_OR_LESS'
    exit 2
fi
readBytes=$(dd if="$selected" bs=262144 status=none | wc -c)
if [[ "$readBytes" != "$best" ]]; then
    echo 'LIVE_FULL_FILE_SIZE_MISMATCH'
    exit 1
fi
echo "LIVE_FULL_FILE_READ_OK bytes=$readBytes"
