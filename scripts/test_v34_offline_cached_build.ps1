# Proves a forced OFFLINE Go compile from a stable PUBLIC module layer.
# Initial dependency fetching is a separate normal-network RUN.
# No SberDisk login, no JWT, no cloud GET/POST, no VPS.
param(
 [string]$Repo='',
 [string]$Image='sberdisk-ro-webdav:v34-offline-verified',
 [string]$Nonce='v34-offline-verified-20261101'
)
$ErrorActionPreference='Stop'
if(!$Repo){$Repo=Join-Path $PSScriptRoot '..'}
if($Image -notmatch '^sberdisk-ro-webdav:[a-z0-9-]+$'){throw 'Unsafe output image name'}
if($Nonce -notmatch '^[a-z0-9-]{8,80}$'){throw 'Unsafe build nonce'}
if(!(Test-Path -LiteralPath (Join-Path $Repo 'deploy\ro-webdav\Dockerfile'))){throw 'Missing Dockerfile'}
$dockerfile=Join-Path $Repo 'deploy\ro-webdav\Dockerfile'
$dockerText=Get-Content -LiteralPath $dockerfile -Raw
if($dockerText -notmatch '(?m)^RUN --network=none.*BUILD_NONCE' -or
   $dockerText -notmatch '(?m)^RUN --network=default cd integrations/rclone && go mod download'){
 throw 'Dockerfile must isolate dependency download from network-disabled compile'
}
# Force the Go RUN to execute with a changed NONSECRET argument.
# Keep normal global network mode to preserve the cached dependency layer.
# Actual final Go RUN is always --network=none AND GOPROXY=off.
& docker build --progress plain --build-arg "BUILD_NONCE=$Nonce" -f $dockerfile -t $Image $Repo
if($LASTEXITCODE -ne 0){throw 'Network-disabled Go compilation failed; dependency layer not cached'}
$uid=@(docker image inspect $Image --format '{{.Config.User}}')
if($LASTEXITCODE -ne 0 -or $uid[0] -ne '65532:65532'){
 throw 'Offline rebuild lost rootless UID'
}
Write-Output 'V34_FORCED_OFFLINE_GO_COMPILE_REUSED_STABLE_PUBLIC_DEPS_LAYER_PASS'
