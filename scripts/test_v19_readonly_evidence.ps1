# Read-only audit of actual retained v18 FUSE journal and VFS cache.
# No FUSE privileges, cloud network, JWT, cloud mutation or volume cleanup.
param(
  [Parameter(Mandatory=$true)][string]$BinaryHostPath,
  [string]$Image='go-sberdisk-ubuntu-test:24.04',
  [string]$JournalVolume='sberdisk-v18-20261031-fuse-a5-journal',
  [string]$CacheVolume='sberdisk-v18-20261031-fuse-a5-cache',
  [string]$ContainerName='sberdisk-v19-review-a1'
)
$ErrorActionPreference='Stop'
if (!(Test-Path -LiteralPath $BinaryHostPath -PathType Leaf)){throw 'Missing local build-tagged v19 binary'}
if($ContainerName -notmatch '^sberdisk-v19-[a-z0-9-]+$'){throw 'Only isolated v19 container names permitted'}
foreach($volume in @($JournalVolume,$CacheVolume)){
  if($volume -notmatch '^sberdisk-v18-[a-z0-9-]+-(journal|cache)$'){
    throw 'Only v18 dedicated FUSE test volumes permitted'
  }
  if(!(@(docker volume ls --format '{{.Name}}') -contains $volume)){
    throw "Refusing nonexistent source volume (Docker must not auto-create): $volume"
  }
}
if(@(docker ps -a --format '{{.Names}}') -contains $ContainerName){
  throw 'Refusing to replace an existing container'
}
$argsList=@(
 'create','--name',$ContainerName,'--network','none',
 '--cpus','2','--memory','2g','--memory-swap','2g',
 '--mount',"type=volume,src=$JournalVolume,dst=/journal,readonly",
 '--mount',"type=volume,src=$CacheVolume,dst=/cache,readonly",
 '-e','SBERDISK_V19_READONLY_LAB=1',
 '-e','SBERDISK_V17_OFFLINE_LAB=1',
 $Image,'/opt/sberdisk-v19-review-lab'
)
& docker @argsList | Out-Null
if($LASTEXITCODE -ne 0){throw 'Cannot create isolated offline audit container'}
& docker cp $BinaryHostPath "$($ContainerName):/opt/sberdisk-v19-review-lab"
if($LASTEXITCODE -ne 0){throw 'Cannot inject offline audit executable'}
& docker start -a $ContainerName
if($LASTEXITCODE -ne 0){throw 'Read-only audit failed; evidence volumes and container retained'}
& docker rm $ContainerName | Out-Null
if($LASTEXITCODE -ne 0){throw 'Unable to remove completed audit container'}
Write-Output 'V19_V18_CACHE_AND_JOURNAL_IMMUTABLE_EVIDENCE_PASS'
Write-Output "Retained and unchanged volumes: $JournalVolume and $CacheVolume"
