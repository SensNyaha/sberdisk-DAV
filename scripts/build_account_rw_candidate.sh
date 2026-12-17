#!/bin/sh
# Linux build/load smoke test, no cloud access or credentials.
set -eu
out=${1:?pass an empty absolute output directory}
case "$out" in /*) ;; *) echo "absolute output directory required" >&2; exit 64;; esac
test -d "$out"
test -z "$(ls -A "$out")"
cd "$(dirname "$0")/../integrations/rclone"
export CGO_ENABLED=1
mkdir "$out/plugins"
go build -mod=readonly -o "$out/rclone" ./cmd/rclone-host
go build -mod=readonly -buildmode=plugin -o "$out/plugins/librcloneplugin_backend_sberdisk_rw.so" ./plugin-rwaccount
go build -mod=readonly -o "$out/sberdisk-rwinspect" ./cmd/sberdisk-rwinspect
RCLONE_PLUGIN_PATH="$out/plugins" "$out/rclone" --config /dev/null config providers > "$out/providers.json"
grep -Eq '"Name":[[:space:]]*"sberdisk_rw"' "$out/providers.json"
printf '%s\n' 'ACCOUNT_RW_PLUGIN_LOAD_OK'
