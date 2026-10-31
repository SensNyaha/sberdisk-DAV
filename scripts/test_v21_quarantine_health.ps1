# Inspect a retained v18 or v22 FUSE test journal read-only.
# No cloud, no token, no FUSE, no network, no journal writes.
param(
 [Parameter(Mandatory=$true)][string]$BinaryHostPath,
 [string]$JournalVolume='sberdisk-v22-20261031-fuse409-a1-journal',
 [string]$Image='go-sberdisk-ubuntu-test:24.04',
 [string]$ContainerName='sberdisk-v21-health-a1'
)
$ErrorActionPreference='Stop'
if (!(Test-Path -LiteralPath $BinaryHostPath -PathType Leaf)){throw 'Missing offline Linux monitor binary'}
if($ContainerName -notmatch '^sberdisk-v21-[a-z0-9-]+$'){throw 'Unsafe container name'}
if($JournalVolume -notmatch '^sberdisk-v(18|22)-[a-z0-9-]+-journal$'){
 throw 'Only explicitly isolated v18/v22 journal evidence is allowed'
}
if(!(@(docker volume ls --format '{{.Name}}') -contains $JournalVolume)){
 throw 'Refusing to auto-create nonexistent evidence volume'
}
if(@(docker ps -a --format '{{.Names}}') -contains $ContainerName){
 throw 'Existing container must never be replaced'
}
$root='/_go_sberdisk_rwtest_v18fuseoffline2026'
$cmd="/opt/sberdisk-rwhealth -sandbox-root '$root' -journal-dir /journal -review-after 24h -max-pending 0 -format json && /opt/sberdisk-rwhealth -sandbox-root '$root' -journal-dir /journal -review-after 24h -max-pending 0 -format prometheus"
$argsList=@(
 'create','--name',$ContainerName,'--network','none',
 '--cpus','2','--memory','2g','--memory-swap','2g',
 '--mount',"type=volume,src=$JournalVolume,dst=/journal,readonly",
 $Image,'/bin/sh','-c',$cmd
)
& docker @argsList | Out-Null
if($LASTEXITCODE -ne 0){throw 'Cannot create isolated monitor'}
& docker cp $BinaryHostPath "$($ContainerName):/opt/sberdisk-rwhealth"
if($LASTEXITCODE -ne 0){throw 'Cannot stage read-only CLI'}
$result=@(docker start -a $ContainerName)
if($LASTEXITCODE -ne 0){throw 'Read-only monitor failed; container and journal retained'}
$result | ForEach-Object { Write-Output $_ }
$all=$result -join [Environment]::NewLine
if ($all -notmatch '"pendingTotal": 1' -or
    $all -notmatch '"pendingBytesKnown": 1048576' -or
    $all -notmatch '"alert": true' -or
    $all -notmatch 'sberdisk_rw_quarantine_pending_total 1' -or
    $all -notmatch 'sberdisk_rw_quarantine_alert 1'){
 throw 'Monitoring inventory/alert acceptance failed; evidence retained'
}
if($all -match 'v18-fuse-pending-1mib.bin|sessionId|authorization'){
 throw 'Monitoring output leaked sensitive/object-identifying fields'
}
& docker rm $ContainerName | Out-Null
if($LASTEXITCODE -ne 0){throw 'Cannot remove completed monitor'}
Write-Output 'V21_READONLY_EXISTING_FUSE_JOURNAL_HEALTH_PASS'
Write-Output "Evidence volume retained unchanged: $JournalVolume"
