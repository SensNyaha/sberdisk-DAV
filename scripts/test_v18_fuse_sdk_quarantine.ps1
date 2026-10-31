# Real kernel FUSE in TWO fresh isolated, offline Docker containers.
# Built-in, build-tagged TEST backend exclusively; no SberDisk endpoints.
param(
  [Parameter(Mandatory=$true)][string]$BinaryHostPath,
  [string]$Image = 'go-sberdisk-ubuntu-test:24.04',
  [ValidateSet('503','disconnect','conflict')][string]$Fault='503',
  [string]$Prefix='sberdisk-v18-fuse-isolated-unique'
)
$ErrorActionPreference='Stop'
if (!(Test-Path -LiteralPath $BinaryHostPath -PathType Leaf)){throw 'Missing offline FUSE Linux binary'}
$fixture = Join-Path $PSScriptRoot '..\integrations\rclone\testdata\v18_fuse_isolated.sh'
if (!(Test-Path -LiteralPath $fixture -PathType Leaf)){throw 'Missing isolated Linux test script'}
if ($Prefix -notmatch '^[a-z][a-z0-9-]{8,65}$'){throw 'Invalid isolated prefix'}
$journal="$Prefix-journal"
$cache="$Prefix-cache"
$mock="$Prefix-mock"
$first="$Prefix-prepare"
$second="$Prefix-recover"
$volumes=@($journal,$cache,$mock)
$existingVols=@(docker volume ls --format '{{.Name}}')
$existingContainers=@(docker ps -a --format '{{.Names}}')
foreach($n in $volumes){if($existingVols -contains $n){throw "Refusing to reuse existing volume: $n"}}
foreach($n in @($first,$second)){if($existingContainers -contains $n){throw "Refusing existing container: $n"}}
foreach($n in $volumes){& docker volume create $n | Out-Null; if($LASTEXITCODE -ne 0){throw "Cannot create volume $n"}}
function Invoke-V18([string]$phase,[string]$name){
  $argsList=@(
   'create','--name',$name,'--network','none',
   '--cap-add','SYS_ADMIN','--device','/dev/fuse',
   '--security-opt','apparmor=unconfined',
   '--cpus','2','--memory','2g','--memory-swap','2g',
   '--mount',"type=volume,src=$journal,dst=/v18-journal",
   '--mount',"type=volume,src=$cache,dst=/v18-vfs-cache",
   '--mount',"type=volume,src=$mock,dst=/tmp/sberdisk-mock-rw/v18",
   '-e','SBERDISK_V18_OFFLINE_FUSE=1',
   '-e','SBERDISK_V17_OFFLINE_LAB=1',
   '-e','SBERDISK_OFFLINE_RW_TEST=1',
   '-e',"SBERDISK_V18_FAULT=$Fault",
   $Image,'/bin/bash','/opt/v18_fuse_isolated.sh',$phase
  )
  & docker @argsList | Out-Null
  if($LASTEXITCODE -ne 0){throw "Failed to create $phase container"}
  & docker cp $BinaryHostPath "$($name):/opt/sberdisk-v18-fuse-lab"
  if($LASTEXITCODE -ne 0){throw 'Failed to copy test backend'}
  & docker cp $fixture "$($name):/opt/v18_fuse_isolated.sh"
  if($LASTEXITCODE -ne 0){throw 'Failed to copy test script'}
  & docker start -a $name
  if($LASTEXITCODE -ne 0){throw "$phase FUSE test failed; retain isolated container and all volumes"}
  & docker rm $name | Out-Null
  if($LASTEXITCODE -ne 0){throw "Unable to remove completed isolated container"}
}
Invoke-V18 'prepare' $first
Write-Output 'V18_FIRST_ISOLATED_FUSE_CONTAINER_REMOVED'
Invoke-V18 'recover' $second
Write-Output 'V18_SECOND_ISOLATED_FUSE_CONTAINER_REMOVED'
Write-Output "V18_REAL_FUSE_VFS_SDK_QUARANTINE_PASS fault=$Fault"
Write-Output "Retained evidence volumes: $journal ; $cache ; $mock"
