# Offline-only two-container volume acceptance. No SberDisk/JWT/network.
# The test retains uniquely named Docker volumes as evidence; NEVER removes
# existing volumes or reaches any pre-existing Docker containers.
param(
    [Parameter(Mandatory=$true)][string]$BinaryHostPath,
    [string]$Image = "go-sberdisk-ubuntu-test:24.04",
    [string]$Prefix = "sberdisk-v15-20261031-offline"
)
$ErrorActionPreference = "Stop"
if (!(Test-Path -LiteralPath $BinaryHostPath -PathType Leaf)) {
    throw "Linux test executable not found"
}
if ($Prefix -notmatch '^[a-z][a-z0-9-]{8,70}$') {
    throw "Invalid isolated Docker name prefix"
}
$journal = "$Prefix-journal"
$cache = "$Prefix-vfs-cache"
$prepareContainer = "$Prefix-prepare"
$verifyContainer = "$Prefix-verify"

# NEVER reuse a volume: it may carry pending markers from another attempt.
foreach ($volume in @($journal, $cache)) {
    $matchingVolumes = @(docker volume ls --format '{{.Name}}' | Where-Object { $_ -eq $volume })
    if ($matchingVolumes.Count -ne 0) {
        throw "Volume already exists; refusing reuse: $volume"
    }
}
foreach ($containerName in @($prepareContainer, $verifyContainer)) {
    $matchingContainers = @(docker ps -a --format '{{.Names}}' | Where-Object { $_ -eq $containerName })
    if ($matchingContainers.Count -ne 0) {
        throw "Test container already exists; refusing replacement: $containerName"
    }
}
foreach ($volume in @($journal, $cache)) {
    & docker volume create $volume | Out-Null
    if ($LASTEXITCODE -ne 0) { throw "Cannot create isolated Docker volume" }
}

function Invoke-IsolatedPhase([string]$Phase, [string]$ContainerName) {
    Write-Output "V15_$($Phase.ToUpper())_CONTAINER_CREATE"
    $argsList = @(
        "create", "--name", $ContainerName, "--network", "none",
        "--cpus", "2", "--memory", "2g", "--memory-swap", "2g",
        "--mount", "type=volume,src=$journal,dst=/journal",
        "--mount", "type=volume,src=$cache,dst=/vfs-cache",
        "-e", "SBERDISK_V15_VOLUME_ACCEPTANCE=offline-only",
        "-e", "SBERDISK_V15_PHASE=$Phase",
        "-e", "SBERDISK_V15_JOURNAL_DIR=/journal",
        "-e", "SBERDISK_V15_CACHE_DIR=/vfs-cache",
        $Image, "/bin/sh", "-c",
        'chmod 700 /journal /vfs-cache && /opt/sberdisk-v15-sdk-tests -test.run=^TestSandboxDockerVolumeRecreation$ -test.v -test.timeout=30s'
    )
    & docker @argsList | Out-Null
    if ($LASTEXITCODE -ne 0) { throw "Cannot create isolated test container" }
    & docker cp $BinaryHostPath "$($ContainerName):/opt/sberdisk-v15-sdk-tests"
    if ($LASTEXITCODE -ne 0) { throw "Cannot inject offline test binary" }
    & docker start -a $ContainerName
    if ($LASTEXITCODE -ne 0) {
        throw "Offline Docker phase $Phase failed: retaining container for diagnosis"
    }
    & docker rm $ContainerName | Out-Null
    if ($LASTEXITCODE -ne 0) { throw "Cannot remove finished isolated container" }
}

Invoke-IsolatedPhase -Phase "prepare" -ContainerName $prepareContainer
Write-Output "V15_FIRST_CONTAINER_DELETED_WITH_VOLUMES_RETAINED"
Invoke-IsolatedPhase -Phase "verify" -ContainerName $verifyContainer
Write-Output "V15_SECOND_CONTAINER_DELETED_WITH_VOLUMES_RETAINED"
Write-Output "V15_DOCKER_RECREATE_OFFLINE_VOLUME_PERSISTENCE_PASS"
Write-Output "Volumes intentionally retained for read-only inspection: $journal / $cache"
