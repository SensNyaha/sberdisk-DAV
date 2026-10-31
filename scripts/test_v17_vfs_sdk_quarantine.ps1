# Actual rclone VFS replay => actual experimental SberDisk RW backend
# => actual SDK sandbox journal => HTTP fixture on isolated loopback.
# No SberDisk host, token, internet, FUSE or production mount.
param(
  [Parameter(Mandatory=$true)][string]$BinaryHostPath,
  [string]$Image = 'go-sberdisk-ubuntu-test:24.04',
  [string]$Prefix = 'sberdisk-v17-unique-offline',
  [ValidateSet('503','disconnect')][string]$Fault = '503'
)
$ErrorActionPreference = 'Stop'
if (!(Test-Path -LiteralPath $BinaryHostPath -PathType Leaf)) { throw 'Missing v17 build-tagged offline binary' }
if ($Prefix -notmatch '^[a-z][a-z0-9-]{8,65}$') { throw 'Invalid test name prefix' }
$journal = "$Prefix-journal"
$cache = "$Prefix-cache"
$backing = "$Prefix-mock"
$first = "$Prefix-prepare"
$second = "$Prefix-recover"
$vols = @($journal,$cache,$backing)
$oldVolumes = @(docker volume ls --format '{{.Name}}')
$oldContainers = @(docker ps -a --format '{{.Names}}')
foreach($name in $vols) {
  if ($oldVolumes -contains $name) { throw "Existing volume; refusing reuse: $name" }
}
foreach($name in @($first,$second)) {
  if ($oldContainers -contains $name) { throw "Existing test container; refusing reuse: $name" }
}
foreach($name in $vols) {
  & docker volume create $name | Out-Null
  if ($LASTEXITCODE -ne 0) { throw "Cannot allocate isolated named volume: $name" }
}
function Invoke-V17Phase([string]$Phase,[string]$ContainerName) {
  $argsList = @(
    'create','--name',$ContainerName,'--network','none',
    '--cpus','2','--memory','2g','--memory-swap','2g',
    '--mount',"type=volume,src=$journal,dst=/v17-journal",
    '--mount',"type=volume,src=$cache,dst=/v17-vfs-cache",
    '--mount',"type=volume,src=$backing,dst=/tmp/sberdisk-mock-rw/v17",
    '-e','SBERDISK_V17_OFFLINE_LAB=1',
    '-e','SBERDISK_OFFLINE_RW_TEST=1',
    $Image,'/bin/sh','-c',
    "chmod 700 /v17-journal /v17-vfs-cache /tmp/sberdisk-mock-rw/v17 && /opt/sberdisk-v17-offline-lab -phase=$Phase -fault=$Fault"
  )
  & docker @argsList | Out-Null
  if ($LASTEXITCODE -ne 0) { throw "Cannot create isolated $Phase container" }
  & docker cp $BinaryHostPath "$($ContainerName):/opt/sberdisk-v17-offline-lab"
  if ($LASTEXITCODE -ne 0) { throw 'Cannot copy isolated Go test binary' }
  & docker start -a $ContainerName
  if ($LASTEXITCODE -ne 0) { throw "v17 $Phase failed; volumes and container retained for diagnosis" }
  & docker rm $ContainerName | Out-Null
  if ($LASTEXITCODE -ne 0) { throw "Cannot remove completed v17 $Phase container" }
}
Invoke-V17Phase 'prepare' $first
Write-Output 'V17_FIRST_CONTAINER_DELETED_WITH_JOURNAL_AND_VFS_CACHE_INTACT'
Invoke-V17Phase 'recover' $second
Write-Output 'V17_SECOND_CONTAINER_DELETED_WITH_JOURNAL_AND_VFS_CACHE_INTACT'
Write-Output "V17_REAL_VFS_REAL_SDK_NO_DUPLICATE_SESSION_PASS fault=$Fault"
Write-Output "Volumes intentionally retained: $journal ; $cache ; $backing"
