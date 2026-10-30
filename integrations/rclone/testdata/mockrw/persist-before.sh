#!/usr/bin/env bash
set -euo pipefail
root=/mnt/sberdisk-mock-rw
storage=/tmp/sberdisk-mock-rw
mkdir -p "$root/remount-check"
dd if=/dev/urandom of=/tmp/mockrw-random-fixture.bin bs=1M count=8 status=none
cp /tmp/mockrw-random-fixture.bin "$root/remount-check/random.bin"
for i in $(seq 1 30); do
 if test -f "$storage/remount-check/random.bin"; then
  if cmp -s /tmp/mockrw-random-fixture.bin "$storage/remount-check/random.bin"; then break; fi
 fi
 sleep 1
done
cmp /tmp/mockrw-random-fixture.bin "$storage/remount-check/random.bin"
echo PERSISTED_BEFORE_REMOUNT_PASS
