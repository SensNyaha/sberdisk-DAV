# Run explicitly by the operator after selecting a local token file.
# No token bytes are copied to the host temp directory or exposed to ChatGPT.
param(
 [Parameter(Mandatory=$true)][string]$TokenFile,
 [Parameter(Mandatory=$true)][string]$SandboxRoot,
 [switch]$ApproveCloudWrites,
 [switch]$ResumeExistingSandbox,
 [string]$TestId='v43manual001'
)
$ErrorActionPreference='Stop'
if(!$ApproveCloudWrites){throw 'Explicit -ApproveCloudWrites is required'}
if($SandboxRoot -notmatch '^/_go_sberdisk_rwtest_v43[a-zA-Z0-9_]{12,64}$'){throw 'Sandbox root must be a fresh unique v43 sandbox name'}
if($TestId -notmatch '^v43[a-z0-9]{6,30}$'){throw 'TestId must be unique and have v43 prefix'}
$token=Get-Item -LiteralPath $TokenFile -ErrorAction Stop
if($token.PSIsContainer -or $token.Length -eq 0){throw 'Missing private token file'}
$container="sberdisk-$TestId"
$journal="sberdisk-$TestId-journal"
$cache="sberdisk-$TestId-cache"
if(@(docker ps -a --format '{{.Names}}') -contains $container){throw 'Refusing to reuse test container'}
$existing=@(docker volume ls --format '{{.Name}}')
if($existing -contains $journal -or $existing -contains $cache){throw 'Refusing to reuse test evidence volumes'}
$repo=(Resolve-Path (Join-Path $PSScriptRoot '..')).Path
$testScript=Join-Path $repo 'integrations\rclone\testdata\v43_live_rw_plugin_cycle.sh'
if(!(Test-Path -LiteralPath $testScript)){throw 'Missing local v43 test script'}
$stage=Join-Path $env:TEMP ("sberdisk-$TestId-build-only")
if(Test-Path -LiteralPath $stage){throw 'Refusing to reuse test staging folder'}
New-Item -ItemType Directory -Path $stage | Out-Null
$created=$false
try {
 # Build both the Go plugin and its host in the same Go environment;
 # changing Go or upstream rclone versions can break .so loading.
 & docker exec go-sberdisk-ubuntu sh -lc 'cd /project/integrations/rclone && mkdir -p /tmp/sberdisk-v43-live && GOPROXY=off GOSUMDB=off CGO_ENABLED=1 go build -buildmode=plugin -o /tmp/sberdisk-v43-live/librcloneplugin_backend_sberdisk_rw_test.so ./plugin-rwtest && GOPROXY=off GOSUMDB=off CGO_ENABLED=1 go build -o /tmp/sberdisk-v43-live/rclone ./cmd/rclone-host && GOPROXY=off GOSUMDB=off go build -o /tmp/sberdisk-v43-live/sberdisk-rwtest ./cmd/sberdisk-rwtest'
 if($LASTEXITCODE -ne 0){throw 'Cannot compile exact-version Go plugin and rclone host'}
 & docker volume create $journal | Out-Null
 if($LASTEXITCODE -ne 0){throw 'Cannot create journal volume'}
 & docker volume create $cache | Out-Null
 if($LASTEXITCODE -ne 0){throw 'Cannot create cache volume'}
 # Docker Desktop maps a read-only Windows bind to permissive Linux
 # file bits. Keep the Windows source read-only and create a temporary
 # chmod 0600 copy ONLY in container tmpfs (never overlayfs or host staging).
 $tokenMount="type=bind,source=$($token.FullName),target=/run/sberdisk-source/token.json,readonly"
 & docker create --name $container --network bridge --cpus 2 --memory 2g --memory-swap 2g --cap-drop ALL --security-opt no-new-privileges:true --tmpfs /run/sberdisk:rw,nosuid,nodev,noexec,size=1m,mode=0700 --mount "type=volume,src=$journal,dst=/rw-journal" --mount "type=volume,src=$cache,dst=/rw-cache" --mount $tokenMount --entrypoint /bin/sh go-sberdisk-ubuntu-test:24.04 -c 'sleep 3600' | Out-Null
 if($LASTEXITCODE -ne 0){throw 'Cannot create isolated live test container'}
 $created=$true
 & docker start $container | Out-Null
 if($LASTEXITCODE -ne 0){throw 'Cannot start isolated live test container'}
 & docker exec $container sh -lc 'set -eu; umask 077; mkdir -p /opt/sberdisk-v43; chmod 0700 /rw-journal /rw-cache; test -s /run/sberdisk-source/token.json; cp /run/sberdisk-source/token.json /run/sberdisk/token.json; chmod 0600 /run/sberdisk/token.json; stat -c %a /run/sberdisk/token.json | grep -qx 600; test -s /run/sberdisk/token.json; echo V43_TMPFS_TOKEN_0600_PASS'
 if($LASTEXITCODE -ne 0){throw 'Cannot create 0600 token in isolated tmpfs; no cloud mutations attempted'}
 foreach($file in @('rclone','sberdisk-rwtest','librcloneplugin_backend_sberdisk_rw_test.so')){
   $local=Join-Path $stage $file
   & docker cp "go-sberdisk-ubuntu:/tmp/sberdisk-v43-live/$file" $local
   if($LASTEXITCODE -ne 0){throw 'Cannot stage public compiled binary'}
   & docker cp $local "$($container):/opt/sberdisk-v43/$file"
   if($LASTEXITCODE -ne 0){throw 'Cannot install public compiled binary'}
 }
 $conf=Join-Path $stage 'rclone.conf'
 $lines=@('[rwlab]','type = sberdisk_rw_test','token_file = /run/sberdisk/token.json',"sandbox_root = $SandboxRoot",'journal_dir = /rw-journal','vfs_cache_dir = /rw-cache','insecure_skip_verify = false')
 [System.IO.File]::WriteAllText($conf,($lines -join [Environment]::NewLine),[Text.UTF8Encoding]::new($false))
 & docker cp $conf "$($container):/tmp/v43-rclone.conf"
 if($LASTEXITCODE -ne 0){throw 'Cannot install public sandbox configuration'}
 & docker cp $testScript "$($container):/opt/sberdisk-v43/v43_live_rw_plugin_cycle.sh"
 if($LASTEXITCODE -ne 0){throw 'Cannot install test script'}
 & docker exec $container sh -lc 'chmod 0600 /tmp/v43-rclone.conf; chmod 0755 /opt/sberdisk-v43/rclone /opt/sberdisk-v43/sberdisk-rwtest; test -s /run/sberdisk/token.json'
 if($LASTEXITCODE -ne 0){throw 'Read-only mounted token unavailable'}
 $resumeValue=if($ResumeExistingSandbox){'YES'}else{'NO'}
 & docker exec -e SBERDISK_V43_APPROVE_CLOUD_WRITES=YES -e "SBERDISK_V43_SANDBOX_ROOT=$SandboxRoot" -e "SBERDISK_V43_RESUME_EXISTING_SANDBOX=$resumeValue" $container sh /opt/sberdisk-v43/v43_live_rw_plugin_cycle.sh
 if($LASTEXITCODE -ne 0){throw 'LIVE RW TEST FAILED: cloud artifacts and evidence journal must be reviewed before retry'}
 Write-Output 'V43_MANUAL_ISOLATED_LIVE_PROVIDER_PLUGIN_RW_PASS'
} finally {
 if($created){ & docker rm -f $container | Out-Null }
 Remove-Item -LiteralPath $stage -Recurse -Force -ErrorAction SilentlyContinue
 Write-Output "Preserved evidence volumes: $journal and $cache"
}
