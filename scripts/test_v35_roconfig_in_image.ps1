# Actual rootless production-image startup configuration gate acceptance.
# All files are SYNTHETIC. Docker --network none; no SberDisk/JWT/VPS.
param(
 [string]$Image='sberdisk-ro-webdav:v35-config-verified',
 [string]$Prefix='sberdisk-v35-config-a1',
 [string]$FixtureImage='go-sberdisk-ubuntu-test:24.04'
)
$ErrorActionPreference='Stop'
if($Image -notmatch '^sberdisk-ro-webdav:[a-z0-9-]+$'){throw 'Unsafe output image'}
if($Prefix -notmatch '^sberdisk-v35-[a-z0-9-]+$'){throw 'Unsafe unique test prefix'}
$config="$Prefix-config"
$secrets="$Prefix-secrets"
$helper="$Prefix-helper"
$existing=@(docker volume ls --format '{{.Name}}')
foreach($v in @($config,$secrets)){if($existing -contains $v){throw "Refuse to reuse existing volume $v"}}
if(@(docker ps -a --format '{{.Names}}') -contains $helper){throw 'Refusing existing helper container'}
$fixture=Join-Path $PSScriptRoot '..\integrations\rclone\testdata\v35_config_fixture.sh'
if(!(Test-Path -LiteralPath $fixture)){throw 'Missing fixture script'}
foreach($v in @($config,$secrets)){& docker volume create $v | Out-Null; if($LASTEXITCODE -ne 0){throw 'Volume create failed'}}
& docker create --name $helper --network none --mount "type=volume,src=$config,dst=/etc/sberdisk" --mount "type=volume,src=$secrets,dst=/run/secrets" -e SBERDISK_V35_OFFLINE_CONFIG=1 $FixtureImage /bin/sh /tmp/v35_fixture.sh | Out-Null
if($LASTEXITCODE -ne 0){throw 'Cannot create fixture helper'}
& docker cp $fixture "$($helper):/tmp/v35_fixture.sh"
if($LASTEXITCODE -ne 0){throw 'Cannot stage fixture'}
& docker start -a $helper
if($LASTEXITCODE -ne 0){throw 'Synthetic fixture population failed'}
& docker rm $helper | Out-Null
if($LASTEXITCODE -ne 0){throw 'Cannot remove completed helper'}
$mounts=@(
 '--mount',"type=volume,src=$config,dst=/etc/sberdisk,readonly",
 '--mount',"type=volume,src=$secrets,dst=/run/secrets,readonly"
)
$argsList=@('run','--rm','--network','none','--read-only','--user','65532:65532','--cap-drop','ALL','--security-opt','no-new-privileges:true')+$mounts+@('--entrypoint','/usr/local/bin/sberdisk-roconfig-check',$Image)
& docker @argsList
if($LASTEXITCODE -ne 0){throw 'Valid synthetic rootless pinned config refused'}
Write-Output 'V35_ROOTLESS_PINNED_RO_CONFIG_ACCEPTED_PASS'
# Change only the EXPLICITLY CREATED fixture volume, never operator config.
$invalid="$Prefix-invalid-helper"
if(@(docker ps -a --format '{{.Names}}') -contains $invalid){throw 'Refusing existing invalid-config helper'}
$invalidFile=Join-Path $PSScriptRoot '..\\integrations\\rclone\\testdata\\v35_config_invalid_fixture.sh'
& docker create --name $invalid --network none --mount "type=volume,src=$config,dst=/etc/sberdisk" -e SBERDISK_V35_OFFLINE_CONFIG=1 $FixtureImage /bin/sh /tmp/v35_invalid.sh | Out-Null
if($LASTEXITCODE -ne 0){throw 'Cannot create isolated invalid-config fixture'}
& docker cp $invalidFile "$($invalid):/tmp/v35_invalid.sh"
if($LASTEXITCODE -ne 0){throw 'Cannot stage invalid-config fixture'}
& docker start -a $invalid
if($LASTEXITCODE -ne 0){throw 'Could not prepare unsafe synthetic fixture'}
& docker rm $invalid | Out-Null
if($LASTEXITCODE -ne 0){throw 'Could not remove completed invalid-config helper'}
$oldPreference=$ErrorActionPreference
$ErrorActionPreference='Continue'
$output=@(docker run --rm --network none --read-only --user 65532:65532 --cap-drop ALL --security-opt no-new-privileges:true @mounts $Image 2>&1)
$exitCode=$LASTEXITCODE
$ErrorActionPreference=$oldPreference
if($exitCode -ne 2 -or (($output -join '') -notmatch 'RO_GATEWAY_UNSAFE_CONFIGURATION')){
 throw "Unsafe config failed to fail closed, exit=$exitCode"
}
if(($output -join '') -match 'token\.json|sessionId|api_session|Authorization|this-is-synthetic'){
 throw 'Sensitive path/content leaked in rejected config output'
}
Write-Output 'V35_INVALID_TLS_CONFIGURATION_REJECTED_BEFORE_LISTENER_PASS'
Write-Output "Evidence volumes retained: $config and $secrets"
