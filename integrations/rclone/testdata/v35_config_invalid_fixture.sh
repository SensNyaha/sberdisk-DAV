#!/bin/sh
set -eu
test "${SBERDISK_V35_OFFLINE_CONFIG:-}" = 1
# ONLY a new, isolated test Docker volume is mounted here.
cat > /etc/sberdisk/rclone.conf <<'INI'
[sberdisk]
type = sberdisk
token_file = /run/secrets/sberdisk-token.json
insecure_skip_verify = true
INI
chmod 644 /etc/sberdisk/rclone.conf
echo V35_SYNTHETIC_UNSAFE_CONFIG_FIXTURE_PASS
