# Deploy a new dynamically loaded rclone Go plugin WITHOUT replacing a loaded .so.
param(
    [Parameter(Mandatory=$true)][ValidatePattern('^[A-Za-z0-9][A-Za-z0-9_.-]{0,62}$')][string]$Release,
    [Parameter(Mandatory=$true)][string]$PluginBinary
)
$ErrorActionPreference = 'Stop'
$container = 'go-sberdisk-live'
$project = (Resolve-Path (Join-Path $PSScriptRoot '..\..\..')).Path
$hostBinary = Join-Path $project 'dist\rclone-ubuntu24.04\rclone-host-linux-amd64'
if (!(Test-Path -LiteralPath $hostBinary) -or !(Test-Path -LiteralPath $PluginBinary)) {
    throw 'Provide both a matching rclone host and a freshly built .so plugin'
}
$mount = docker exec $container mountpoint -q /mnt/sberdisk
if ($LASTEXITCODE -eq 0) {
    throw 'FUSE mount is active. First unmount it; loaded Go .so files must never be overwritten'
}
$destination = "/opt/sberdisk-plugin-$Release"
docker exec $container test -e $destination
if ($LASTEXITCODE -eq 0) {
    throw "Version $Release already exists. Choose a new immutable release name"
}
docker exec $container mkdir $destination
if ($LASTEXITCODE -ne 0) {throw 'Cannot create new plugin release directory'}
docker cp $hostBinary "${container}:${destination}/rclone"
if ($LASTEXITCODE -ne 0) {throw 'Cannot deploy rclone host'}
docker cp $PluginBinary "${container}:${destination}/librcloneplugin_backend_sberdisk.so"
if ($LASTEXITCODE -ne 0) {throw 'Cannot deploy plugin'}
docker exec $container chmod 755 "$destination/rclone"
if ($LASTEXITCODE -ne 0) {throw 'Cannot set rclone executable permission'}
# Match registration only, and avoid treating the known harmless overview warning
# as a terminating PowerShell 5 stderr exception.
$oldPreference = $ErrorActionPreference
try {
    $ErrorActionPreference = 'Continue'
    $providers = docker exec -e "RCLONE_PLUGIN_PATH=$destination" $container "$destination/rclone" config providers 2>$null | Out-String
    $providerStatus = $LASTEXITCODE
} finally {
    $ErrorActionPreference = $oldPreference
}
if ($providerStatus -ne 0 -or $providers -notmatch '"Name":\s*"sberdisk"') {
    throw 'The new dynamic Go plugin did not register; previous release remains selected'
}
# Atomic symlink swap, never overwrite the active binary/.so in-place.
docker exec $container ln -s $destination /opt/sberdisk-plugin-next
if ($LASTEXITCODE -ne 0) {throw 'Cannot prepare next release symlink'}
docker exec $container mv -Tf /opt/sberdisk-plugin-next /opt/sberdisk-plugin-current
if ($LASTEXITCODE -ne 0) {throw 'Cannot switch to the next plugin release'}
Write-Host "Selected $Release. Mount again using mount-live.ps1 or connect-live.ps1."
