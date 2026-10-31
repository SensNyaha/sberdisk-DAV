# REAL rclone VFS disk-cache replay, via offline mock backend.
# This deliberately DOES NOT mount FUSE or use the SberDisk API.
param(
  [Parameter(Mandatory=$true)][string]$BinaryHostPath,
  [string]$Image = 'go-sberdisk-ubuntu-test:24.04',
  [string]$Prefix = 'sberdisk-v16-vfs-offline'
)
$ErrorActionPreference = 'Stop'
if (!(Test-Path -LiteralPath $BinaryHostPath -PathType Leaf)) { throw 'Missing offline Linux test binary' }
if ($Prefix -notmatch '^[a-z][a-z0-9-]{8,65}$') { throw 'Invalid isolated name prefix' }
$cache = "$Prefix-cache"
$store = "$Prefix-store"
$prepare = "$Prefix-prepare"
$recover = "$Prefix-recover"
$existingVolumes = @(docker volume ls --format '{{.Name}}')
$existingContainers = @(docker ps -a --format '{{.Names}}')
foreach($name in @($cache,$store)) {
  if ($existingVolumes -contains $name) { throw "Volume already exists, refusing reuse: $name" }
}
foreach($name in @($prepare,$recover)) {
  if ($existingContainers -contains $name) { throw "Container already exists, refusing reuse: $name" }
}
foreach($volume in @($cache,$store)) {
  & docker volume create $volume | Out-Null
  if ($LASTEXITCODE -ne 0) { throw 'Cannot create isolated named volume' }
}
function Invoke-VFSPhase([string]$Phase,[string]$Name) {
  $argsList = @(
    'create','--name',$Name,'--network','none',
    '--cpus','2','--memory','2g','--memory-swap','2g',
    '--mount',"type=volume,src=$cache,dst=/v16-vfs-cache",
    '--mount',"type=volume,src=$store,dst=/tmp/sberdisk-mock-rw/v16",
    '-e','SBERDISK_OFFLINE_RW_TEST=1',
    '-e','SBERDISK_V16_OFFLINE_LAB=1',
    $Image,'/bin/sh','-c',
    "chmod 700 /v16-vfs-cache /tmp/sberdisk-mock-rw/v16 && /opt/v16-vfs-lab -phase=$Phase"
  )
  & docker @argsList | Out-Null
  if ($LASTEXITCODE -ne 0) { throw "Cannot create v16 $Phase container" }
  & docker cp $BinaryHostPath "$($Name):/opt/v16-vfs-lab"
  if ($LASTEXITCODE -ne 0) { throw 'Cannot copy offline lab binary' }
  & docker start -a $Name
  if ($LASTEXITCODE -ne 0) { throw "v16 $Phase failed; container and volumes retained" }
  & docker rm $Name | Out-Null
  if ($LASTEXITCODE -ne 0) { throw "Cannot remove completed $Phase container" }
}
Invoke-VFSPhase 'prepare' $prepare
Write-Output 'V16_PREPARE_CONTAINER_DELETED'
Invoke-VFSPhase 'recover' $recover
Write-Output 'V16_RECOVER_CONTAINER_DELETED'
Write-Output 'V16_OFFLINE_RCLONE_VFS_CACHE_REPLAY_ACCEPTANCE_PASS'
Write-Output "Retained volumes: $cache and $store"
