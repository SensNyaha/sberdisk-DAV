#!/bin/sh
# This runtime NEVER starts rclone's experimental RW backend.
set -eu
for f in /etc/sberdisk/rclone.conf /run/secrets/sberdisk-token.json /run/secrets/htpasswd; do
  if [ ! -f "$f" ] || [ ! -s "$f" ]; then
    echo 'RO_GATEWAY_MISSING_PRIVATE_CONFIGURATION' >&2
    exit 2
  fi
done
# Validate the complete pinned read-only config and bcrypt-only htpasswd.
# Abort BEFORE starting the listener if unsafe. JWT contents are not read.
if ! /usr/local/bin/sberdisk-roconfig-check; then
  echo 'RO_GATEWAY_UNSAFE_CONFIGURATION' >&2
  exit 2
fi
# Prevent an accidentally public unauthenticated service.
exec /usr/local/bin/sberdisk-ro-webdav \
 serve webdav sberdisk: \
 --config /etc/sberdisk/rclone.conf \
 --addr 0.0.0.0:8686 \
 --htpasswd /run/secrets/htpasswd \
 --read-only \
 --vfs-cache-mode off \
 --log-level NOTICE
