#!/bin/sh
# Actual rootless production image, actual rclone WebDAV, network none.
# Input is 8 MiB of synthetic random bytes, never provider data.
set -eu
test "${SBERDISK_V39_OFFLINE_STREAM:-}" = 1
test "$(id -u)" = 65532 && test "$(id -g)" = 65532
dd if=/dev/urandom of=/fixture/video.bin bs=1048576 count=8 2>/dev/null
cat >/tmp/v39-htpasswd <<'HTPASSWD'
bcrypt:$2y$10$K/b3mVXUA6X857TOTYIL9.Lbaeg9oBjMQwUX5NefpVUCcYP0Z5KY2
HTPASSWD
chmod 600 /tmp/v39-htpasswd
: >/tmp/v39-rclone.conf
/usr/local/bin/sberdisk-ro-webdav serve webdav /fixture \
 --config /tmp/v39-rclone.conf \
 --addr 127.0.0.1:8686 \
 --htpasswd /tmp/v39-htpasswd \
 --vfs-cache-mode off --read-only --log-level ERROR \
 >/tmp/v39-server.log 2>&1 &
server_pid=$!
if /opt/v39-stream-probe; then
  kill "$server_pid" 2>/dev/null || true
  wait "$server_pid" 2>/dev/null || true
  echo V39_STANDALONE_OFFLINE_STREAMING_PASS
else
  status=$?
  tail -20 /tmp/v39-server.log
  kill "$server_pid" 2>/dev/null || true
  wait "$server_pid" 2>/dev/null || true
  exit "$status"
fi
