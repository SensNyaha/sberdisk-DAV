# Secure, operator-run login for the CLEAN Ubuntu live rclone plugin container.
# No token is embedded in this file or passed in command-line arguments.
# Requires a locally running go-sberdisk-live container and its independent
# rclone host + .so built from the exact same Go/rclone dependencies.
param([switch]$CheckOnly, [switch]$InsecureSkipVerify)
$ErrorActionPreference = 'Stop'
$container = 'go-sberdisk-live'
$rclone = '/opt/sberdisk-plugin-current/rclone'
$pluginEnv = 'RCLONE_PLUGIN_PATH=/opt/sberdisk-plugin-current'
$configEnv = 'RCLONE_CONFIG=/run/sberdisk/rclone.conf'

$state = docker inspect $container --format '{{.State.Running}}' 2>$null
if ($LASTEXITCODE -ne 0 -or $state -ne 'true') {
    throw "Clean Ubuntu container is not running: $container"
}
$hosts = docker exec $container getent hosts apigw.sberdisk.ru
if ($LASTEXITCODE -ne 0 -or $hosts -match '(?m)^127\.') {
    throw 'Refusing auth: real API DNS must not resolve to local mock server'
}
# rclone currently emits a non-fatal provider overview warning on stderr.
# Temporarily avoid converting that warning into a terminating PS5 native error.
$oldPreference = $ErrorActionPreference
try {
    $ErrorActionPreference = 'Continue'
    $registered = docker exec -e $pluginEnv -e $configEnv $container $rclone config providers 2>$null | Out-String
    $providerExit = $LASTEXITCODE
} finally {
    $ErrorActionPreference = $oldPreference
}
if ($providerExit -ne 0 -or $registered -notmatch '"Name":\s*"sberdisk"') {
    throw 'Native SberDisk .so plugin is not loaded by the rclone host'
}
Write-Host 'Verified: clean Ubuntu container, actual API DNS and dynamic rclone plugin.'
if ($CheckOnly) { return }
docker exec $container sed -i '/^insecure_skip_verify[[:space:]]*=/d' /run/sberdisk/rclone.conf
if ($LASTEXITCODE -ne 0) { throw 'Failed to reset SberDisk TLS override' }
if ($InsecureSkipVerify) {
    'insecure_skip_verify = true' | docker exec -i $container sh -c 'cat >> /run/sberdisk/rclone.conf'
    if ($LASTEXITCODE -ne 0) { throw 'Failed to set SberDisk TLS override' }
}

Write-Host 'Enter ONLY the SberDisk Authorization JWT. Do not paste Sber ID cookies.'
$secure = Read-Host 'Authorization JWT' -AsSecureString
$ptr = [IntPtr]::Zero
$tokenText = $null
$json = $null
try {
    $ptr = [Runtime.InteropServices.Marshal]::SecureStringToBSTR($secure)
    $tokenText = [Runtime.InteropServices.Marshal]::PtrToStringBSTR($ptr).Trim()
    if ($tokenText.StartsWith('Authorization=')) {
        $tokenText = ($tokenText.Substring('Authorization='.Length) -split ';',2)[0].Trim()
    }
    if ($tokenText -notmatch '^[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+$') {
        throw 'Input is not a JWT; token was not transferred'
    }
    $json = @{ authorization = $tokenText } | ConvertTo-Json -Compress
    $json | docker exec -i $container sh -c 'umask 077; cat > /run/sberdisk/token.json'
    if ($LASTEXITCODE -ne 0) { throw 'Protected container token import failed' }
} finally {
    if ($ptr -ne [IntPtr]::Zero) {
        [Runtime.InteropServices.Marshal]::ZeroFreeBSTR($ptr)
    }
    $secure = $null
    $tokenText = $null
    $json = $null
}
$mode = docker exec $container stat -c '%a' /run/sberdisk/token.json
if ($LASTEXITCODE -ne 0 -or $mode -ne '600') {
    throw 'Unsafe token permissions; expected 0600'
}
Write-Host 'Token is held only in container tmpfs (0600). Checking real API via rclone...'
docker exec -e $pluginEnv -e $configEnv $container $rclone lsf sber: --max-depth 1
if ($LASTEXITCODE -ne 0) {
    throw 'Real SberDisk listing failed; read-only mount was NOT started'
}
docker exec $container mountpoint -q /mnt/sberdisk
if ($LASTEXITCODE -eq 0) {
    Write-Host 'JWT refreshed. Existing read-only FUSE mount remains active.'
    return
}
Write-Host 'Listing succeeded. Starting read-only rclone FUSE mount...'
docker exec -e $pluginEnv -e $configEnv $container $rclone mount sber: /mnt/sberdisk --read-only --vfs-cache-mode=off --daemon
if ($LASTEXITCODE -ne 0) { throw 'rclone FUSE mount failed' }
docker exec $container findmnt -T /mnt/sberdisk -o TARGET,FSTYPE,SOURCE,OPTIONS
if ($LASTEXITCODE -ne 0) { throw 'FUSE mount not detected' }
Write-Host 'Mount available INSIDE container: /mnt/sberdisk (read-only).'
