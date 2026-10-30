# Copy ONLY a scoped SberDisk JWT from Windows to a clean Ubuntu rclone
# container, via standard input, atomically, into tmpfs (no token in argv).
param(
    [string]$TokenFile = (Join-Path $env:LOCALAPPDATA 'go-sberdisk\secrets\token.json'),
    [switch]$CheckOnly
)
$ErrorActionPreference='Stop'
$container='go-sberdisk-live'
$state = docker inspect $container --format '{{.State.Running}}'
if($LASTEXITCODE -ne 0 -or $state -ne 'true'){throw 'Clean rclone container not available'}
$hostLookup = docker exec $container getent hosts apigw.sberdisk.ru
if($LASTEXITCODE -ne 0 -or $hostLookup -match '(?m)^127\.'){throw 'Refusing to use mock API container'}
docker exec $container test -d /run/sberdisk
if($LASTEXITCODE -ne 0){throw 'Private in-memory token directory not available'}
if($CheckOnly) {
    Write-Host 'Clean Ubuntu rclone container is available; token was not accessed.'
    return
}
if(!(Test-Path -LiteralPath $TokenFile -PathType Leaf)){throw 'No JWT file; complete browser login first'}
$inputText = $null
$scopedToken = $null
try {
    $inputText = Get-Content -LiteralPath $TokenFile -Raw -Encoding UTF8
    $credential = ConvertFrom-Json -InputObject $inputText
    $scopedToken = [string]$credential.authorization
    if($scopedToken -notmatch '^[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+$') {
        throw 'The browser credential store does not contain a JWT'
    }
    # No SSO browser state, session cookies or signed URLs cross this channel.
    $payload = @{authorization=$scopedToken} | ConvertTo-Json -Compress
    $payload | docker exec -i $container sh -c 'set -eu; umask 077; t=$(mktemp /run/sberdisk/.token-XXXXXX); cat > "$t"; chmod 600 "$t"; mv -f "$t" /run/sberdisk/token.json'
    if($LASTEXITCODE -ne 0){throw 'Secure in-memory JWT transfer failed'}
} finally {
    $inputText=$null
    $scopedToken=$null
    $payload=$null
    $credential=$null
}
$mode=docker exec $container stat -c '%a' /run/sberdisk/token.json
if($LASTEXITCODE -ne 0 -or $mode -ne '600'){throw 'Unsafe container token permissions'}
Write-Host 'SberDisk JWT atomically transferred to Ubuntu tmpfs, 0600; no token printed.'
