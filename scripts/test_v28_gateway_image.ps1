# Offline acceptance against the ACTUAL staged production container image.
# No personal tokens, no cloud networking, no VPS, no filesystem mutations.
param(
  [string]$Image='sberdisk-ro-webdav:v28-build',
  [string]$ComposeFile=''
)
$ErrorActionPreference='Stop'
if($Image -notmatch '^sberdisk-ro-webdav:[a-z0-9-]+$'){throw 'Unsafe test image'}
if(!$ComposeFile){$ComposeFile=Join-Path $PSScriptRoot '..\deploy\ro-webdav\compose.yaml'}
& docker image inspect $Image --format '{{.Config.User}}' | ForEach-Object {
  if($_ -ne '65532:65532'){throw 'Gateway image does not use dedicated non-root UID/GID'}
}
if($LASTEXITCODE -ne 0){throw 'Missing production image'}
$cmd='id -u | grep -qx 65532 && id -g | grep -qx 65532 && test -f /etc/ssl/certs/ca-certificates.crt && test -x /usr/local/bin/sberdisk-ro-webdav && test -x /usr/local/bin/sberdisk-rocheck && test -x /usr/local/bin/sberdisk-entrypoint && echo V28_ROOTLESS_RUNTIME_AND_TLS_BUNDLE_PASS'
& docker run --rm --network none --read-only --cap-drop ALL --security-opt no-new-privileges:true --tmpfs /tmp:rw,nosuid,size=64m --entrypoint /bin/sh $Image -c $cmd
if($LASTEXITCODE -ne 0){throw 'Rootless runtime acceptance failed'}
$oldPreference=$ErrorActionPreference
$ErrorActionPreference='Continue'
$log=@(docker run --rm --network none --read-only --cap-drop ALL --security-opt no-new-privileges:true --tmpfs /tmp:rw,nosuid,size=64m $Image 2>&1)
$exit=$LASTEXITCODE
$ErrorActionPreference=$oldPreference
if($exit -ne 2 -or (($log -join '') -notmatch 'RO_GATEWAY_MISSING_PRIVATE_CONFIGURATION')){
  throw 'Missing secrets failed open or produced unexpected output'
}
if(($log -join '') -match 'Authorization|jwt|cookie|api_session'){throw 'Secret detail leaked in startup error'}
Write-Output 'V28_ABSENT_SECRETS_FAIL_CLOSED_PASS'
$oldPreference=$ErrorActionPreference
$ErrorActionPreference='Continue'
$rocheck=@(docker run --rm --network none --read-only --cap-drop ALL --entrypoint /usr/local/bin/sberdisk-rocheck $Image 2>&1)
$checkExit=$LASTEXITCODE
$ErrorActionPreference=$oldPreference
if($checkExit -ne 1 -or (($rocheck -join '') -notmatch 'explicit -read-cloud opt-in')){
 throw 'Unapproved cloud probe was not rejected'
}
Write-Output 'V28_UNAUTHORIZED_RO_PROBE_DENIED_PASS'
$raw=& docker compose -f $ComposeFile config --format json
if($LASTEXITCODE -ne 0){throw 'Cannot evaluate Compose'}
$parsed=$raw | ConvertFrom-Json
$svc=$parsed.services.'sberdisk-ro-webdav'
if(!$svc -or $svc.user -ne '65532:65532' -or !$svc.read_only -or $svc.privileged -or $svc.ports.Count -ne 1 -or $svc.ports[0].host_ip -ne '127.0.0.1'){
 throw 'Compose security policy mismatch'
}
if($svc.cap_drop.Count -ne 1 -or $svc.cap_drop[0] -ne 'ALL'){throw 'Compose caps not dropped'}
if($svc.volumes.Count -ne 3){throw 'Unexpected secret/config bind mounts'}
foreach($vol in $svc.volumes){
 if(!$vol.read_only -or $vol.type -ne 'bind' -or $vol.bind.create_host_path){throw 'Unsafe bind mount'}
}
Write-Output 'V28_COMPOSE_LOCAL_ONLY_AND_NO_HOST_PATH_AUTOCREATE_PASS'
Write-Output 'V28_REAL_PRODUCTION_IMAGE_OFFLINE_ACCEPTANCE_PASS'
