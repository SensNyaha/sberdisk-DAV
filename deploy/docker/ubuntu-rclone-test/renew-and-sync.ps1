# Windows scheduled-task entry point AFTER attended browser bootstrap.
# The task should be registered by the user under their OWN Windows account.
# No access tokens, passwords or cookies are included in this file.
param(
    [switch]$InsecureSkipVerify,
    [switch]$ForceRenew,
    [switch]$CheckOnly
)
$ErrorActionPreference = 'Stop'
$folder = $PSScriptRoot

# IMPORTANT: PowerShell array splatting of strings such as @('-Renew')
# does NOT bind named switch parameters in another .ps1 script.
# Always use hashtable splatting to pass named switch values.
$authParameters = @{
    Renew              = $true
    Force              = [bool]$ForceRenew
    InsecureSkipVerify = [bool]$InsecureSkipVerify
    CheckOnly          = [bool]$CheckOnly
}
& (Join-Path $folder 'browser-auth-windows.ps1') @authParameters

if ($CheckOnly) {
    & (Join-Path $folder 'sync-browser-token.ps1') -CheckOnly
    Write-Host 'Dry run passed. No browser launch, JWT read, or token transfer.'
    return
}

# The nested auth script throws if its native helper exits nonzero.
& (Join-Path $folder 'sync-browser-token.ps1')
& (Join-Path $folder 'mount-live.ps1')
Write-Host 'Browser renewal/sync and read-only FUSE check completed.'
