#!/bin/sh
# Run from the chunkfuse module in a disposable Linux container with FUSE,
# CAP_SYS_ADMIN and the cgroup rule b 7:7 rwm. Uses only an unused loop7 slot.
set -eu
case "${1:-enospc}" in
    enospc) selected=TestKernelStagingENOSPCPreservesAcknowledgedWritesOnExt4; timeout=3m; image_size=16M ;;
    shared-stock) selected=TestOrdinaryStockSharedStagingOnExt4; timeout=17m; image_size=16M ;;
    shared-stock-large) selected=TestOrdinaryStockLargeSharedStagingOnExt4; timeout=17m; image_size=64M ;;
    shared-stock-endurance) selected=TestOrdinaryStockEnduranceSharedStagingOnExt4; timeout=42m; image_size=96M; export SBERDISK_SHARED_STAGING_ENDURANCE=1 ;;
    *) echo 'usage: staging_ext4_enospc.sh [enospc|shared-stock|shared-stock-large|shared-stock-endurance]' >&2; exit 2 ;;
esac
test -e /.dockerenv
test -c /dev/fuse
test -d /sys/block/loop7

work=$(mktemp -d /tmp/sberdisk-staging-ext4.XXXXXX)
image=$work/fixture.img
mountpoint=$work/mnt
device=/dev/loop7
backing=/sys/block/loop7/loop/backing_file
created=0
attached=0
mounted=0

cleanup() {
    status=$?
    trap - EXIT
    if [ "$mounted" -eq 1 ]; then
        umount "$mountpoint" || exit 1
    fi
    if [ "$attached" -eq 1 ]; then
        test "$(losetup -j "$image" --noheadings -O NAME)" = "$device" || exit 1
        losetup -d "$device" || exit 1
        for seconds in 1 2 3 4 5; do
            if [ ! -e "$backing" ]; then
                break
            fi
            sleep 1
        done
        test ! -e "$backing" || exit 1
        echo STAGING_EXT4_MOUNT_AND_LOOP_RELEASED
    fi
    if [ "$created" -eq 1 ]; then
        rm -f -- "$device"
    fi
    rm -f -- "$image"
    if [ -d "$mountpoint" ]; then
        rmdir "$mountpoint"
    fi
    rmdir "$work"
    exit "$status"
}
trap cleanup EXIT

test ! -e "$backing"
test ! -e "$device"
backing_fs=$(stat -f -c %T "$work")
test "$backing_fs" != tmpfs
printf 'staging_image_backing=%s\n' "$backing_fs"
mkdir "$mountpoint"
truncate -s "$image_size" "$image"
mke2fs -q -t ext4 -F -m 0 -b 4096 "$image"
mknod "$device" b 7 7
created=1
test ! -e "$backing"
losetup "$device" "$image"
attached=1
test "$(losetup -j "$image" --noheadings -O NAME)" = "$device"
mount -t ext4 -o nodev,nosuid,noexec "$device" "$mountpoint"
mounted=1
findmnt -n -o FSTYPE,OPTIONS --target "$mountpoint"
stat -f -c 'blocks=%b free=%a allocation_unit=%S' "$mountpoint"
SBERDISK_STAGING_ENOSPC_EXT4_ROOT="$mountpoint" \
    go test -race -count=1 -v -timeout="$timeout" -run "^${selected}\$" .
