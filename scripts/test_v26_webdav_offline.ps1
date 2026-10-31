# Actual compiled rclone WebDAV, NEVER SberDisk cloud or production.
param(
 [Parameter(Mandatory=$true)][string]$GatewayBinary,
 [Parameter(Mandatory=$true)][string]$ProbeBinary,
 [string]$Image='go-sberdisk-ubuntu-test:24.04',
 [string]$ContainerName='sberdisk-v26-webdav-offline-a1'
)
$ErrorActionPreference='Stop'
foreach($f in @($GatewayBinary,$ProbeBinary)){if(!(Test-Path -LiteralPath $f -PathType Leaf)){throw "Missing local test binary: $f"}}
if($ContainerName -notmatch '^sberdisk-v26-webdav-offline-[a-z0-9-]+$'){throw 'Unsafe test name'}
if(@(docker ps -a --format '{{.Names}}') -contains $ContainerName){throw 'Never reuse an existing test container'}
$fixture=Join-Path $PSScriptRoot '..\integrations\rclone\testdata\v26_webdav_offline.sh'
if(!(Test-Path -LiteralPath $fixture)){throw 'Missing isolated test script'}
& docker create --name $ContainerName --network none --cpus 2 --memory 2g --memory-swap 2g -e SBERDISK_V26_OFFLINE_GATEWAY=1 $Image /bin/sh /opt/v26_webdav_offline.sh | Out-Null
if($LASTEXITCODE -ne 0){throw 'Cannot create isolated test container'}
& docker cp $GatewayBinary "$($ContainerName):/opt/sberdisk-v26-ro-webdav"
if($LASTEXITCODE -ne 0){throw 'Cannot copy WebDAV binary'}
& docker cp $ProbeBinary "$($ContainerName):/opt/sberdisk-v26-webdav-probe"
if($LASTEXITCODE -ne 0){throw 'Cannot copy probe binary'}
& docker cp $fixture "$($ContainerName):/opt/v26_webdav_offline.sh"
if($LASTEXITCODE -ne 0){throw 'Cannot copy offline script'}
& docker start -a $ContainerName
if($LASTEXITCODE -ne 0){throw 'WebDAV offline acceptance failed; test container retained'}
& docker rm $ContainerName | Out-Null
if($LASTEXITCODE -ne 0){throw 'Cannot remove successful offline test container'}
Write-Output 'V26_RO_WEBDAV_LOCAL_LOOPBACK_ACCEPTANCE_PASS'
