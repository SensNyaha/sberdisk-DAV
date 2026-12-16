param(
    [switch]$InstallScheduledTask,
    [switch]$RemoveScheduledTask,
    [switch]$RunLoop
)

$ErrorActionPreference = 'Stop'
$taskName = 'SberDAV JWT renewal and VPS delivery'
$privateRoot = Join-Path $env:LOCALAPPDATA 'go-sberdisk'
$authCli = Join-Path $privateRoot 'bin\sberdisk-auth.exe'
$tokenFile = Join-Path $privateRoot 'secrets\token.json'
$profileDir = Join-Path $privateRoot 'dedicated-chrome-profile'
$sshKey = Join-Path $privateRoot 'ssh\vps-token-push'
$knownHosts = Join-Path $env:USERPROFILE '.ssh\known_hosts'
$statusFile = Join-Path $privateRoot 'state\auth-renewal-status.log'
$browser = 'C:\Program Files\Google\Chrome\Application\chrome.exe'
if (-not (Test-Path -LiteralPath $browser)) {
    $browser = 'C:\Program Files (x86)\Microsoft\Edge\Application\msedge.exe'
}
$ssh = Join-Path $env:WINDIR 'System32\OpenSSH\ssh.exe'
$sshKeygen = Join-Path $env:WINDIR 'System32\OpenSSH\ssh-keygen.exe'

function Set-PrivateAcl([string]$Path) {
    $identity = [Security.Principal.WindowsIdentity]::GetCurrent()
    $sid = '*' + $identity.User.Value
    & icacls.exe $Path /inheritance:r /grant:r "${sid}:(OI)(CI)F" | Out-Null
    if ($LASTEXITCODE -ne 0) { throw 'Could not set private ACL on SberDAV auth state' }
}

