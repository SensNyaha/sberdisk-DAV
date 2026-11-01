# Regression: Docker Desktop Windows bind permissions must not prevent
# consuming an SDK-required 0600 token. Synthetic content; no cloud network.
$ErrorActionPreference='Stop'
$src=Join-Path $env:TEMP ('sberdisk-v44-offline-token-'+[guid]::NewGuid().ToString('N')+'.json')
try {
  [System.IO.File]::WriteAllText($src,'{"Authorization":"offline-synthetic-only"}',[Text.UTF8Encoding]::new($false))
  $binding="type=bind,source=$src,target=/run/sberdisk-source/token.json,readonly"
  & docker run --rm --network none --read-only --cap-drop ALL --security-opt no-new-privileges:true --tmpfs /run/sberdisk:rw,nosuid,nodev,noexec,size=1m,mode=0700 --mount $binding --entrypoint /bin/sh go-sberdisk-ubuntu-test:24.04 -lc 'set -eu; umask 077; test -s /run/sberdisk-source/token.json; cp /run/sberdisk-source/token.json /run/sberdisk/token.json; chmod 0600 /run/sberdisk/token.json; stat -c %a /run/sberdisk/token.json | grep -qx 600; test -s /run/sberdisk/token.json; grep -q /run/sberdisk /proc/mounts; echo V44_WINDOWS_BIND_TO_TMPFS_0600_TOKEN_OFFLINE_PASS'
  if($LASTEXITCODE -ne 0){throw 'Isolated Windows bind/token tmpfs test failed'}
} finally {
  Remove-Item -LiteralPath $src -Force -ErrorAction SilentlyContinue
}
