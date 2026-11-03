#!/bin/sh
set -eu
BASE=$(mktemp -d /tmp/chunkfuse-v91.XXXXXXXX)
MNT="$BASE/mnt"
STATE="$BASE/state"
CLOUD="$BASE/cloud"
BIN=/tmp/chunkfuse-v91
PROBE=/project/integrations/chunkfuse/testdata/v91_tree_probe.go
mkdir -p "$MNT" "$STATE" "$CLOUD"
pid=""
cleanup(){
 if mountpoint -q "$MNT"; then fusermount3 -uz "$MNT" || true; fi
 if [ -n "$pid" ];then kill "$pid" 2>/dev/null || true;wait "$pid" 2>/dev/null || true;fi
 rm -rf "$BASE"
}
trap cleanup EXIT INT TERM
mount_fs(){
 "$BIN" -multi -mountpoint "$MNT" -state "$STATE" -offline-cloud "$CLOUD" -block-bytes 262144 -stage-max-bytes 1048576 >>"$BASE/mount.log" 2>&1 &
 pid=$!
 i=0
 while ! mountpoint -q "$MNT";do
  i=$((i+1))
  if [ "$i" -ge 50 ];then cat "$BASE/mount.log";exit 1;fi
  sleep 0.2
 done
}
stop_fs(){
 fusermount3 -u "$MNT"
 wait "$pid" || true
 pid=""
}
mount_fs
# A zero-statfs default makes real torrent clients reject download folders.
[ "$(stat -f -c '%a' "$MNT")" -gt 0 ]
echo V94_FUSE_NONZERO_FREE_SPACE_PASS
go run "$PROBE" -root "$MNT" -mode write
stop_fs
mount_fs
go run "$PROBE" -root "$MNT" -mode verify
go run "$PROBE" -root "$MNT" -mode edit
stop_fs
mount_fs
go run "$PROBE" -root "$MNT" -mode final
go run "$PROBE" -root "$MNT" -mode crashwrite
kill -9 "$pid"
wait "$pid" 2>/dev/null || true
pid=""
fusermount3 -uz "$MNT"
mount_fs
go run "$PROBE" -root "$MNT" -mode crashverify
echo V91_REAL_FUSE_MULTIFILE_RESTART_CRASH_PASS
stop_fs
