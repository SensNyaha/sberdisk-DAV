#!/bin/sh
set -eu

# The attended bootstrap leaves a 0600 root-owned token in the tmpfs runtime
# directory. The unprivileged watcher must be able to compare that token
# before it can atomically replace it after an mTLS refresh.
if [ "$#" -ne 1 ]; then
    exit 2
fi
token=$1
if [ -L "$token" ]; then
    exit 1
fi
if [ ! -e "$token" ]; then
    exit 0
fi
if [ ! -f "$token" ] || [ "$(stat -c %a -- "$token")" != 600 ]; then
    exit 1
fi
owner=$(stat -c %u -- "$token")
if [ "$owner" != 0 ] && [ "$owner" != "$(id -u sberdav)" ]; then
    exit 1
fi
chown --no-dereference sberdav:sberdav -- "$token"
