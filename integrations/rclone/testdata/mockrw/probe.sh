#!/usr/bin/env bash
# Real FUSE RW lifecycle against an OFFLINE local mock. No API / no cloud JWT.
set -euo pipefail
root=/mnt/sberdisk-mock-rw
store=/tmp/sberdisk-mock-rw
mkdir -p "$root/verify/child"
printf 'Hello mock FUSE\n' > "$root/verify/child/hello.txt"
test "$(cat "$root/verify/child/hello.txt")" = 'Hello mock FUSE'
echo MKDIR_CREATE_READ_PASS

# Rename, overwrite, and remove through FUSE.
mv "$root/verify/child/hello.txt" "$root/verify/child/renamed.txt"
test ! -e "$root/verify/child/hello.txt"
printf 'Second version\n' > "$root/verify/child/renamed.txt"
test "$(cat "$root/verify/child/renamed.txt")" = 'Second version'
echo RENAME_OVERWRITE_PASS

# FUSE must not delete a nonempty directory.
if rmdir "$root/verify/child" 2>/dev/null; then
 echo NONEMPTY_DELETE_WRONGLY_SUCCEEDED
 exit 1
fi
echo NONEMPTY_RMDIR_REJECTED

# Write 32 MiB of predictable test data through actual FUSE.
dd if=/dev/zero of="$root/verify/child/large.bin" bs=1M count=32 status=none
test "$(stat -c %s "$root/verify/child/large.bin")" = 33554432
echo LARGE_32M_WRITE_READ_PASS

# Simultaneous independent files.
for i in 1 2 3 4; do
 (dd if=/dev/zero of="$root/verify/child/concurrent-$i.bin" bs=1M count=8 status=none) &
done
wait
for i in 1 2 3 4; do
 test "$(stat -c %s "$root/verify/child/concurrent-$i.bin")" = 8388608
done
echo PARALLEL_4X8M_PASS

# Check the actual storage behind the mock mount (not just the VFS write cache).
for i in $(seq 1 60); do
 if test -f "$store/verify/child/renamed.txt" &&
    test -f "$store/verify/child/large.bin" &&
    test "$(stat -c %s "$store/verify/child/large.bin")" = 33554432 &&
    test -f "$store/verify/child/concurrent-4.bin"; then
    break
 fi
 sleep 1
done
cmp "$root/verify/child/renamed.txt" "$store/verify/child/renamed.txt"
cmp "$root/verify/child/large.bin" "$store/verify/child/large.bin"
for i in 1 2 3 4; do
 cmp "$root/verify/child/concurrent-$i.bin" "$store/verify/child/concurrent-$i.bin"
done
echo PERSISTENCE_BACKING_STORE_PASS

# Leave the mount clean, and ensure the fixture backing store is clean.
rm "$root/verify/child/renamed.txt" "$root/verify/child/large.bin"
for i in 1 2 3 4; do rm "$root/verify/child/concurrent-$i.bin"; done
rmdir "$root/verify/child"
rmdir "$root/verify"
for i in $(seq 1 30); do
 if test ! -e "$store/verify"; then break; fi
 sleep 1
done
test ! -e "$store/verify"
echo DELETE_RMDIR_PERSISTENCE_PASS
echo OFFLINE_FUSE_RW_ACCEPTANCE_PASS
