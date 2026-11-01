#!/bin/sh
# Synthetic-only fixture to fill freshly created Docker test volumes.
set -eu
test "${SBERDISK_V35_OFFLINE_CONFIG:-}" = 1
cat > /etc/sberdisk/rclone.conf <<'INI'
[sberdisk]
type = sberdisk
token_file = /run/secrets/sberdisk-token.json
insecure_skip_verify = false
INI
cat > /run/secrets/htpasswd <<'PASS'
viewer:$2y$10$K/b3mVXUA6X857TOTYIL9.Lbaeg9oBjMQwUX5NefpVUCcYP0Z5KY2
PASS
printf '%s\n' 'this-is-synthetic-not-an-actual-JWT' > /run/secrets/sberdisk-token.json
chmod 644 /etc/sberdisk/rclone.conf
chmod 640 /run/secrets/htpasswd /run/secrets/sberdisk-token.json
chown 65532:65532 /run/secrets/htpasswd /run/secrets/sberdisk-token.json
echo V35_SYNTHETIC_CONFIG_FIXTURE_PASS
