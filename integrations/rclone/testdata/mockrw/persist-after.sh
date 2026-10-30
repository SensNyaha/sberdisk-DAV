#!/usr/bin/env bash
set -euo pipefail
root=/mnt/sberdisk-mock-rw
storage=/tmp/sberdisk-mock-rw
cmp /tmp/mockrw-random-fixture.bin "$root/remount-check/random.bin"
echo CONTENT_SURVIVED_FUSE_REMOUNT_PASS
rm "$root/remount-check/random.bin"
rmdir "$root/remount-check"
for i in $(seq 1 20); do
 if test ! -e "$storage/remount-check"; then break; fi
 sleep 1
done
test ! -e "$storage/remount-check"
rm /tmp/mockrw-random-fixture.bin
echo POST_REMOUNT_DELETE_PASS
