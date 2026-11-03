#!/bin/sh
set -eu
BASE=$(mktemp -d /tmp/chunkfuse-v92.XXXXXXXX)
MNT="$BASE/mnt"
STATE="$BASE/state"
CLOUD="$BASE/cloud"
BIN=/tmp/chunkfuse-v92
PROBE=/project/integrations/chunkfuse/testdata/v91_tree_probe.go
mkdir -p "$MNT" "$STATE" "$CLOUD"
pid=""
cleanup(){
 if mountpoint -q "$MNT";then fusermount3 -uz "$MNT" || true;fi
 if [ -n "$pid" ];then kill "$pid" 2>/dev/null || true;wait "$pid" 2>/dev/null || true;fi
 rm -rf "$BASE"
}
trap cleanup EXIT INT TERM
start_fs(){
 "$BIN" -multi -mountpoint "$MNT" -state "$STATE" -offline-cloud "$CLOUD" -block-bytes 262144 -stage-max-bytes 1048576 >>"$BASE/log" 2>&1 &
 pid=$!
 i=0
 while ! mountpoint -q "$MNT";do
  i=$((i+1))
  if [ "$i" -ge 50 ];then cat "$BASE/log";exit 1;fi
  sleep 0.2
 done
}
stop_fs(){
 fusermount3 -u "$MNT"
 wait "$pid" || true
 pid=""
}
start_fs
go run "$PROBE" -root "$MNT" -mode write
TARGET="$MNT/Release/Season 01/episode1.part"
EXPECTED_SHA=$(sha256sum "$TARGET" | cut -d ' ' -f 1)
EXPECTED_SIZE=$(stat -c %s "$TARGET")
stop_fs
ARGS="-multi -state $STATE -offline-cloud $CLOUD -block-bytes 262144 -stage-max-bytes 1048576"
# An incorrect externally supplied hash must not create a final object.
if "$BIN" $ARGS -action finalize -file "Release/Season 01/episode1.part" -expected-size "$EXPECTED_SIZE" -expected-sha256 "$(printf wrong | sha256sum | cut -d ' ' -f 1)" -confirm-client-complete >/dev/null 2>&1;then
 echo V92_BAD_TRUSTED_HASH_NOT_REJECTED
 exit 1
fi
if find "$CLOUD" -path '*/final/*' -type f | grep -q .;then
 echo V92_BAD_HASH_CREATED_FINAL
 exit 1
fi
"$BIN" $ARGS -action finalize -file "Release/Season 01/episode1.part" -expected-size "$EXPECTED_SIZE" -expected-sha256 "$EXPECTED_SHA" -confirm-client-complete
FINAL=$(find "$CLOUD/final" -type f | head -n 1)
[ -n "$FINAL" ]
[ "$(find "$CLOUD/final" -type f | wc -l)" -eq 1 ]
[ "$(stat -c %s "$FINAL")" -eq "$EXPECTED_SIZE" ]
[ "$(sha256sum "$FINAL" | cut -d ' ' -f 1)" = "$EXPECTED_SHA" ]
echo V92_ONE_FINAL_NORMAL_OBJECT_STREAMED_PASS
"$BIN" $ARGS -action cleanup -file "Release/Season 01/episode1.part" -approve-chunk-delete
ID=$(basename "$(dirname "$FINAL")")
if [ -d "$CLOUD/chunkfs/$ID" ] && find "$CLOUD/chunkfs/$ID" -type f | grep -q .;then
 echo V92_TEMP_CHUNKS_REMAIN
 exit 1
fi
echo V92_FINAL_ONLY_NO_TEMP_CHUNKS_PASS
start_fs
go run "$PROBE" -root "$MNT" -mode verify
[ "$(sha256sum "$TARGET" | cut -d ' ' -f 1)" = "$EXPECTED_SHA" ]
echo V92_FINAL_READABLE_THROUGH_FUSE_AFTER_GC_PASS
stop_fs
