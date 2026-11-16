@echo off
setlocal EnableExtensions DisableDelayedExpansion
rem v116: require every positive crash/recheck/final marker; a skip cannot pass.
rem Offline stock Transmission SIGKILL/recheck; NO account token or SberDisk API.
for %%I in ("%~dp0..") do set "REPO=%%~fI"
docker image inspect go-sberdisk-v103-torrent:test >nul 2>&1
if errorlevel 1 (
 echo V116_EXISTING_OFFLINE_TEST_IMAGE_REQUIRED
 exit /b 1
)
docker run --rm --pull=never --network none --cpus=2 --memory=2g --memory-swap=2g --pids-limit=256 --cap-add SYS_ADMIN --security-opt apparmor=unconfined --device /dev/fuse -e SBERDISK_V116_OFFLINE_CRASH_TEST=1 --mount "type=bind,source=%REPO%,target=/project,readonly" --mount "type=volume,source=go-sberdisk-gomod,target=/go/pkg/mod" --mount "type=volume,source=go-sberdisk-gocache,target=/root/.cache/go-build" go-sberdisk-v103-torrent:test sh -lc "set -eu; cd /project/integrations/chunkfuse; GOMODCACHE=/go/pkg/mod GOPROXY=off GOSUMDB=off go test -race -count=1 -timeout=240s -run '^TestV116StockTransmissionCrashResumeKernelFUSEOffline$' -v . > /tmp/v116-offline.log 2>&1 || { cat /tmp/v116-offline.log; exit 1; }; cat /tmp/v116-offline.log; grep -q V116_STOCK_TRANSMISSION_SIGKILL_CONFIRMED /tmp/v116-offline.log; grep -q V116_FRESH_FUSE_PARTIAL_PIECES_VERIFIED /tmp/v116-offline.log; grep -q V116_STOCK_TRANSMISSION_CRASH_RESUME_FSYNC_COLD_SHA_FINAL_PASS /tmp/v116-offline.log; grep -qx 2147483648 /sys/fs/cgroup/memory.max; grep -qx '200000 100000' /sys/fs/cgroup/cpu.max; echo V116_CGROUP_MEMORY_PEAK_BYTES; cat /sys/fs/cgroup/memory.peak; echo V116_OFFLINE_STOCK_TRANSMISSION_CRASH_ACCEPTANCE_PASS"
if errorlevel 1 exit /b 1
endlocal
