@echo off
setlocal EnableExtensions DisableDelayedExpansion
rem v109 offline RAM + immutable GET admission, real Go SDK HTTPS emulator.
rem The runtime container has NO external network and NO real SberDisk credentials.
for %%I in ("%~dp0..") do set "REPO=%%~fI"
docker build --progress=plain -t go-sberdisk-v103-torrent:test -f "%REPO%\integrations\chunkfuse\testdata\v103.Dockerfile" "%REPO%"
if errorlevel 1 exit /b 1
docker run --rm --network none --cpus=2 --memory=2g --memory-swap=2g --pids-limit=256 --cap-add SYS_ADMIN --security-opt apparmor=unconfined --device /dev/fuse --mount "type=bind,source=%REPO%,target=/project,readonly" --mount "type=volume,source=go-sberdisk-gomod,target=/go/pkg/mod" --mount "type=volume,source=go-sberdisk-gocache,target=/root/.cache/go-build" go-sberdisk-v103-torrent:test sh -lc "set -eu; cd /project; GOMODCACHE=/go/pkg/mod GOPROXY=off GOSUMDB=off go test -race -count=1 -timeout=200s -run '^TestV109' -v ./pkg/chunkfs > /tmp/v109-core.log 2>&1 || { cat /tmp/v109-core.log; exit 1; }; cat /tmp/v109-core.log; grep -q V109_SHARED_64MIB_RAM_CONCURRENT_ADMISSION_PASS /tmp/v109-core.log; grep -q V109_GLOBAL_GET_PERMITS_CAP_THREE_AND_RELEASE_ON_CANCEL_PASS /tmp/v109-core.log; grep -q V109_RAM_AND_GET_PERMITS_RETURNED_AFTER_UNCERTAIN_POST_NO_RETRY_PASS /tmp/v109-core.log; cd /project/integrations/chunkfuse; GOMODCACHE=/go/pkg/mod GOPROXY=off GOSUMDB=off go test -race -count=1 -timeout=220s -run '^(TestV109NamespaceRAMAdmissionSharedAcrossIndependentFiles|TestV108RealSDKHTTPS34MiBParallelFinalAndGC)$' -v . > /tmp/v109-integration.log 2>&1 || { cat /tmp/v109-integration.log; exit 1; }; cat /tmp/v109-integration.log; grep -q V109_TWO_INDEPENDENT_FUSE_FILES_SHARE_RAM_BUDGET_AND_SAFE_RETRY_PASS /tmp/v109-integration.log; grep -q V108_REAL_SDK_HTTPS_34MIB_PARALLEL_FINAL_GC_PASS /tmp/v109-integration.log; grep -qx 2147483648 /sys/fs/cgroup/memory.max; grep -qx '200000 100000' /sys/fs/cgroup/cpu.max; echo V109_CGROUP_MEMORY_PEAK_BYTES; cat /sys/fs/cgroup/memory.peak; echo V109_2CPU_2G_NO_EXTERNAL_NETWORK_GLOBAL_RAM_GET_PASS"
if errorlevel 1 exit /b 1
echo V109_CONSTRAINED_SHARED_RAM_GET_TEST_PASS
endlocal
