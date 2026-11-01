# Pre-VPS acceptance on the authorized development PC ONLY.
# Never uploads a file, prints credentials, starts a VPS service or remounts.
param(
 [string]$Repo='',
 [string]$Image='sberdisk-ro-webdav:v35-config-verified',
 [string]$ContainerName='sberdisk-v39-stream-v41-a1',
 [switch]$CheckExistingLiveMount
)
$ErrorActionPreference='Stop'
if(!$Repo){$Repo=(Resolve-Path (Join-Path $PSScriptRoot '..')).Path}
if($Image -ne 'sberdisk-ro-webdav:v35-config-verified'){throw 'Only the verified release image tag is allowed'}
if($ContainerName -notmatch '^sberdisk-v39-stream-[a-z0-9-]+$'){throw 'Invalid test name'}
$tar=Join-Path $Repo 'dist\sberdisk-ro-webdav-v36-linux-amd64.tar'
$metadata=Join-Path $Repo 'dist\sberdisk-ro-webdav-v36-linux-amd64.tar.manifest.json'
$manifest=Get-Content -LiteralPath $metadata -Raw | ConvertFrom-Json
if($manifest.imageTag -ne $Image -or $manifest.imagePlatform -ne 'linux/amd64' -or $manifest.runtimeUser -ne '65532:65532'){
 throw 'Untrusted release image manifest'
}
$imageId=@(docker image inspect $Image --format '{{.Id}}')
if($LASTEXITCODE -ne 0 -or $imageId.Count -ne 1 -or $imageId[0] -ne $manifest.imageId){
 throw 'Local Docker image does NOT match verified tar manifest'
}
Write-Output 'V41_IMAGE_ID_PIN_MATCH_PASS'
& python (Join-Path $Repo 'scripts\audit_v24_upload_contract.py') --check | Out-Null
if($LASTEXITCODE -ne 0){throw 'v24 protocol evidence gate failed'}
& python (Join-Path $Repo 'scripts\check_v35_ro_deploy.py') | Out-Null
if($LASTEXITCODE -ne 0){throw 'v35 secure deployment gate failed'}
& python (Join-Path $Repo 'scripts\test_v35_ro_deploy.py')
if($LASTEXITCODE -ne 0){throw 'v35 unsafe configuration mutation tests failed'}
& python (Join-Path $Repo 'scripts\check_v37_prebuilt_compose.py') | Out-Null
if($LASTEXITCODE -ne 0){throw 'v37 pinned no-build deployment gate failed'}
& python (Join-Path $Repo 'scripts\test_v37_prebuilt_compose.py')
if($LASTEXITCODE -ne 0){throw 'v37 mutation matrix failed'}
& python (Join-Path $Repo 'scripts\verify_v38_image_export.py') $tar | Out-Null
if($LASTEXITCODE -ne 0){throw 'v38 OCI archive verification failed'}
& python (Join-Path $Repo 'scripts\test_v38_image_export.py')
if($LASTEXITCODE -ne 0){throw 'v38 archive tamper tests failed'}
Write-Output 'V41_PROTOCOL_COMPOSE_AND_OCI_ARCHIVE_GATES_PASS'
# Build ONLY the offline, tagged test probe. Existing public Go dependencies
# are already cached inside go-sberdisk-ubuntu; explicit Go networking off.
& docker exec go-sberdisk-ubuntu sh -lc 'cd /project/integrations/rclone && GOPROXY=off GOSUMDB=off go build -tags sberdisk_offline_lab -o /tmp/sberdisk-v41-stream-probe ./cmd/sberdisk-v39-stream-probe'
if($LASTEXITCODE -ne 0){throw 'Cannot compile local-only stream probe'}
$probe=Join-Path $env:TEMP 'sberdisk-v41-stream-probe-linux-amd64'
& docker cp go-sberdisk-ubuntu:/tmp/sberdisk-v41-stream-probe $probe
if($LASTEXITCODE -ne 0){throw 'Cannot stage compiled offline stream probe'}
& (Join-Path $Repo 'scripts\test_v39_streaming_in_image.ps1') -ProbeBinary $probe -Image $Image -ContainerName $ContainerName
if($LASTEXITCODE -ne 0){throw 'v39 actual image streaming test failed'}
Write-Output 'V41_VERIFIED_RELEASE_IMAGE_LOCAL_VIDEO_ACCEPTANCE_PASS'
if($CheckExistingLiveMount){
 & (Join-Path $Repo 'scripts\test_v40_live_ro_fuse.ps1')
 if($LASTEXITCODE -ne 0){throw 'Existing live RO FUSE sanity check failed'}
 Write-Output 'V41_EXISTING_LIVE_RO_MOUNT_ACCEPTANCE_PASS'
}
Write-Output 'V41_PRE_VPS_AUTOMATED_TEST_GATE_PASS'
