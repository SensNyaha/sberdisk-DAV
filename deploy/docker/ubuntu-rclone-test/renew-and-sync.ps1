# Windows scheduled-task entry point AFTER attended browser bootstrap.
# The task should be registered by the user under their OWN Windows account.
# No access tokens, passwords or cookies are included in this file.
param([switch]$InsecureSkipVerify, [switch]$ForceRenew)
$ErrorActionPreference = 'Stop'
$folder=$PSScriptRoot
$authArgs=@('-Renew')
if($ForceRenew){$authArgs += '-Force'}
if($InsecureSkipVerify){$authArgs += '-InsecureSkipVerify'}
& (Join-Path $folder 'browser-auth-windows.ps1') @authArgs
if(!$?){throw 'Browser-based JWT renewal failed'}
& (Join-Path $folder 'sync-browser-token.ps1')
if(!$?){throw 'Token synchronization to clean rclone container failed'}
& (Join-Path $folder 'mount-live.ps1')
if(!$?){throw 'Read-only rclone mount recovery failed'}
Write-Host 'Browser renewal/sync and read-only FUSE check completed.'
