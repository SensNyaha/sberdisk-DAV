@echo off
setlocal EnableExtensions DisableDelayedExpansion
rem Offline SDK mock + real stock Transmission, strictly no public network.
rem The disposable image build can download apt packages when not cached.
rem NO SberDisk credentials, no cloud mutations, no browser auth.
for %%I in ("%~dp0..") do set "REPO=%%~fI"
docker build --progress=plain -t go-sberdisk-v103-torrent:test -f "%REPO%\integrations\chunkfuse\testdata\v103.Dockerfile" "%REPO%"
if errorlevel 1 exit /b 1
rem Never count a skipped Go test as PASS: require the actual v103 marker.
docker run --rm --network none --cpus=2 --memory=2g --memory-swap=2g --cap-add SYS_ADMIN --security-opt apparmor=unconfined --device /dev/fuse --mount "type=bind,source=%REPO%,target=/project,readonly" --mount "type=volume,source=go-sberdisk-gomod,target=/go/pkg/mod" --mount "type=volume,source=go-sberdisk-gocache,target=/root/.cache/go-build" go-sberdisk-v103-torrent:test sh -lc "set -eu; cd /project/integrations/chunkfuse; GOMODCACHE=/go/pkg/mod GOPROXY=off GOSUMDB=off go test -race -count=1 -timeout=200s -run '^TestV103TwoConcurrentStockTransmissionTorrentsSDKKernelFUSE$' -v . > /tmp/v103-result.log 2>&1 || { cat /tmp/v103-result.log; exit 1; }; cat /tmp/v103-result.log; grep -q V103_TWO_CONCURRENT_REAL_TRANSMISSION_SDK_FUSE_PASS /tmp/v103-result.log; grep -qx 2147483648 /sys/fs/cgroup/memory.max; grep -qx '200000 100000' /sys/fs/cgroup/cpu.max; echo V103_CGROUP_MEMORY_PEAK_BYTES; cat /sys/fs/cgroup/memory.peak; echo V103_ISOLATED_2CPU_2G_RAM_ZERO_EXTERNAL_NETWORK_EXECUTED_PASS"
if errorlevel 1 exit /b 1
echo V103_OFFLINE_CONSTRAINED_TEST_COMPLETED
endlocal
