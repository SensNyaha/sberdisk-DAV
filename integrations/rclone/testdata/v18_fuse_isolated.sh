#!/usr/bin/env bash
# Explicit Linux FUSE fault-injection ONLY inside isolated --network none
# container, on fresh v18 Docker volumes and never on /mnt/sberdisk.
set -euo pipefail
phase="${1:-}"
case "$phase" in prepare|recover) ;; *) echo 'V18_INVALID_PHASE' >&2; exit 2;; esac
: "${SBERDISK_V18_OFFLINE_FUSE:?required}"
: "${SBERDISK_V17_OFFLINE_LAB:?required}"
: "${SBERDISK_OFFLINE_RW_TEST:?required}"
journal=/v18-journal
cache=/v18-vfs-cache
mock=/tmp/sberdisk-mock-rw/v18
mnt=/mnt/sberdisk-v18-offline
mkdir -p "$mnt"
chmod 700 "$journal" "$cache" "$mock"
if mountpoint -q "$mnt"; then echo 'V18_MOUNTPOINT_ALREADY_OCCUPIED' >&2; exit 3; fi
if test "$phase" = prepare; then
  test -z "$(ls -A "$journal")"
  test -z "$(ls -A "$mock")"
else
  test -f "$journal/v18-events.log"
  test "$(grep -c '^SESSION$' "$journal/v18-events.log")" -eq 1
  find "$journal" -maxdepth 1 -name '*.pending' -type f | grep -q .
fi
echo '[v18]' >/opt/sberdisk-v18.conf
echo 'type = sberdisk_v18_offline' >>/opt/sberdisk-v18.conf
/opt/sberdisk-v18-fuse-lab mount v18: "$mnt" --config /opt/sberdisk-v18.conf \
  --cache-dir "$cache" --vfs-cache-mode=writes --vfs-write-back=5s \
  --poll-interval=0s --log-level=ERROR >"$journal/v18-fuse-$phase.stdout.log" 2>&1 &
pid=$!
for i in $(seq 1 100); do
  if mountpoint -q "$mnt"; then break; fi
  if ! kill -0 "$pid" 2>/dev/null; then cat "$journal/v18-fuse-$phase.stdout.log"; exit 4; fi
  sleep 0.1
done
mountpoint -q "$mnt" || { echo V18_FUSE_MOUNT_FAILED >&2; exit 5; }
findmnt -T "$mnt" -o FSTYPE,OPTIONS
echo "V18_REAL_FUSE_MOUNTED_PHASE_$phase"
if test "$phase" = prepare; then
  dd if=/dev/zero of="$mnt/v18-fuse-pending-1mib.bin" bs=1048576 count=1 status=none
  test "$(stat -c %s "$mnt/v18-fuse-pending-1mib.bin")" -eq 1048576
fi
want=1
if test "$phase" = recover; then want=3; fi
for i in $(seq 1 200); do
  tries=$(grep -c '^PUT$' "$journal/v18-events.log" 2>/dev/null || true)
  blocked=$(grep -c '^BLOCK$' "$journal/v18-events.log" 2>/dev/null || true)
  if test "${tries:-0}" -ge "$want" && \
     test "${blocked:-0}" -ge "$want"; then break; fi
  sleep 0.1
done
sessions=$(grep -c '^SESSION$' "$journal/v18-events.log" 2>/dev/null || true)
multi=$(grep -c '^MULTIPART$' "$journal/v18-events.log" 2>/dev/null || true)
gets=$(grep -c '^GET$' "$journal/v18-events.log" 2>/dev/null || true)
tries=$(grep -c '^PUT$' "$journal/v18-events.log" 2>/dev/null || true)
blocked=$(grep -c '^BLOCK$' "$journal/v18-events.log" 2>/dev/null || true)
test "$sessions" -eq 1 || { echo "V18_EXTRA_SESSIONS=$sessions"; exit 6; }
test "$multi" -eq 0 || { echo "V18_MULTIPART=$multi"; exit 7; }
test "$gets" -eq 1 || { echo "V18_EXTRA_GETS=$gets"; exit 9; }
test "$blocked" -ge "$want" || { echo "V18_BLOCKED=$blocked"; exit 8; }
test ! -e "$mock/v18-fuse-pending-1mib.bin"
cache_file=$(find "$cache/vfs" -type f -name "v18-fuse-pending-1mib.bin" -print -quit)
test -n "$cache_file" || { echo V18_CACHED_BYTES_MISSING; exit 10; }
test "$(stat -c %s "$cache_file")" -eq 1048576
expected_hash=30e14955ebf1352266dc2ff8067e68104607e750abb9d3b36582b8af909fcb58
test "$(sha256sum "$cache_file" | cut -d " " -f1)" = "$expected_hash" || { echo V18_CACHE_DIGEST_MISMATCH; exit 11; }
test -f "$journal/v18-events.log"
test "$(find "$journal" -maxdepth 1 -name '*.pending' -type f | wc -l)" -eq 1
echo "V18_FUSE_SDK_QUARANTINE_PHASE_$phase PASS sessions=$sessions attempts=$tries blocked=$blocked cache_sha256=$expected_hash"
# Terminate only the dedicated lab process. This is a process-death
# simulation: no unmount or cache cleanup should run.
kill -9 "$pid" 2>/dev/null || true
wait "$pid" 2>/dev/null || true
echo "V18_LAB_PROCESS_CRASHED_PHASE_$phase"