function Quote-WindowsArgument([string]$Value) {
    if ($Value -notmatch '[\s"]') { return $Value }
    $builder = New-Object System.Text.StringBuilder
    [void]$builder.Append('"')
    $slashes = 0
    foreach ($character in $Value.ToCharArray()) {
        if ($character -eq [char]92) { $slashes++; continue }
        if ($character -eq [char]34) {
            [void]$builder.Append(('\' * (2 * $slashes + 1)))
            [void]$builder.Append('"')
            $slashes = 0
            continue
        }
        if ($slashes -gt 0) { [void]$builder.Append(('\' * $slashes)); $slashes = 0 }
        [void]$builder.Append($character)
    }
    if ($slashes -gt 0) { [void]$builder.Append(('\' * (2 * $slashes))) }
    [void]$builder.Append('"')
    return $builder.ToString()
}

function Assert-Ready {
    foreach ($path in @($authCli, $tokenFile, $profileDir, $sshKey, $knownHosts, $browser, $ssh, $sshKeygen)) {
        if (-not (Test-Path -LiteralPath $path)) { throw "Required SberDAV auth input is missing: $path" }
    }
    & $sshKeygen -F '5.183.189.127' -f $knownHosts 2>$null | Out-Null
    if ($LASTEXITCODE -ne 0) { throw 'Pinned VPS host key is missing from the current user known_hosts file' }
}

function Write-AuthStatus([string]$Status) {
    $stateDir = Split-Path -Parent $statusFile
    New-Item -ItemType Directory -Force -Path $stateDir | Out-Null
    Set-PrivateAcl $stateDir
    $line = '{0} {1}{2}' -f [DateTime]::UtcNow.ToString('o'), $Status, [Environment]::NewLine
    [IO.File]::AppendAllText($statusFile, $line, (New-Object Text.UTF8Encoding($false)))
}

function Stop-ProcessQuietly([Diagnostics.Process]$Child) {
    if ($null -eq $Child) { return }
    try {
        if (-not $Child.HasExited) {
            $Child.Kill()
            $null = $Child.WaitForExit(5000)
        }
    }
    catch { }
}

function Get-DeliveryFailureReason([string]$Output, [int]$ExitCode) {
    if ($Output -match 'SBERDAV_TOKEN_PUSH_REJECTED') { return 'remote-policy' }
    if ($Output -match '(?i)permission denied \(publickey') { return 'ssh-auth' }
    if ($Output -match '(?i)host key verification failed|REMOTE HOST IDENTIFICATION HAS CHANGED') { return 'host-key' }
    if ($Output -match '(?i)timed out|connection reset|broken pipe|could not resolve|connection refused') { return 'transport' }
    if ($ExitCode -ne 0) { return 'remote-import' }
    return 'unknown'
}

function Invoke-RenewAndPush {
    $renewExit = 1
    $renewOutput = ''
    $renewProcess = $null
    try {
        $renewArguments = @(
            'auth', 'browser-renew',
            '--browser-path', $browser,
            '--profile-dir', $profileDir,
            '--token-file', $tokenFile
        )
        $renewInfo = New-Object System.Diagnostics.ProcessStartInfo
        $renewInfo.FileName = $authCli
        $renewInfo.Arguments = (($renewArguments | ForEach-Object { Quote-WindowsArgument ([string]$_) }) -join ' ')
        $renewInfo.UseShellExecute = $false
        $renewInfo.CreateNoWindow = $true
        $renewInfo.RedirectStandardOutput = $true
        $renewInfo.RedirectStandardError = $true
        $renewProcess = New-Object System.Diagnostics.Process
        $renewProcess.StartInfo = $renewInfo
        if (-not $renewProcess.Start()) { throw 'Could not start protected SberDisk token renewal' }
        $renewStdout = $renewProcess.StandardOutput.ReadToEndAsync()
        $renewStderr = $renewProcess.StandardError.ReadToEndAsync()
        if (-not $renewProcess.WaitForExit(60000)) {
            Stop-ProcessQuietly $renewProcess
            throw 'SberDisk token renewal exceeded 60 seconds'
        }
        $renewOutput = $renewStdout.Result + $renewStderr.Result
        $renewExit = $renewProcess.ExitCode
    }
    catch {
        Stop-ProcessQuietly $renewProcess
        $renewOutput = [string]$_.Exception.Message
        $renewExit = 1
    }
    $renewStatus = if ($renewExit -eq 0) { 'ok-or-not-due' } elseif ($renewOutput -match 'action_required') { 'manual-login-required' } else { 'renewal-failed' }
    $script:lastRenewStatus = $renewStatus
    if ($renewStatus -eq 'manual-login-required') {
        Write-AuthStatus 'renewal=manual-login-required delivery=not-attempted'
        return $false
    }

    $deliveryFailureReason = 'token-read'
    try {
        $credential = Get-Content -LiteralPath $tokenFile -Raw -Encoding UTF8 | ConvertFrom-Json
        $authorization = [string]$credential.Authorization
        if ([string]::IsNullOrWhiteSpace($authorization) -or $authorization -match '[\x00\r\n\t ]') {
            $deliveryFailureReason = 'token-invalid'
            throw 'SberDisk token file is not a single Authorization JWT'
        }

        $arguments = @(
            '-T', '-i', $sshKey, '-p', '29079',
            '-o', 'BatchMode=yes', '-o', 'IdentitiesOnly=yes',
            '-o', 'PasswordAuthentication=no', '-o', 'PreferredAuthentications=publickey',
            '-o', 'StrictHostKeyChecking=yes', '-o', 'HostKeyAlias=5.183.189.127',
            '-o', "UserKnownHostsFile=$knownHosts",
            '-o', 'GlobalKnownHostsFile=NUL', '-o', 'ConnectTimeout=10',
            'root@5.183.189.127'
        )
        $deliveryFailureReason = 'ssh-start'
        $psi = New-Object System.Diagnostics.ProcessStartInfo
        $psi.FileName = $ssh
        $psi.Arguments = (($arguments | ForEach-Object { Quote-WindowsArgument ([string]$_) }) -join ' ')
        $psi.UseShellExecute = $false
        $psi.CreateNoWindow = $true
        $psi.RedirectStandardInput = $true
        $psi.RedirectStandardOutput = $true
        $psi.RedirectStandardError = $true
        $process = New-Object System.Diagnostics.Process
        $process.StartInfo = $psi
        if (-not $process.Start()) { throw 'Could not start protected SSH token delivery' }
        $stdoutTask = $process.StandardOutput.ReadToEndAsync()
        $stderrTask = $process.StandardError.ReadToEndAsync()
        $payload = [Text.Encoding]::UTF8.GetBytes($authorization)
        $process.StandardInput.BaseStream.Write($payload, 0, $payload.Length)
        $process.StandardInput.Close()
        if (-not $process.WaitForExit(60000)) {
            $deliveryFailureReason = 'ssh-timeout'
            Stop-ProcessQuietly $process
            throw 'Protected SSH token delivery exceeded 60 seconds'
        }
        $null = $stdoutTask.Result
        $sshErrorOutput = $stderrTask.Result
        if ($process.ExitCode -ne 0) {
            $deliveryFailureReason = Get-DeliveryFailureReason $sshErrorOutput $process.ExitCode
            throw 'VPS rejected the token or SSH delivery failed; previous VPS token remains in place'
        }
    }
    catch {
        Stop-ProcessQuietly $process
        Write-AuthStatus "renewal=$renewStatus delivery=failed reason=$deliveryFailureReason"
        return $false
    }

    Write-AuthStatus "renewal=$renewStatus delivery=provider-verified"
    return ($renewExit -eq 0)
}

if ($RemoveScheduledTask) {
    Unregister-ScheduledTask -TaskName $taskName -Confirm:$false -ErrorAction SilentlyContinue
    Write-Output 'AUTH_TASK_REMOVED'
    exit 0
}

if ($InstallScheduledTask) {
    Assert-Ready
    $tools = Join-Path $privateRoot 'tools'
    New-Item -ItemType Directory -Force -Path $tools | Out-Null
    Set-PrivateAcl $privateRoot
    Set-PrivateAcl $tools
    $installedScript = Join-Path $tools 'renew-and-push-vps.ps1'
    Copy-Item -LiteralPath $PSCommandPath -Destination $installedScript -Force
    $identity = [Security.Principal.WindowsIdentity]::GetCurrent().Name
    $powershell = Join-Path $env:WINDIR 'System32\WindowsPowerShell\v1.0\powershell.exe'
    $taskAction = New-ScheduledTaskAction -Execute $powershell -Argument "-NoProfile -NonInteractive -WindowStyle Hidden -ExecutionPolicy Bypass -File `"$installedScript`" -RunLoop"
    $taskTrigger = New-ScheduledTaskTrigger -AtLogOn -User $identity
    # RestartOnFailure does not recover an action that Task Scheduler records
    # as externally terminated. A second hourly trigger is ignored while the
    # loop is healthy, and recovers a dead worker on the next hourly boundary.
    $recoveryTrigger = New-ScheduledTaskTrigger -Once -At (Get-Date).AddHours(1) -RepetitionInterval (New-TimeSpan -Hours 1) -RepetitionDuration (New-TimeSpan -Days 3650)
    $principal = New-ScheduledTaskPrincipal -UserId $identity -LogonType Interactive -RunLevel Limited
    $settings = New-ScheduledTaskSettingsSet -MultipleInstances IgnoreNew -StartWhenAvailable -ExecutionTimeLimit ([TimeSpan]::Zero) -RestartCount 3 -RestartInterval (New-TimeSpan -Minutes 2) -AllowStartIfOnBatteries -DontStopIfGoingOnBatteries
    Register-ScheduledTask -TaskName $taskName -Action $taskAction -Trigger @($taskTrigger, $recoveryTrigger) -Principal $principal -Settings $settings -Force | Out-Null
    Write-Output 'AUTH_TASK_INSTALLED: at interactive logon, hourly renewal/delivery, and hourly recovery trigger'
    exit 0
}

Assert-Ready
if ($RunLoop) {
    while ($true) {
        $null = Invoke-RenewAndPush
        if ($script:lastRenewStatus -eq 'manual-login-required') {
            Write-AuthStatus 'worker=stopped reason=manual-login-required'
            # This is an expected attended-action state, not a crash for the
            # short RestartOnFailure policy. The next hourly trigger lets a
            # later attended SSO refresh resume delivery without a task edit.
            exit 0
        }
        Start-Sleep -Seconds 3600
    }
}
$ok = Invoke-RenewAndPush
if (-not $ok) {
    if ($script:lastRenewStatus -eq 'manual-login-required') {
        Write-AuthStatus 'worker=stopped reason=manual-login-required'
        exit 0
    }
    exit 1
}
