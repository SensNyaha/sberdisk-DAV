#!/usr/bin/env bash
set -euo pipefail
umask 077

if [[ "$(uname -s)" != Linux ]]; then
  echo "Linux is required for the rclone FUSE integration" >&2
  exit 1
fi
for tool in go gcc sudo setcap fusermount3 mountpoint findmnt getent awk grep cmp sed seq python3; do
  command -v "$tool" >/dev/null || { echo "required tool missing: $tool" >&2; exit 1; }
done
if [[ ! -c /dev/fuse || ! -r /dev/fuse || ! -w /dev/fuse ]]; then
  echo "read/write kernel FUSE device is required" >&2
  exit 1
fi

repo="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
work="$(mktemp -d /tmp/sberdisk-rclone-fuse-ci.XXXXXXXX)"
host_entry_added=0
mock_pid=""
mount_pid=""
mount_dir="$work/mnt"

cleanup() {
  set +e
  if mountpoint -q "$mount_dir"; then fusermount3 -uz "$mount_dir"; fi
  if [[ -n "$mount_pid" ]]; then kill "$mount_pid" 2>/dev/null; wait "$mount_pid" 2>/dev/null; fi
  if [[ -n "$mock_pid" ]]; then kill "$mock_pid" 2>/dev/null; wait "$mock_pid" 2>/dev/null; fi
  if (( host_entry_added )); then
    sudo sed -i '\|^127\.0\.0\.1[[:space:]]\+apigw\.sberdisk\.ru[[:space:]]*$|d' /etc/hosts
  fi
  if [[ "$work" == /tmp/sberdisk-rclone-fuse-ci.* && -d "$work" ]]; then rm -rf -- "$work"; fi
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

# Fail closed on conflicting host overrides. Never route a fixture token to the real API.
if awk '$1 !~ /^#/ { for (i=2; i<=NF; i++) if ($i == "apigw.sberdisk.ru") { found++; if ($1 != "127.0.0.1") bad=1 } } END { if (bad) exit 2; if (found) exit 0; exit 1 }' /etc/hosts; then
  :
else
  status=$?
  if (( status != 1 )); then echo "conflicting apigw.sberdisk.ru hosts entry" >&2; exit 1; fi
  printf '127.0.0.1 apigw.sberdisk.ru\n' | sudo tee -a /etc/hosts >/dev/null
  host_entry_added=1
fi
if ! getent ahostsv4 apigw.sberdisk.ru | awk '{ if ($1 != "127.0.0.1") bad=1; found++ } END { exit !(found > 0 && !bad) }'; then
  echo "mock API hostname did not resolve exclusively to loopback" >&2
  exit 1
fi

# Do not allow ambient proxy configuration to route the fixture credential.
unset HTTP_PROXY HTTPS_PROXY ALL_PROXY http_proxy https_proxy all_proxy
# Keep the negative host-embedding check independent of runner environment.
unset RCLONE_PLUGIN_PATH
mkdir -p "$work/plugins" "$work/no-plugins" "$work/copied" "$mount_dir"
(
  cd "$repo/integrations/rclone"
  CGO_ENABLED=1 go build -mod=readonly -o "$work/rclone" ./cmd/rclone-host
  CGO_ENABLED=1 go build -mod=readonly -buildmode=plugin -o "$work/plugins/librcloneplugin_backend_sberdisk.so" ./plugin
  CGO_ENABLED=0 go build -mod=readonly -o "$work/mockapi" ./testdata/mockapi
)
sudo setcap cap_net_bind_service=+ep "$work/mockapi"

SBERDISK_MOCK_DIR="$work/mock" "$work/mockapi" >"$work/mock.log" 2>&1 &
mock_pid=$!
ready=0
for _ in $(seq 1 100); do
  if grep -q '^TEST_MOCK_READY$' "$work/mock.log"; then ready=1; break; fi
  if ! kill -0 "$mock_pid" 2>/dev/null; then cat "$work/mock.log" >&2; echo "mock API exited before readiness" >&2; exit 1; fi
  sleep 0.1
done
if (( ! ready )); then cat "$work/mock.log" >&2; echo "mock API readiness timed out" >&2; exit 1; fi

printf '%s\n' '{"authorization":"rclone-fixture-only-not-a-real-jwt"}' >"$work/token.json"
cat >"$work/rclone.conf" <<EOF
[sber]
type = sberdisk
token_file = $work/token.json
EOF
export RCLONE_CONFIG="$work/rclone.conf"
export SSL_CERT_FILE="$work/mock/ca.pem"

"$work/rclone" config providers >"$work/no-plugin.json" 2>&1
if grep -q '"Name": "sberdisk"' "$work/no-plugin.json"; then echo "host unexpectedly embeds the SberDisk backend" >&2; exit 1; fi
export RCLONE_PLUGIN_PATH="$work/plugins"
"$work/rclone" config providers >"$work/providers.json" 2>&1
grep -q '"Name": "sberdisk"' "$work/providers.json"
"$work/rclone" lsf sber: -R >"$work/list.txt"
grep -q 'hello.txt' "$work/list.txt"
grep -q 'nested.txt' "$work/list.txt"
"$work/rclone" copy sber: "$work/copied" --log-level ERROR
printf 'go-sberdisk native plugin fixture\n' | cmp - "$work/copied/hello.txt"
printf 'nested file served via rclone plugin\n' | cmp - "$work/copied/demo/nested.txt"

"$work/rclone" mount sber: "$mount_dir" --read-only --vfs-cache-mode off --log-level ERROR >"$work/mount.log" 2>&1 &
mount_pid=$!
mounted=0
for _ in $(seq 1 200); do
  if mountpoint -q "$mount_dir"; then mounted=1; break; fi
  if ! kill -0 "$mount_pid" 2>/dev/null; then cat "$work/mount.log" >&2; echo "FUSE mount exited before readiness" >&2; exit 1; fi
  sleep 0.1
done
if (( ! mounted )); then cat "$work/mount.log" >&2; echo "FUSE mount readiness timed out" >&2; exit 1; fi
options="$(findmnt -n -o OPTIONS --target "$mount_dir")"
if [[ ",$options," != *,ro,* ]]; then echo "FUSE mount is not read-only" >&2; exit 1; fi
printf 'go-sberdisk native plugin fixture\n' | cmp - "$mount_dir/hello.txt"
printf 'nested file served via rclone plugin\n' | cmp - "$mount_dir/demo/nested.txt"
python3 - "$mount_dir/write-probe" <<'PY'
import errno
import os
import sys

try:
    fd = os.open(sys.argv[1], os.O_WRONLY | os.O_CREAT | os.O_EXCL, 0o600)
except OSError as exc:
    if exc.errno != errno.EROFS:
        raise SystemExit(f"write failed with errno {exc.errno}, expected EROFS")
else:
    os.close(fd)
    os.unlink(sys.argv[1])
    raise SystemExit("read-only FUSE mount accepted a write")
PY
if [[ -e "$mount_dir/write-probe" ]]; then echo "write probe exists after EROFS" >&2; exit 1; fi
fusermount3 -u "$mount_dir"
wait "$mount_pid"
mount_pid=""
echo "RCLONE_PLUGIN_LIST_COPY_FUSE_RO_PASS"
