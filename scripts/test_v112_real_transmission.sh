#!/bin/sh
set -eu
# Opt-in REAL SberDisk FUSE acceptance. Credentials are owned by the already
# mounted guarded backend; this script never opens/copies them or deletes
# cloud objects. All torrent data and tracker/webseed traffic are local.
[ "${SBERDISK_LIVE_TEST_APPROVED:-}" = 1 ] || { echo V112_LIVE_APPROVAL_REQUIRED; exit 1; }
MNT=/data/mnt
BASE=/data/v112-transmission
WEB=/opt/sberdisk/sberdisk-v112-loopback-webseed
mountpoint -q "$MNT"
[ "$(findmnt -n -o SOURCE "$MNT")" = chunkfs-sberdisk-sandbox ]
[ ! -e "$MNT/LiveV112" ]
test -x "$WEB"
umask 077
mkdir "$BASE" # Exclusive run: never silently reuse a partial client attempt.
mkdir -p "$BASE/seed/LiveV112" "$BASE/config"
dd if=/dev/urandom of="$BASE/seed/LiveV112/payload.bin" bs=65536 count=4 conv=excl,fsync status=none
cat > "$BASE/config/settings.json" <<'JSON'
{"dht-enabled":false,"pex-enabled":false,"lpd-enabled":false,"port-forwarding-enabled":false,"utp-enabled":false,"preallocation":0}
JSON
cat > "$BASE/complete.sh" <<'DONE'
#!/bin/sh
: > /data/v112-transmission/complete
DONE
chmod 700 "$BASE/complete.sh"
webpid=""
clientpid=""
finish(){
 if [ -n "$clientpid" ]; then kill -INT "$clientpid" 2>/dev/null || true; wait "$clientpid" 2>/dev/null || true; fi
 if [ -n "$webpid" ]; then kill "$webpid" 2>/dev/null || true; wait "$webpid" 2>/dev/null || true; fi
}
trap finish EXIT INT TERM
"$WEB" -listen 127.0.0.1:17696 -seeder-port 51431 -webseed-root "$BASE/seed" > "$BASE/webseed.log" 2>&1 &
webpid=$!
i=0
while ! grep -q V95_LOOPBACK_TRACKER_READY "$BASE/webseed.log"; do
 kill -0 "$webpid"
 i=$((i+1)); [ "$i" -lt 20 ] || { echo V112_LOCAL_WEBSEED_NOT_READY; exit 1; }
 sleep 0.2
done
transmission-create -p -s 64 -t http://127.0.0.1:17696/announce -w http://127.0.0.1:17696/ \
 -o "$BASE/private-local.torrent" "$BASE/seed/LiveV112" > "$BASE/create.log" 2>&1
echo V112_REAL_PROVIDER_STOCK_TRANSMISSION_STARTED
HTTP_PROXY= HTTPS_PROXY= ALL_PROXY= http_proxy= https_proxy= all_proxy= NO_PROXY=127.0.0.1,localhost \
 transmission-cli -M -g "$BASE/config" -w "$MNT" -p 51549 -f "$BASE/complete.sh" \
 "$BASE/private-local.torrent" > "$BASE/client.log" 2>&1 &
clientpid=$!
i=0
while [ ! -e "$BASE/complete" ]; do
 if ! kill -0 "$clientpid" 2>/dev/null; then echo V112_TRANSMISSION_EARLY_EXIT; tail -c 1600 "$BASE/client.log"; exit 1; fi
 i=$((i+1))
 if [ "$i" -ge 300 ]; then echo V112_TRANSMISSION_NOT_COMPLETE_STATE_RETAINED; tail -c 1600 "$BASE/client.log"; exit 1; fi
 sleep 1
done
kill -INT "$clientpid"
wait "$clientpid" || true
clientpid=""
# Explicit fsync after client exit: a completion callback alone is not proof
# that every dirty FUSE record was uploaded to the real provider.
sync "$MNT/LiveV112/payload.bin"
cmp -s "$BASE/seed/LiveV112/payload.bin" "$MNT/LiveV112/payload.bin"
grep -q V95_LOCAL_WEBSEED_GET "$BASE/webseed.log"
echo V112_STOCK_TRANSMISSION_REAL_PROVIDER_FSYNC_BYTE_COMPARE_PASS
sha256sum "$BASE/seed/LiveV112/payload.bin"
