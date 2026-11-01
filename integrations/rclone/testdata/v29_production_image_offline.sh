#!/bin/sh
# v29 acceptance: EXACT production image binary (not a dev build),
# no JWT, isolated network, rootless, read-only container FS.
set -eu
test "${SBERDISK_V29_OFFLINE_GATEWAY:-}" = 1
test "$(id -u)" = 65532
test "$(id -g)" = 65532
printf 'V26-offline-readonly-fixture\n' > /fixture/sample.txt
cat > /tmp/v29-htpasswd <<'HTPASSWD'
bcrypt:$2y$10$K/b3mVXUA6X857TOTYIL9.Lbaeg9oBjMQwUX5NefpVUCcYP0Z5KY2
HTPASSWD
chmod 600 /tmp/v29-htpasswd
: > /tmp/v29-rclone.conf
/usr/local/bin/sberdisk-ro-webdav serve webdav /fixture \
 --config /tmp/v29-rclone.conf \
 --addr 127.0.0.1:8686 \
 --htpasswd /tmp/v29-htpasswd \
 --vfs-cache-mode off \
 --read-only \
 --log-level ERROR > /tmp/v29-webdav.log 2>&1 &
pid=$!
if /opt/sberdisk-v26-webdav-probe; then
 kill "$pid" 2>/dev/null || true
 wait "$pid" 2>/dev/null || true
 echo V29_ACTUAL_PRODUCTION_IMAGE_READONLY_DAV_PASS
else
 status=$?
 tail -30 /tmp/v29-webdav.log
 kill "$pid" 2>/dev/null || true
 wait "$pid" 2>/dev/null || true
 exit "$status"
fi
