#!/usr/bin/env bash
# Isolated rclone PLUGIN integration test; does not use production SberDisk.
set -euo pipefail
umask 077
mkdir -p /tmp/sberdisk-mock /mnt/sberdisk /tmp/sberdisk-copied
printf '%s\n' '{"authorization":"rclone-fixture-only-not-a-real-jwt"}' > /tmp/sberdisk-mock/token.json
cat >/tmp/sberdisk-mock/rclone.conf <<'EOF'
[sber]
type = sberdisk
token_file = /tmp/sberdisk-mock/token.json
EOF
export RCLONE_CONFIG=/tmp/sberdisk-mock/rclone.conf
export RCLONE_PLUGIN_PATH=/opt/rclone/plugins
export SSL_CERT_FILE=/tmp/sberdisk-mock/ca.pem
echo '[PLUGIN] rclone lsf sber: -R'
/opt/rclone/rclone lsf sber: -R
echo '[PLUGIN] rclone copy sber: -> local directory'
/opt/rclone/rclone copy sber: /tmp/sberdisk-copied --log-level ERROR
echo '[PLUGIN] copy results'
find /tmp/sberdisk-copied -type f -print
echo '[PLUGIN] verify file bytes'
printf 'go-sberdisk native plugin fixture\n' | cmp - /tmp/sberdisk-copied/hello.txt
printf 'nested file served via rclone plugin\n' | cmp - /tmp/sberdisk-copied/demo/nested.txt
echo 'COPY_OK'
