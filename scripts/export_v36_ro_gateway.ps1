# Offline export of the built, verified READ-ONLY WebDAV image.
# Does NOT contact SberDisk, start production, push to a registry,
# or transfer anything to the VPS. Never overwrite prior artifacts.
param(
 [string]$Repo='',
 [string]$Image='sberdisk-ro-webdav:v35-config-verified',
 [string]$ArchiveName='sberdisk-ro-webdav-v36-linux-amd64.tar'
)
$ErrorActionPreference='Stop'
if(!$Repo){$Repo=Join-Path $PSScriptRoot '..'}
if($Image -notmatch '^sberdisk-ro-webdav:[a-z0-9-]+$'){throw 'Unapproved image identifier'}
if($ArchiveName -notmatch '^sberdisk-ro-webdav-v36-[a-z0-9-]+\.tar$'){throw 'Invalid export filename'}
$dist=Join-Path $Repo 'dist'
$archive=Join-Path $dist $ArchiveName
$manifest=$archive+'.manifest.json'
$checksumFile=$archive+'.sha256'
if(Test-Path -LiteralPath $archive){throw 'Refusing to overwrite existing Docker image archive'}
if(Test-Path -LiteralPath $manifest){throw 'Refusing to overwrite existing release manifest'}
if(Test-Path -LiteralPath $checksumFile){throw 'Refusing to overwrite existing checksum sidecar'}
$images=@(docker image inspect $Image | ConvertFrom-Json)
if($LASTEXITCODE -ne 0 -or $images.Count -ne 1){throw 'Image not found'}
$img=$images[0]
if($img.Os -ne 'linux' -or $img.Architecture -ne 'amd64' -or $img.Config.User -ne '65532:65532'){
 throw 'Unapproved platform or rootless identity'
}
# Validate actual final image contains the three dedicated RO-only
# executables. This runs with no network/capabilities/host files.
$verify='test -x /usr/local/bin/sberdisk-ro-webdav && test -x /usr/local/bin/sberdisk-rocheck && test -x /usr/local/bin/sberdisk-roconfig-check && test -f /etc/ssl/certs/ca-certificates.crt && test ! -e /run/secrets/sberdisk-token.json && test ! -e /run/secrets/htpasswd'
& docker run --rm --network none --read-only --user 65532:65532 --cap-drop ALL --security-opt no-new-privileges:true --entrypoint /bin/sh $Image -c $verify
if($LASTEXITCODE -ne 0){throw 'Image failed offline immutable rootless preflight'}
if(!(Test-Path -LiteralPath $dist)){New-Item -ItemType Directory -Path $dist | Out-Null}
& docker save -o $archive $Image
if($LASTEXITCODE -ne 0){throw 'Docker image save failed'}
$size=(Get-Item -LiteralPath $archive).Length
if($size -lt 1000000){throw 'Invalid or truncated Docker image archive'}
$checksum=(Get-FileHash -LiteralPath $archive -Algorithm SHA256).Hash
$commit=(git -C $Repo rev-parse HEAD).Trim()
if($LASTEXITCODE -ne 0 -or $commit -notmatch '^[0-9a-f]{40}$'){throw 'Cannot resolve source revision'}
$sourceClean=@(git -C $Repo status --porcelain=v1)
if($LASTEXITCODE -ne 0 -or $sourceClean.Count -ne 0){throw 'Source tree must be clean before release archive'}
$metadata=[ordered]@{
 schema='sberdisk-ro-image-export-v36'
 sourceGitRevisionAtExport=$commit
 imageBuildRevision='not-independently-attested'
 imageTag=$Image
 imageId=$img.Id
 imagePlatform='linux/amd64'
 runtimeUser='65532:65532'
 archiveName=$ArchiveName
 archiveBytes=$size
 sha256=$checksum
 noRuntimeCredentialsIncluded=$true
 wasCloudAccessed=$false
 wasVPSModified=$false
}
$metadata | ConvertTo-Json -Depth 4 | Set-Content -LiteralPath $manifest -Encoding UTF8
"$checksum  $ArchiveName" | Set-Content -LiteralPath $checksumFile -Encoding ASCII
Write-Output 'V36_ROOTLESS_RO_IMAGE_AIRGAP_TRANSFER_ARCHIVE_PASS'
Write-Output "IMAGE_SHA256=$checksum"
Write-Output "ARCHIVE_BYTES=$size"
Write-Output "MANIFEST_PATH=$manifest"
