# Real production Go+rclone image, isolated local TCP only, synthetic 8MiB.
param(
 [Parameter(Mandatory=$true)][string]$ProbeBinary,
 [string]$Image='sberdisk-ro-webdav:v35-config-verified',
 [string]$ContainerName='sberdisk-v39-stream-a1'
)
$ErrorActionPreference='Stop'
if(!(Test-Path -LiteralPath $ProbeBinary -PathType Leaf)){throw 'Missing local offline Go probe binary'}
if($Image -notmatch '^sberdisk-ro-webdav:[a-z0-9-]+$'){throw 'Unexpected image name'}
if($ContainerName -notmatch '^sberdisk-v39-stream-[a-z0-9-]+$'){throw 'Unexpected test name'}
if(@(docker ps -a --format '{{.Names}}') -contains $ContainerName){throw 'Container exists; refusing reuse'}
$test=Join-Path $PSScriptRoot '..\integrations\rclone\testdata\v39_stream_offline.sh'
if(!(Test-Path -LiteralPath $test -PathType Leaf)){throw 'Offline fixture not found'}
$probeMount="type=bind,source=$ProbeBinary,target=/opt/v39-stream-probe,readonly"
$scriptMount="type=bind,source=$test,target=/opt/v39-stream-test.sh,readonly"
& docker create --name $ContainerName --network none --cpus 2 --memory 2g --memory-swap 2g --read-only --user 65532:65532 --cap-drop ALL --security-opt no-new-privileges:true --tmpfs /tmp:rw,nosuid,size=64m,mode=1777 --tmpfs /fixture:rw,nosuid,size=16m,mode=1777 --mount $probeMount --mount $scriptMount -e SBERDISK_V39_OFFLINE_STREAM=1 --entrypoint /bin/sh $Image /opt/v39-stream-test.sh | Out-Null
if($LASTEXITCODE -ne 0){throw 'Cannot create network-isolated test container'}
& docker start -a $ContainerName
if($LASTEXITCODE -ne 0){throw 'Streaming acceptance failed; test container retained'}
& docker rm $ContainerName | Out-Null
if($LASTEXITCODE -ne 0){throw 'Cannot remove passing test container'}
Write-Output 'V39_PRODUCTION_IMAGE_OFFLINE_STREAMING_ACCEPTANCE_PASS'
