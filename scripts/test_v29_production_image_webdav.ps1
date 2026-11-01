# End-to-end HTTP auth + RO WebDAV INSIDE THE ACTUAL PRODUCTION IMAGE.
# Rootless UID=65532, immutable rootfs, --network none, no cloud token.
param(
  [Parameter(Mandatory=$true)][string]$ProbeBinary,
  [string]$Image='sberdisk-ro-webdav:v28-build',
  [string]$ContainerName='sberdisk-v29-roimage-a1'
)
$ErrorActionPreference='Stop'
if(!(Test-Path -LiteralPath $ProbeBinary -PathType Leaf)){throw 'Missing offline Go WebDAV probe'}
if($Image -notmatch '^sberdisk-ro-webdav:[a-z0-9-]+$'){throw 'Unsafe image identifier'}
if($ContainerName -notmatch '^sberdisk-v29-roimage-[a-z0-9-]+$'){throw 'Unsafe test container name'}
if(@(docker ps -a --format '{{.Names}}') -contains $ContainerName){throw 'Refusing existing container name'}
$test=Join-Path $PSScriptRoot '..\integrations\rclone\testdata\v29_production_image_offline.sh'
if(!(Test-Path -LiteralPath $test -PathType Leaf)){throw 'Missing offline test script'}
# Bind test fixtures READ-ONLY from the operator PC: docker cp is forbidden
# once the test container's rootfs is immutable, and must stay forbidden.
$probeMount="type=bind,source=$ProbeBinary,target=/opt/sberdisk-v26-webdav-probe,readonly"
$scriptMount="type=bind,source=$test,target=/opt/v29_test.sh,readonly"
& docker create --name $ContainerName --network none --cpus 2 --memory 2g --memory-swap 2g --cap-drop ALL --security-opt no-new-privileges:true --read-only --user 65532:65532 --tmpfs /tmp:rw,nosuid,mode=1777,size=64m --tmpfs /fixture:rw,nosuid,mode=1777,size=16m --mount $probeMount --mount $scriptMount -e SBERDISK_V29_OFFLINE_GATEWAY=1 -e SBERDISK_V26_OFFLINE_GATEWAY=1 --entrypoint /bin/sh $Image /opt/v29_test.sh | Out-Null
if($LASTEXITCODE -ne 0){throw 'Cannot create rootless isolated production image test'}
& docker start -a $ContainerName
if($LASTEXITCODE -ne 0){throw 'Rootless WebDAV test failed: container intentionally retained for inspection'}
& docker rm $ContainerName | Out-Null
if($LASTEXITCODE -ne 0){throw 'Cannot remove successful isolated test'}
Write-Output 'V29_ACTUAL_PRODUCTION_ROOTLESS_WEBDAV_OFFLINE_ACCEPTANCE_PASS'
