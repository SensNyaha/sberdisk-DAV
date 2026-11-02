#!/bin/sh
# v89: actual kernel FUSE, local mockrw provider, NO cloud token or network.
# Checks random positional writes and local VFS cache requirements.
set -eu
export SBERDISK_OFFLINE_RW_TEST=1
export RCLONE_PLUGIN_PATH=/tmp/sberdisk-v49-bin
rclone=/tmp/sberdisk-v49-bin/rclone
test -x "$rclone"
command -v fusermount3 >/dev/null
base=$(mktemp -d /tmp/sberdisk-mock-rw/v89.XXXXXXXX)
probe="$base/v89-probe"
go build -o "$probe" /project/integrations/rclone/testdata/v89_random_offset_probe.go
cleanup() {
  if test -n "${pid:-}"; then
    fusermount3 -u "$mnt" 2>/dev/null || true
    kill "$pid" 2>/dev/null || true
    wait "$pid" 2>/dev/null || true
  fi
  rm -rf "$base"
}
trap cleanup EXIT INT TERM

start_mount() {
 mode=$1
 pid=
 mnt="$base/$mode/mnt"
 remote="$base/$mode/remote"
 cache="$base/$mode/cache"
 conf="$base/$mode/rclone.conf"
 log="$base/$mode/rclone.log"
 mkdir -p "$mnt" "$remote" "$cache"
 printf '[mock]\ntype = sberdisk_mockrw\nroot_dir = %s\n' "$remote" > "$conf"
 chmod 600 "$conf"
 "$rclone" --config "$conf" --cache-dir "$cache" mount mock: "$mnt" \
    --vfs-cache-mode "$mode" --vfs-write-back 1s --no-modtime \
    --no-checksum --log-level ERROR --log-file "$log" &
 pid=$!
 ready=0
 for i in $(seq 1 30); do
    if grep -Fq " $mnt fuse.rclone " /proc/mounts; then ready=1; break; fi
    if ! kill -0 "$pid" 2>/dev/null; then break; fi
    sleep 1
 done
 if test "$ready" != 1; then
    cat "$log"
    echo V89_FUSE_MOUNT_FAILED >&2
    exit 1
 fi
}

stop_mount() {
 fusermount3 -u "$mnt"
 kill "$pid" 2>/dev/null || true
 wait "$pid" 2>/dev/null || true
 pid=
}

# VFS off does not support positional writes on O_RDWR files.
start_mount off
if "$probe" -mode write -target "$mnt/random.bin" > "$base/off.out" 2>&1; then
  echo V89_OFF_UNEXPECTED_RANDOM_WRITE_SUCCESS
  cat "$base/off.out"
  exit 1
fi
grep -Fq V89_PROBE_ERROR "$base/off.out"
echo V89_VFS_OFF_RANDOM_WRITES_UNSUPPORTED_CONFIRMED
stop_mount

# Minimal (O_RDWR), writes and full all buffer this writable open file
# locally. The mock remote must not expose a finished object until close.
for cache_mode in minimal writes full; do
 start_mount "$cache_mode"
 "$probe" -mode write -target "$mnt/random.bin" -hold 8s > "$base/$cache_mode.out" 2>&1 &
 writer=$!
 seen=0
 for i in $(seq 1 30); do
  if grep -Fq V89_ALL_RANDOM_PIECES_WRITTEN_FD_OPEN "$base/$cache_mode.out"; then seen=1; break; fi
  if ! kill -0 "$writer" 2>/dev/null; then break; fi
  sleep 1
 done
 if test "$seen" != 1; then
  cat "$base/$cache_mode.out"
  echo V89_RANDOM_WRITES_FAILED_BEFORE_INSPECTION >&2
  exit 1
 fi
 cache_kib=$(du -sk "$cache" | awk '{print $1}')
 echo "V89_${cache_mode}_CACHE_KIB_OPEN=$cache_kib"
 test "$cache_kib" -ge 4096 || {
  echo V89_EXPECTED_LOCAL_CACHE_NOT_ACCOUNTED >&2
  exit 1
 }
 if test -e "$remote/random.bin"; then
  echo V89_PREMATURE_REMOTE_PUBLISH >&2
  exit 1
 fi
 echo "V89_${cache_mode}_OPEN_FILE_LOCAL_CACHE_CONFIRMED"
 wait "$writer"
 grep -Fq V89_RANDOM_WRITE_FD_CLOSED "$base/$cache_mode.out"
 published=0
 for i in $(seq 1 40); do
  if test -f "$remote/random.bin"; then published=1; break; fi
  sleep 1
 done
 test "$published" = 1 || { cat "$log"; echo V89_REMOTE_UPLOAD_NOT_PUBLISHED >&2; exit 1; }
 "$probe" -mode verify -target "$remote/random.bin"
 test "$(find "$remote" -type f | wc -l)" -eq 1
 echo "V89_${cache_mode}_SINGLE_FINAL_REMOTE_OBJECT_NO_PIECES_PASS"
 stop_mount
done
echo V89_OFFLINE_FUSE_RANDOM_WRITES_LIMITATIONS_PASS
