#!/bin/sh
# Real rclone WebDAV GET/PROPFIND/PUT/DELETE test with local backend only.
set -eu
test "${SBERDISK_V26_OFFLINE_GATEWAY:-}" = 1
mkdir -p /fixture
printf 'V26-offline-readonly-fixture\n' > /fixture/sample.txt
# rclone's own public TEST bcrypt fixture: bcrypt/bcrypt (NOT production).
cat > /tmp/v26-htpasswd <<'HTPASSWD'
bcrypt:$2y$10$K/b3mVXUA6X857TOTYIL9.Lbaeg9oBjMQwUX5NefpVUCcYP0Z5KY2
HTPASSWD
chmod 600 /tmp/v26-htpasswd
: > /tmp/v26-rclone.conf
/opt/sberdisk-v26-ro-webdav serve webdav /fixture \
 --config /tmp/v26-rclone.conf \
 --addr 127.0.0.1:8686 \
 --htpasswd /tmp/v26-htpasswd \
 --vfs-cache-mode off \
 --read-only \
 --log-level ERROR > /tmp/v26-server.log 2>&1 &
pid=$!
if /opt/sberdisk-v26-webdav-probe; then
 kill "$pid" 2>/dev/null || true
 wait "$pid" 2>/dev/null || true
 echo V26_OFFLINE_GATEWAY_ACCEPTANCE_PASS
else
 code=$?
 tail -30 /tmp/v26-server.log
 kill "$pid" 2>/dev/null || true
 wait "$pid" 2>/dev/null || true
 exit "$code"
fi
