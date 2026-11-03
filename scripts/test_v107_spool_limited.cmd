@echo off
setlocal EnableExtensions DisableDelayedExpansion
rem Constrained offline acceptance of shared SSD spooling + real Go SDK HTTPS mock.
rem No SberDisk credentials, and no Internet in the RUNTIME container.
for %%I in ("%~dp0..") do set "REPO=%%~fI"
docker build --progress=plain -t go-sberdisk-v103-torrent:test -f "%REPO%\integrations\chunkfuse\testdata\v103.Dockerfile" "%REPO%"
if errorlevel 1 exit /b 1
docker run --rm --network none --cpus=2 --memory=2g --memory-swap=2g --cap-add SYS_ADMIN --security-opt apparmor=unconfined --device /dev/fuse --mount "type=bind,source=%REPO%,target=/project,readonly" --mount "type=volume,source=go-sberdisk-gomod,target=/go/pkg/mod" --mount "type=volume,source=go-sberdisk-gocache,target=/root/.cache/go-build" go-sberdisk-v103-torrent:test sh -lc "set -eu; cd /project/integrations/chunkfuse; GOMODCACHE=/go/pkg/mod GOPROXY=off GOSUMDB=off go test -race -count=1 -timeout=180s -run '^(TestV107NamespaceSharesSpoolAdmissionAcrossIndependentFiles|TestV106RealSDKHTTPSNineMiBPrivateFinalSpoolAndGC)$' -v . > /tmp/v107-result.log 2>&1 || { cat /tmp/v107-result.log; exit 1; }; cat /tmp/v107-result.log; grep -q V107_TWO_INDEPENDENT_NAMESPACE_FILES_SHARE_LIMIT_AND_RESUME_PASS /tmp/v107-result.log; grep -q V106_REAL_SDK_HTTPS_9MIB_FIXED_DISK_SPOOL_FINAL_GC_PASS /tmp/v107-result.log; grep -qx 2147483648 /sys/fs/cgroup/memory.max; grep -qx '200000 100000' /sys/fs/cgroup/cpu.max; echo V107_CGROUP_MEMORY_PEAK_BYTES; cat /sys/fs/cgroup/memory.peak; echo V107_2CPU_2G_NO_EXTERNAL_NETWORK_SHARED_SPOOL_PASS"
if errorlevel 1 exit /b 1
echo V107_CONSTRAINED_MULTI_FILE_SPOOL_TEST_COMPLETED
endlocal
