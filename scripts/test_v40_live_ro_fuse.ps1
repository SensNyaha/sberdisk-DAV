# Bounded LIVE read-only smoke of ALREADY mounted SberDisk FUSE.
# Does not access tokens, print file names or mutate cloud/host state.
param(
 [string]$ContainerName='go-sberdisk-live',
 [int]$Repetitions=3
)
$ErrorActionPreference='Stop'
if($ContainerName -ne 'go-sberdisk-live'){throw 'Refusing non-production or unexpected container name'}
if($Repetitions -lt 1 -or $Repetitions -gt 5){throw 'Repetitions must be 1..5'}
$mount=@(docker exec $ContainerName findmnt -T /mnt/sberdisk -n -o FSTYPE,OPTIONS)
if($LASTEXITCODE -ne 0 -or $mount.Count -ne 1 -or
   $mount[0] -notmatch '^fuse\.rclone\s+ro(?:,|$)'){
 throw 'Production SberDisk mount is not confirmed fuse.rclone read-only'
}
Write-Output 'V40_LIVE_FUSE_RO_MOUNT_OPTIONS_PASS'
for($i=1;$i -le $Repetitions;$i++){
 # No filenames or file contents leave the production container.
 # This does not force rclone to bypass its local metadata cache.
 & docker exec $ContainerName sh -c 'timeout 30 ls -A /mnt/sberdisk >/dev/null'
 if($LASTEXITCODE -ne 0){throw "Bounded root listing failed on trial $i"}
}
Write-Output ('V40_LIVE_FUSE_READONLY_ROOT_LIST_'+$Repetitions+'_PASS')
$events=@(docker exec $ContainerName cat /sys/fs/cgroup/memory.events)
if($LASTEXITCODE -ne 0){throw 'Cannot inspect production cgroup memory events'}
$oom= @($events | Where-Object {$_ -match '^oom_kill\s+\d+$'})
if($oom.Count -ne 1 -or $oom[0] -notmatch '^oom_kill\s+0$'){
 throw 'Production cgroup reports OOM kill or unknown memory event state'
}
Write-Output 'V40_LIVE_FUSE_NO_OOM_KILL_PASS'
# Recheck RO after listing; no unsafe mount transitions permitted.
$after=@(docker exec $ContainerName findmnt -T /mnt/sberdisk -n -o FSTYPE,OPTIONS)
if($LASTEXITCODE -ne 0 -or $after.Count -ne 1 -or
   $after[0] -notmatch '^fuse\.rclone\s+ro(?:,|$)'){
 throw 'Mount changed after read-only test'
}
Write-Output 'V40_LIVE_FUSE_RO_UNCHANGED_PASS'
