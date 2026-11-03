@echo off
setlocal EnableExtensions DisableDelayedExpansion
rem v110 test FUSE namespace network admission + production SDK local TLS only.
rem Runtime container has NO Internet and NO real SberDisk credentials.
for %%I in ("%~dp0..") do set "REPO=%%~fI"
docker build --progress=plain -t go-sberdisk-v103-torrent:test -f "%REPO%\integrations\chunkfuse\testdata\v103.Dockerfile" "%REPO%"
if errorlevel 1 exit /b 1
docker run --rm --network none --cpus=2 --memory=2g --memory-swap=2g --pids-limit=256 --cap-add SYS_ADMIN --security-opt apparmor=unconfined --device /dev/fuse --mount "type=bind,source=%REPO%,target=/project,readonly" --mount "type=volume,source=go-sberdisk-gomod,target=/go/pkg/mod" --mount "type=volume,source=go-sberdisk-gocache,target=/root/.cache/go-build" go-sberdisk-v103-torrent:test sh -lc "set -eu; cd /project; GOMODCACHE=/go/pkg/mod GOPROXY=off GOSUMDB=off go test -race -count=1 -timeout=180s -run '^TestV110' -v ./pkg/chunkfs > /tmp/v110-core.log 2>&1 || { cat /tmp/v110-core.log; exit 1; }; cat /tmp/v110-core.log; grep -q V110_SHARED_NETWORK_PERMITS_COVER_GET_AND_GC_PASS /tmp/v110-core.log; grep -q V110_FINAL_DOWNLOAD_STREAM_HOLDS_SINGLE_PERMIT_UNTIL_CLOSE_PASS /tmp/v110-core.log; grep -q V110_SHARED_APPLICATION_BANDWIDTH_256KIB_PASS /tmp/v110-core.log; grep -q V110_RATE_ADMISSION_CANCELLED_BEFORE_REMOTE_POST_PASS /tmp/v110-core.log; cd /project/integrations/chunkfuse; GOMODCACHE=/go/pkg/mod GOPROXY=off GOSUMDB=off go test -race -count=1 -timeout=190s -run '^(TestV110RealSDKHTTPSNamespaceMixedNetworkAdmissionAndFinalGC|TestV108RealSDKHTTPS34MiBParallelFinalAndGC)$' -v . > /tmp/v110-sdk.log 2>&1 || { cat /tmp/v110-sdk.log; exit 1; }; cat /tmp/v110-sdk.log; grep -q V110_REAL_SDK_HTTPS_NAMESPACE_ALL_IO_NETWORK_GATED_PASS /tmp/v110-sdk.log; grep -q V108_REAL_SDK_HTTPS_34MIB_PARALLEL_FINAL_GC_PASS /tmp/v110-sdk.log; grep -qx 2147483648 /sys/fs/cgroup/memory.max; grep -qx '200000 100000' /sys/fs/cgroup/cpu.max; echo V110_CGROUP_MEMORY_PEAK_BYTES; cat /sys/fs/cgroup/memory.peak; echo V110_2CPU_2G_NO_EXTERNAL_NETWORK_ALL_IO_PASS"
if errorlevel 1 exit /b 1
echo V110_CONSTRAINED_NETWORK_ADMISSION_TEST_PASS
endlocal
