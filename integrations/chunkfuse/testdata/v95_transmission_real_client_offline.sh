#!/bin/sh
set -eu
# Real Transmission client, private torrent, localhost-only tracker/peers,
# kernel FUSE destination, immutable OFFLINE cloud emulator. Zero SberDisk API.
command -v transmission-cli >/dev/null
command -v transmission-create >/dev/null
command -v fusermount3 >/dev/null

BASE=$(mktemp -d /tmp/chunkfuse-v95.XXXXXXXX)
MNT="$BASE/mnt"
STATE="$BASE/state"
CLOUD="$BASE/cloud"
SEED="$BASE/seed"
TORRENT="$BASE/private-local-fixture.torrent"
FUSE=/tmp/chunkfuse-v95
TRACKER=/tmp/chunkfuse-v95-tracker
fusepid=""
trackerpid=""
seedpid=""
downpid=""
cleanup(){
 for p in "$downpid" "$seedpid" "$trackerpid";do
  if [ -n "$p" ];then
   # A positive crash test may have SIGSTOPped the downloader.
   # SIGTERM alone cannot finish a stopped task; unblock it first
   # so the cleanup trap cannot leave a live tracker or FUSE mount.
   kill -CONT "$p" 2>/dev/null || true
   kill "$p" 2>/dev/null || true
   wait "$p" 2>/dev/null || true
  fi
 done
 if mountpoint -q "$MNT";then fusermount3 -uz "$MNT" || true;fi
 if [ -n "$fusepid" ];then kill "$fusepid" 2>/dev/null || true;wait "$fusepid" 2>/dev/null || true;fi
 rm -rf "$BASE"
}
trap cleanup EXIT INT TERM
mkdir -p "$MNT" "$STATE" "$CLOUD" "$SEED/Release" "$BASE/seed-config" "$BASE/down-config"
# Total torrent payload 10 MiB, well within the requested 100 MB cap.
dd if=/dev/urandom of="$SEED/Release/episodeA.bin" bs=1048576 count=6 status=none
dd if=/dev/urandom of="$SEED/Release/episodeB.bin" bs=1048576 count=4 status=none
# The pure peer-to-peer mode has passed independently but local
# Transmission peer discovery on one Docker IP is intermittent.
# Enable the local, deterministic BEP19 HTTP webseed by default.
# Set V95_PEER_ONLY=1 to explicitly retry the original peer-only mode.
WEBSEED_ARGS="-w http://127.0.0.1:17696/"
if [ "${V95_PEER_ONLY:-0}" = "1" ];then WEBSEED_ARGS="";fi
transmission-create -p -s 256 -t http://127.0.0.1:17696/announce $WEBSEED_ARGS -o "$TORRENT" "$SEED/Release" >"$BASE/create.log" 2>&1

# Use the container's PRIVATE bridge IPv4 for peer connections: many
# BitTorrent libraries deliberately reject 127.0.0.1 compact peer records.
SEED_IP=$(hostname -I | awk '{print $1}')
[ -n "$SEED_IP" ]
"$TRACKER" -listen 127.0.0.1:17696 -seeder-port 51431 -peer-ip "$SEED_IP" -webseed-root "$SEED" >"$BASE/tracker.log" 2>&1 &
trackerpid=$!
i=0
while ! grep -q V95_LOOPBACK_TRACKER_READY "$BASE/tracker.log";do
 i=$((i+1));if [ "$i" -ge 25 ];then cat "$BASE/tracker.log";exit 1;fi
 kill -0 "$trackerpid" 2>/dev/null || { cat "$BASE/tracker.log";exit 1; }
 sleep 0.2
done
sleep 0.2

"$FUSE" -multi -mountpoint "$MNT" -state "$STATE" -offline-cloud "$CLOUD" \
 -block-bytes 262144 -stage-max-bytes 1048576 -total-stage-max-bytes 2097152 >"$BASE/fuse.log" 2>&1 &
