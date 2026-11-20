# Real SberDisk API acceptance (GET-only). No token values, file IDs or names are printed.
# Requires an existing private Windows credential file and a pinned SDK CLI.
param(
    [Parameter(Mandatory=$true)]
    [ValidatePattern('^/_go_sberdisk_rwtest_[a-zA-Z0-9_-]+$')]
    [string]$Scope,
    [string]$Cli = (Join-Path $PSScriptRoot '..\dist\sberdisk-auth-v120-windows-amd64.exe'),
    [ValidatePattern('^[0-9a-fA-F]{64}$')]
    [string]$ExpectedCliSHA256 = 'cf66a37aee53c33a0881e85f50dc1d712f65fe0da211bf21d16dd2537ed5b469',
    [string]$TokenFile = (Join-Path $env:LOCALAPPDATA 'go-sberdisk\secrets\token.json')
)
Set-StrictMode -Version Latest
$ErrorActionPreference = 'Stop'
if (-not (Test-Path -LiteralPath $Cli -PathType Leaf)) { throw 'Pinned SDK CLI missing' }
if (-not (Test-Path -LiteralPath $TokenFile -PathType Leaf)) { throw 'Private token file unavailable' }
$cliDigest = (Get-FileHash -LiteralPath $Cli -Algorithm SHA256).Hash.ToLowerInvariant()
if ($cliDigest -ne $ExpectedCliSHA256.ToLowerInvariant()) { throw 'Pinned SDK CLI SHA-256 mismatch; refuse external API test' }

# The production SDK pins the API host and validates server TLS.
$profile = @(& $Cli doctor --token-file $TokenFile 2>&1)
$profileExit = $LASTEXITCODE
if ($profileExit -ne 0 -or -not (@($profile | Where-Object { [string]$_ -eq 'SberDisk API: HTTP 200 (authorized)' }).Count -eq 1)) {
    throw 'Real SberDisk profile GET authorization failed; details intentionally redacted'
}
Write-Output 'REAL_SBERDISK_PROFILE_GET_AUTHORIZED=PASS'

# Never log the returned item names or IDs; parse only the page metadata.
$pageLines = @(& $Cli list --token-file $TokenFile --parent $Scope --page 1 --count 1 2>&1)
$pageExit = $LASTEXITCODE
if ($pageExit -ne 0) { throw 'Real SberDisk scoped list GET failed; details intentionally redacted' }
$summary = @($pageLines | Where-Object { [string]$_ -match '^Page ([0-9]+)/([0-9]+); total ([0-9]+)$' })
if ($summary.Count -ne 1) { throw 'Real SberDisk scoped list metadata missing or malformed' }
Write-Output 'REAL_SBERDISK_SCOPED_LIST_GET=PASS'
Write-Output ('REAL_SBERDISK_SCOPED_LIST_SUMMARY=' + [string]$summary[0])
Write-Output ('REAL_SBERDISK_PINNED_CLI_SHA256=' + $cliDigest)
