param(
    [Parameter(Mandatory=$true)][string]$Container,
    [Parameter(Mandatory=$true)][string]$OutputDirectory,
    [ValidateRange(5,60)][int]$IntervalSeconds=15,
    [ValidateRange(1,240)][int]$MaxMinutes=45
)
# Read-only observation of one isolated offline acceptance container.
# Does not restart/stop/remove anything or access cloud credentials.
$ErrorActionPreference = 'Stop'
$nativeLarge = $Container -match '^go-sberdisk-ordinary3gib-native-4mib-[a-f0-9]{16}$'
$oneOwner1G = $Container -match '^sberdisk-one-owner-offline1g-[a-f0-9]{7}$'
if (-not $nativeLarge -and -not $oneOwner1G -and $Container -notmatch '^go-sberdisk-[a-z0-9-]+-endurance[0-9]+$') {
    throw 'Expected exact offline endurance container name'
}
$expectedNanoCpus = if ($oneOwner1G) { 1000000000 } else { 2000000000 }
if (-not (Test-Path -LiteralPath $OutputDirectory -PathType Container)) {
    throw 'Expected existing evidence directory'
}
$log = Join-Path $OutputDirectory 'resource-samples.jsonl'
$terminal = Join-Path $OutputDirectory 'docker-terminal.json'
$deadline = [DateTimeOffset]::UtcNow.AddMinutes($MaxMinutes)
function Snapshot {
    param([string]$Name)
    # Explicit projection: never dump Config.Env, credentials, or other mounts.
    $inspect = docker inspect $Name
    if ($LASTEXITCODE -ne 0) { throw 'Container inspect failed' }
    $c = ($inspect | ConvertFrom-Json)[0]
    if ($c.Name -ne ('/'+$Name) -or $c.HostConfig.NetworkMode -ne 'none' -or
        $c.HostConfig.Memory -ne 2147483648 -or $c.HostConfig.NanoCpus -ne $expectedNanoCpus -or
        ($oneOwner1G -and $c.HostConfig.MemorySwap -ne $c.HostConfig.Memory)) {
        throw 'Unexpected container identity or resource policy'
    }
    [ordered]@{
        time_utc = [DateTimeOffset]::UtcNow.ToString('o')
        id = $c.Id
        name = $Name
        image = $c.Image
        started_at = $c.State.StartedAt
        finished_at = $c.State.FinishedAt
        status = $c.State.Status
        exit_code = $c.State.ExitCode
        oom_killed = $c.State.OOMKilled
        memory_limit = $c.HostConfig.Memory
        nano_cpus = $c.HostConfig.NanoCpus
        network = $c.HostConfig.NetworkMode
    }
}
$originalId = $null
while ([DateTimeOffset]::UtcNow -lt $deadline) {
    $s = Snapshot $Container
    if ($null -eq $originalId) { $originalId = $s.id }
    if ($s.id -ne $originalId) { throw 'Container replaced during observation' }
    if ($s.status -eq 'exited') {
        $s | ConvertTo-Json -Depth 4 | Set-Content -LiteralPath $terminal -Encoding UTF8
        Write-Output ("ENDURANCE_TERMINAL exit="+$s.exit_code+" oom="+$s.oom_killed)
        exit 0
    }
    if ($s.status -ne 'running') { throw 'Unexpected container state' }
    $raw = docker exec $Container cat /sys/fs/cgroup/memory.current /sys/fs/cgroup/memory.peak /sys/fs/cgroup/memory.events /sys/fs/cgroup/memory.stat /sys/fs/cgroup/cpu.stat
    if ($LASTEXITCODE -ne 0) {
        # Container may have exited between inspect and exec; retry inspection
        # rather than treating a missing sample as zero memory or no OOM.
        $after = Snapshot $Container
        if ($after.id -eq $originalId -and $after.status -eq 'exited') {
            $after | ConvertTo-Json -Depth 4 | Set-Content -LiteralPath $terminal -Encoding UTF8
            exit 0
        }
        throw 'Resource observation failed'
    }
    $lines = @($raw)
    if ($lines.Count -lt 3 -or $lines[0] -notmatch '^\d+$' -or $lines[1] -notmatch '^\d+$') {
        throw 'Missing cgroup memory counters'
    }
    $s.memory_current = [long]$lines[0]
    $s.memory_peak = [long]$lines[1]
    $metrics = @{}
    $cpu = @{}
    foreach ($line in $lines[2..($lines.Count-1)]) {
        if ($line -match '^(anon|file|kernel|inactive_file|active_file|max|oom|oom_kill|oom_group_kill) (\d+)$') {
            $metrics[$Matches[1]] = [long]$Matches[2]
        }
        if ($line -match '^(usage_usec|user_usec|system_usec|nr_periods|nr_throttled|throttled_usec) (\d+)$') {
            $cpu[$Matches[1]] = [long]$Matches[2]
        }
    }
    foreach ($key in @('anon','file','kernel','max','oom','oom_kill','oom_group_kill')) {
        if (-not $metrics.ContainsKey($key)) { throw ('Missing memory counter: '+$key) }
    }
    $s.memory = $metrics
    foreach ($key in @('usage_usec','nr_periods','nr_throttled','throttled_usec')) {
        if (-not $cpu.ContainsKey($key)) { throw ('Missing CPU counter: '+$key) }
    }
    $s.cpu = $cpu
    if ($nativeLarge) {
        # -x keeps the kernel FUSE mount out of physical filesystem usage.
        # The emulator and namespace paths are fixed by this fixture.
        $disk = docker exec $Container du -s -x -B1 /proof/large-ordinary/state /proof/large-ordinary/cloud 2>$null
        $s.disk_sample_complete = $false
        if ($LASTEXITCODE -ne 0) {
            $after = Snapshot $Container
            if ($after.id -eq $originalId -and $after.status -eq 'exited') {
                $after | ConvertTo-Json -Depth 4 | Set-Content -LiteralPath $terminal -Encoding UTF8
                exit 0
            }
            if ($after.id -ne $originalId -or $after.status -ne 'running') { throw 'Unexpected container state' }
        } else {
            $allocated = @{}
            foreach ($line in $disk) {
                if ($line -match '^(\d+)\s+/proof/large-ordinary/(state|cloud)$') {
                    $allocated[$Matches[2]] = [long]$Matches[1]
                }
            }
            if ($allocated.Count -ne 2) { throw 'Missing native disk counters' }
            $s.disk_allocated_bytes = $allocated
            $s.disk_sample_complete = $true
        }
    }
    $s | ConvertTo-Json -Depth 5 -Compress | Add-Content -LiteralPath $log -Encoding UTF8
    Write-Output ("RUNNING current="+$s.memory_current+" anon="+$metrics.anon+" file="+$metrics.file+" oom="+$metrics.oom)
    Start-Sleep -Seconds $IntervalSeconds
}
Write-Output 'OBSERVATION_DEADLINE: workload was not stopped'
exit 2
