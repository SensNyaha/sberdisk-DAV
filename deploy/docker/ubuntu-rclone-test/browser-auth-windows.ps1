# Trusted-Windows-PC browser authentication for the native rclone Go plugin.
# Uses a DEDICATED Chrome profile and locally stored scoped SberDisk JWT.
param(
    [switch]$Renew,
    [switch]$Force,
    [switch]$InsecureSkipVerify,
    [switch]$CheckOnly
)
$ErrorActionPreference = 'Stop'
$project=(Resolve-Path (Join-Path $PSScriptRoot '..\..\..')).Path
$helper=Join-Path $project 'dist\sberdisk-auth-windows-amd64.exe'
$browser='C:\Program Files\Google\Chrome\Application\chrome.exe'
if(!(Test-Path -LiteralPath $browser)){
    $browser='C:\Program Files (x86)\Microsoft\Edge\Application\msedge.exe'
}
if(!(Test-Path -LiteralPath $browser)){throw 'Chrome or Edge executable not found'}
if(!(Test-Path -LiteralPath $helper)){throw 'Build dist/sberdisk-auth-windows-amd64.exe first'}
$private=Join-Path $env:LOCALAPPDATA 'go-sberdisk'
$profile=Join-Path $private 'dedicated-chrome-profile'
$token=Join-Path $private 'secrets\token.json'
New-Item -ItemType Directory -Force -Path $private,$profile,(Split-Path -Parent $token)|Out-Null
# Apply private directory ACLs before Chrome stores any SSO state.
$identity=[Security.Principal.WindowsIdentity]::GetCurrent()
$sid='*'+$identity.User.Value
foreach($path in @($private,$profile,(Split-Path -Parent $token))){
    & icacls.exe $path /inheritance:r /grant:r "${sid}:(OI)(CI)F" | Out-Null
    if($LASTEXITCODE -ne 0){throw "Cannot set restricted ACL on private directory"}
}
if($CheckOnly){
    Write-Host 'Dedicated Chrome profile and token store directories ready, permissions restricted.'
    return
}
$command=if($Renew){'browser-renew'}else{'browser-login'}
$arguments=@('auth',$command,'--browser-path',$browser,'--profile-dir',$profile,
    '--token-file',$token)
if($Force){$arguments+='--force'}
if($InsecureSkipVerify){$arguments+='--insecure-skip-verify'}
& $helper @arguments
if($LASTEXITCODE -ne 0){throw "Browser authentication failed: action_required or browser/API error"}
if(Test-Path -LiteralPath $token){
    & icacls.exe $token /inheritance:r /grant:r "${sid}:F" | Out-Null
    if($LASTEXITCODE -ne 0){throw 'Token file ACL restriction failed'}
}
Write-Host 'Scoped SberDisk JWT is ready for remote agent or native rclone plugin.'