fusepid=$!
i=0
while ! mountpoint -q "$MNT";do
 i=$((i+1))
 if [ "$i" -ge 40 ];then cat "$BASE/fuse.log";exit 1;fi
 sleep 0.2
done
echo V95_REAL_FUSE_MOUNT_READY

# Seed from an ordinary container directory; download to the chunkfs FUSE
# mount. Private torrent means no DHT/PEX; port mapping disabled.
HTTP_PROXY= HTTPS_PROXY= ALL_PROXY= NO_PROXY=127.0.0.1,localhost transmission-cli -M -v -g "$BASE/seed-config" -w "$SEED" -p 51431 "$TORRENT" >"$BASE/seed.log" 2>&1 &
seedpid=$!
sleep 1
printf '#!/bin/sh\n: > "%s"\n' "$BASE/download-complete" >"$BASE/on-complete.sh"
chmod 0700 "$BASE/on-complete.sh"
HTTP_PROXY= HTTPS_PROXY= ALL_PROXY= NO_PROXY=127.0.0.1,localhost transmission-cli -M -g "$BASE/down-config" -w "$MNT" -p 51432 -f "$BASE/on-complete.sh" "$TORRENT" >"$BASE/down.log" 2>&1 &
downpid=$!

# Optional stronger acceptance: after real remote chunks appear, abruptly
# terminate BOTH downloader and FUSE without a final fsync. Remount the
# same persistent journal and let stock Transmission recheck/resume.
if [ "${V95_INJECT_CRASH:-0}" = "1" ];then
 i=0
 while [ "$(find "$CLOUD/chunkfs" -type f 2>/dev/null | wc -l)" -lt 2 ];do
  i=$((i+1))
  if [ "$i" -ge 200 ] || [ -e "$BASE/download-complete" ];then
   echo V95_CRASH_PRECONDITION_NOT_REACHED
   tail -c 1000 "$BASE/down.log" || true
   tail -c 1000 "$BASE/seed.log" || true
   tail -c 1200 "$BASE/tracker.log" || true
   exit 1
  fi
  sleep 0.2
 done
 echo V95_TRANSMISSION_PARTIAL_CLOUD_CHUNKS_PASS
 # Freeze the unmodified torrent client while allowing already issued
 # FUSE requests and cloud PUTs to reach a committed or safely absent
 # state. Hard-killing both processes simultaneously can land inside
 # a legitimately uncertain POST that MUST NOT be blindly retried.
 # Negative tests explicitly exercise that fail-closed case instead.
 kill -STOP "$downpid" 2>/dev/null || true
 sleep 0.5
 i=0
 while grep -Rq '"Pending":{' "$STATE/volumes" 2>/dev/null;do
  i=$((i+1))
  if [ "$i" -ge 100 ];then
   echo V95_OUTSTANDING_CLOUD_PUT_CANNOT_SAFE_RESTART
   tail -c 1200 "$BASE/fuse.log" || true
   exit 1
  fi
  sleep 0.1
 done
 # Confirm absence of in-flight intents is stable with client STOPped.
 sleep 0.5
 if grep -Rq '"Pending":{' "$STATE/volumes" 2>/dev/null;then
  echo V95_OUTSTANDING_CLOUD_PUT_CANNOT_SAFE_RESTART
  exit 1
 fi
 kill -9 "$downpid" 2>/dev/null || true
 wait "$downpid" 2>/dev/null || true
 downpid=""
 # This is still a hard FUSE crash (not a clean unmount). Dirty writes
 # already acknowledged only to the local journal must survive it.
 kill -9 "$fusepid" 2>/dev/null || true
 wait "$fusepid" 2>/dev/null || true
 fusepid=""
 fusermount3 -uz "$MNT"
 "$FUSE" -multi -mountpoint "$MNT" -state "$STATE" -offline-cloud "$CLOUD"   -block-bytes 262144 -stage-max-bytes 1048576 -total-stage-max-bytes 2097152 >>"$BASE/fuse.log" 2>&1 &
 fusepid=$!
 i=0
 while ! mountpoint -q "$MNT";do
  i=$((i+1))
  if [ "$i" -ge 40 ];then
   tail -c 1200 "$BASE/fuse.log"
   exit 1
  fi
  sleep 0.2
 done
 HTTP_PROXY= HTTPS_PROXY= ALL_PROXY= NO_PROXY=127.0.0.1,localhost transmission-cli -M -v -g "$BASE/down-config" -w "$MNT" -p 51432 -f "$BASE/on-complete.sh" "$TORRENT" >>"$BASE/down.log" 2>&1 &
 downpid=$!
 echo V95_TRANSMISSION_CRASH_RESTART_TORRENT_RESUME_STARTED
