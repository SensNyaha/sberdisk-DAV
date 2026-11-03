@echo off
setlocal EnableExtensions DisableDelayedExpansion
rem v108: stock Go SDK through HTTPS localhost, bounded ordered parallel GET.
rem Test runtime is network-isolated. Credentials NEVER leave the Windows host.
for %%I in ("%~dp0..") do set "REPO=%%~fI"
docker build --progress=plain -t go-sberdisk-v103-torrent:test -f "%REPO%\integrations\chunkfuse\testdata\v103.Dockerfile" "%REPO%"
if errorlevel 1 exit /b 1
docker run --rm --network none --cpus=2 --memory=2g --memory-swap=2g --pids-limit=256 --cap-add SYS_ADMIN --security-opt apparmor=unconfined --device /dev/fuse --mount "type=bind,source=%REPO%,target=/project,readonly" --mount "type=volume,source=go-sberdisk-gomod,target=/go/pkg/mod" --mount "type=volume,source=go-sberdisk-gocache,target=/root/.cache/go-build" go-sberdisk-v103-torrent:test sh -lc "set -eu; cd /project; GOMODCACHE=/go/pkg/mod GOPROXY=off GOSUMDB=off go test -race -count=1 -timeout=180s -run '^TestV108' -v ./pkg/chunkfs > /tmp/v108-core.log 2>&1 || { cat /tmp/v108-core.log; exit 1; }; cat /tmp/v108-core.log; grep -q V108_EARLY_PARALLEL_CORRUPTION_FAILS_BEFORE_POST_PASS /tmp/v108-core.log; grep -q V108_LATE_PARALLEL_READ_FAILURE_ONE_POST_NO_BLIND_RETRY_PASS /tmp/v108-core.log; grep -q V108_36_BLOCK_ORDERED_PARALLEL_GET_BYTE_EXACT_PASS /tmp/v108-core.log; cd /project/integrations/chunkfuse; GOMODCACHE=/go/pkg/mod GOPROXY=off GOSUMDB=off go test -race -count=1 -timeout=180s -run '^TestV108RealSDKHTTPS34MiBParallelFinalAndGC$' -v . > /tmp/v108-sdk.log 2>&1 || { cat /tmp/v108-sdk.log; exit 1; }; cat /tmp/v108-sdk.log; grep -q V108_REAL_SDK_HTTPS_34MIB_PARALLEL_FINAL_GC_PASS /tmp/v108-sdk.log; grep -qx 2147483648 /sys/fs/cgroup/memory.max; grep -qx '200000 100000' /sys/fs/cgroup/cpu.max; echo V108_CGROUP_MEMORY_PEAK_BYTES; cat /sys/fs/cgroup/memory.peak; echo V108_2CPU_2G_NO_EXTERNAL_NETWORK_PARALLEL_SDK_PASS"
if errorlevel 1 exit /b 1
echo V108_CONSTRAINED_PARALLEL_FINAL_ACCEPTANCE_PASS
endlocal
