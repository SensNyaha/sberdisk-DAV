#!/bin/sh
# REAL kernel FUSE test, but strictly LOCAL dummy backend: no SberDisk token,
# no SberDisk SDK, no cloud/network access. Paths must be fresh.
set -eu
export SBERDISK_OFFLINE_RW_TEST=1
export RCLONE_PLUGIN_PATH=/tmp/sberdisk-v49-bin
base=/tmp/sberdisk-mock-rw/v49
mnt=/tmp/sberdisk-v49-fuse
cache=/tmp/sberdisk-v49-cache
conf=/tmp/sberdisk-v49.conf
rclone=/tmp/sberdisk-v49-bin/rclone
test -x "$rclone"
test ! -e "$base/alpha"
test ! -e "$mnt/probe"
test -d "$base" && test -d "$mnt" && test -d "$cache"
cat > "$conf" <<EOF
[mock]
type = sberdisk_mockrw
root_dir = $base
EOF
chmod 0600 "$conf"
# No sudo, production FUSE, or external cloud credentials are involved.
"$rclone" --config "$conf" --cache-dir "$cache" mount mock: "$mnt" \
  --vfs-cache-mode writes --vfs-write-back 1s --no-modtime --no-checksum \
  --log-level ERROR --log-file /tmp/sberdisk-v49-mount.log &
pid=$!
cleanup() {
  fusermount3 -u "$mnt" 2>/dev/null || true
  kill "$pid" 2>/dev/null || true
  wait "$pid" 2>/dev/null || true
}
trap cleanup EXIT INT TERM
ready=0
for i in $(seq 1 30); do
  if grep -q " $mnt fuse.rclone " /proc/mounts; then ready=1;break;fi
  if ! kill -0 "$pid" 2>/dev/null; then break;fi
  sleep 1
done
test "$ready" = 1 || { echo V49_NO_FUSE_MOUNT;cat /tmp/sberdisk-v49-mount.log;exit 1;}
mkdir "$mnt/alpha"
dd if=/dev/urandom of=/tmp/v49-src.bin bs=1048576 count=8 2>/dev/null
cp /tmp/v49-src.bin "$mnt/alpha/probe.bin"
# Must wait for rclone VFS background upload, no premature FUSE success claim.
present=0
for i in $(seq 1 30); do
  if test -f "$base/alpha/probe.bin"; then present=1;break;fi
  sleep 1
done
test "$present" = 1 || { echo V49_FUSE_CP_UPLOAD_NOT_VISIBLE;exit 1;}
cmp /tmp/v49-src.bin "$base/alpha/probe.bin"
echo V49_OFFLINE_KERNEL_FUSE_CP_8MIB_PASS
mv "$mnt/alpha/probe.bin" "$mnt/alpha/renamed.bin"
present=0
for i in $(seq 1 30); do
  if test -f "$base/alpha/renamed.bin" && ! test -e "$base/alpha/probe.bin"; then present=1;break;fi
  sleep 1
done
test "$present" = 1 || { echo V49_FUSE_MV_NOT_VISIBLE;exit 1;}
cmp /tmp/v49-src.bin "$base/alpha/renamed.bin"
echo V49_OFFLINE_KERNEL_FUSE_MV_PASS
cp "$mnt/alpha/renamed.bin" /tmp/v49-dst.bin
cmp /tmp/v49-src.bin /tmp/v49-dst.bin
echo V49_OFFLINE_KERNEL_FUSE_READBACK_PASS
rm "$mnt/alpha/renamed.bin"
rmdir "$mnt/alpha"
present=0
for i in $(seq 1 30); do
  if ! test -e "$base/alpha"; then present=1;break;fi
  sleep 1
done
test "$present" = 1 || { echo V49_FUSE_RM_NOT_VISIBLE;exit 1;}
echo V49_OFFLINE_KERNEL_FUSE_RM_RMDIR_PASS
rm -f /tmp/v49-src.bin /tmp/v49-dst.bin
echo V49_OFFLINE_KERNEL_FUSE_CP_MV_RM_FULL_PASS