fi

i=0
while [ ! -e "$BASE/download-complete" ];do
 i=$((i+1))
 if [ "$i" -ge 40 ];then
  echo V95_TRANSMISSION_LOOPBACK_TIMEOUT
  tail -c 1500 "$BASE/seed.log" || true
  tail -c 1500 "$BASE/down.log" || true
  tail -c 1200 "$BASE/tracker.log" || true
  tail -c 1200 "$BASE/fuse.log" || true
  exit 1
 fi
 if ! kill -0 "$seedpid" 2>/dev/null || ! kill -0 "$downpid" 2>/dev/null;then
  echo V95_TRANSMISSION_PROCESS_EXIT
  tail -c 1500 "$BASE/seed.log" || true
  tail -c 1500 "$BASE/down.log" || true
  tail -c 1200 "$BASE/tracker.log" || true
  exit 1
 fi
 sleep 1
done
echo V95_REAL_TRANSMISSION_PRIVATE_TORRENT_COMPLETE

for file in episodeA.bin episodeB.bin;do
 src="$SEED/Release/$file"
 dest="$MNT/Release/$file"
 [ -f "$dest" ]
 sync -f "$dest"
 [ "$(stat -c %s "$src")" -eq "$(stat -c %s "$dest")" ]
 [ "$(sha256sum "$src" | cut -d ' ' -f 1)" = "$(sha256sum "$dest" | cut -d ' ' -f 1)" ]
done
echo V95_REAL_TRANSMISSION_FUSE_BYTE_EXACT_PASS
kill "$downpid" "$seedpid" 2>/dev/null || true
wait "$downpid" 2>/dev/null || true
wait "$seedpid" 2>/dev/null || true
downpid=""
seedpid=""
fusermount3 -u "$MNT"
wait "$fusepid" || true
fusepid=""

ARGS="-multi -state $STATE -offline-cloud $CLOUD -block-bytes 262144 -stage-max-bytes 1048576 -total-stage-max-bytes 2097152"
for file in episodeA.bin episodeB.bin;do
 src="$SEED/Release/$file"
 size=$(stat -c %s "$src")
 sha=$(sha256sum "$src" | cut -d ' ' -f 1)
 "$FUSE" $ARGS -action finalize -file "Release/$file" -expected-size "$size" \
  -expected-sha256 "$sha" -confirm-client-complete
 "$FUSE" $ARGS -action cleanup -file "Release/$file" -approve-chunk-delete
done
[ "$(find "$CLOUD/final" -type f | wc -l)" -eq 2 ]
if [ -d "$CLOUD/chunkfs" ] && find "$CLOUD/chunkfs" -type f | grep -q .;then
 echo V95_TORRENT_SOURCE_CHUNKS_REMAIN
 exit 1
fi
echo V95_TRANSMISSION_FINAL_NORMAL_FILES_NO_SOURCE_CHUNKS_PASS
for file in episodeA.bin episodeB.bin;do
 sha=$(sha256sum "$SEED/Release/$file" | cut -d ' ' -f 1)
 [ "$(find "$CLOUD/final" -type f -name "$file" -exec sha256sum {} \; | cut -d ' ' -f 1)" = "$sha" ]
done
echo V95_REAL_TRANSMISSION_FINAL_INDEPENDENT_SHA256_PASS
