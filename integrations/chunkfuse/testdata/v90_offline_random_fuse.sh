#!/bin/sh
set -eu
# Run only inside the dedicated Ubuntu Docker development container.
# No token or cloud network access. Uses local distinct cloud-emulation root.
BASE=$(mktemp -d /tmp/chunkfuse-v90.XXXXXXXX)
MNT="$BASE/mnt"
STATE="$BASE/journal"
CLOUD="$BASE/cloud"
BIN=/tmp/chunkfuse-v90
PROBE=/project/integrations/rclone/testdata/v89_random_offset_probe.go
mkdir -p "$MNT" "$STATE" "$CLOUD"
pid=""
cleanup() {
  if mountpoint -q "$MNT"; then fusermount3 -uz "$MNT" || true; fi
  if [ -n "$pid" ]; then kill "$pid" 2>/dev/null || true; wait "$pid" 2>/dev/null || true; fi
  rm -rf "$BASE"
}
trap cleanup EXIT INT TERM
start_mount() {
  "$BIN" -mountpoint "$MNT" -state "$STATE" -offline-cloud "$CLOUD" -block-bytes 262144 -stage-max-bytes 1048576 >>"$BASE/mount.log" 2>&1 &
  pid=$!
  i=0
  while ! mountpoint -q "$MNT"; do
    i=$((i+1))
    if [ "$i" -ge 40 ]; then cat "$BASE/mount.log"; echo V90_MOUNT_TIMEOUT; exit 1; fi
    sleep 0.2
  done
}
stop_mount() {
  fusermount3 -u "$MNT"
  wait "$pid" || true
  pid=""
}
start_mount
go run "$PROBE" -mode write -target "$MNT/torrent.bin" -hold 1s
go run "$PROBE" -mode verify -target "$MNT/torrent.bin"
if [ "$(find "$CLOUD" -type f | wc -l)" -lt 1 ]; then
 echo V90_NO_REMOTE_OBJECTS
 exit 1
fi
go run /project/integrations/chunkfuse/testdata/v90_check_manifest.go "$STATE/manifest.json"
stop_mount
start_mount
go run "$PROBE" -mode verify -target "$MNT/torrent.bin"
echo V90_REAL_KERNEL_FUSE_RANDOM_WRITE_RESTART_PASS
# A successful WriteAt returns before any remote object is updated.
# Kill the FUSE server without fsync. The durable stage must survive.
go run /project/integrations/chunkfuse/testdata/v90_dirty_crash_probe.go -mode write -target "$MNT/torrent.bin"
kill -9 "$pid"
wait "$pid" 2>/dev/null || true
pid=""
fusermount3 -uz "$MNT"
start_mount
go run /project/integrations/chunkfuse/testdata/v90_dirty_crash_probe.go -mode verify -target "$MNT/torrent.bin"
go run /project/integrations/chunkfuse/testdata/v90_check_manifest.go "$STATE/manifest.json"
echo V90_FUSE_DIRTY_CRASH_RESTART_FSYNC_PASS
stop_mount
