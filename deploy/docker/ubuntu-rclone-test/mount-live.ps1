# Restore the read-only FUSE mount using an existing JWT held in tmpfs.
# No authorization data is printed, copied to Windows, or passed as arguments.
param([switch]$CheckOnly)
$ErrorActionPreference='Stop'
$container='go-sberdisk-live'
$rclone='/opt/sberdisk-plugin-current/rclone'
$pluginEnv='RCLONE_PLUGIN_PATH=/opt/sberdisk-plugin-current'
$configEnv='RCLONE_CONFIG=/run/sberdisk/rclone.conf'
docker exec $container test -s /run/sberdisk/token.json
if($LASTEXITCODE -ne 0){throw 'JWT file is absent in the clean Ubuntu container; run connect-live.ps1'}
$mode = docker exec $container stat -c '%a' /run/sberdisk/token.json
if($LASTEXITCODE -ne 0 -or $mode -ne '600'){throw 'JWT file permissions must be 0600'}
docker exec $container test -x $rclone
if($LASTEXITCODE -ne 0){throw 'Matching rclone/plugin release is not present'}
docker exec $container mountpoint -q /mnt/sberdisk
if($LASTEXITCODE -eq 0){
    Write-Host 'FUSE mount is already active; no action taken.'
    return
}
if($CheckOnly){
    Write-Host 'Mount not active; JWT and rclone host present.'
    return
}
Write-Host 'Checking remote (names not printed)...'
$oldPreference=$ErrorActionPreference
try{
    $ErrorActionPreference='Continue'
    docker exec -e $pluginEnv -e $configEnv $container $rclone lsf sber: --max-depth 1 2>$null | Out-Null
    $probeExit=$LASTEXITCODE
} finally {
    $ErrorActionPreference=$oldPreference
}
if($probeExit -ne 0){throw 'Real SberDisk API listing unsuccessful; mount not started'}
docker exec -e $pluginEnv -e $configEnv $container $rclone mount sber: /mnt/sberdisk --read-only --vfs-cache-mode=off --daemon
if($LASTEXITCODE -ne 0){throw 'FUSE mount failed'}
docker exec $container mountpoint -q /mnt/sberdisk
if($LASTEXITCODE -ne 0){throw 'FUSE mountpoint verification failed'}
Write-Host 'Read-only FUSE disk mounted at /mnt/sberdisk inside clean Ubuntu.'
