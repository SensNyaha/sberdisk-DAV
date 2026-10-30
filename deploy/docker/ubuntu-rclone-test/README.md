# Ubuntu 24.04 — native rclone .so plugin / FUSE test

This is **not a standalone SberDisk application test**.
The host binary is rclone v1.75.2 built WITHOUT embedding the SberDisk
backend. The backend is loaded from a separate
`librcloneplugin_backend_sberdisk.so` with `RCLONE_PLUGIN_PATH`.

## Already running on the authorized Docker Desktop machine

- Container name: `go-sberdisk-ubuntu`
- Image: `go-sberdisk-ubuntu-test:24.04` (derived from local `ubuntu:24.04`)
- Ubuntu 24.04.5 LTS, Go 1.26.10, GCC 13.3, FUSE3
- rclone host binary: `/opt/rclone/rclone`
- separate plugin: `/opt/rclone/plugins/librcloneplugin_backend_sberdisk.so`
- mounted read-only: `/mnt/sberdisk` (`fuse.rclone`)

Inspect the mounted test disk from Windows PowerShell:

```powershell
docker exec go-sberdisk-ubuntu findmnt -T /mnt/sberdisk
docker exec go-sberdisk-ubuntu ls -la /mnt/sberdisk
docker exec go-sberdisk-ubuntu cat /mnt/sberdisk/hello.txt
docker exec go-sberdisk-ubuntu cat /mnt/sberdisk/demo/nested.txt
```

## Important: this is NOT the user's real cloud

The container intentionally has the host alias
`apigw.sberdisk.ru -> 127.0.0.1` and runs a **local mock HTTP API** at
`127.0.0.1:443`. It presents an ephemeral, private test CA.
The trusted CA is supplied to rclone using `SSL_CERT_FILE`.
The JWT is a hardcoded fake fixture token; no real Sber ID or SberDisk
credentials were used. **Never put a real JWT in this mock container**.

Fixture server: `integrations/rclone/testdata/mockapi/main.go`.
Integration driver: `integrations/rclone/testdata/mockapi/probe.sh`.
The current mock certificate is short-lived (one hour after process
startup). Restart the fixture and test mount if testing much later.

The test exercises **real rclone commands and a real FUSE mount** with the
dynamically loaded SDK backend. `rclone lsf`, `rclone copy` and reads
from `/mnt/sberdisk` succeeded. Attempting to create a file through the
mounted filesystem returned `Read-only file system`.

## Reproduce the container

Create the image (using Ubuntu 24.04 and a Go 1.26 build-stage):

```powershell
docker build -f deploy/docker/ubuntu-rclone-test/Dockerfile -t go-sberdisk-ubuntu-test:24.04 .
```

Launch the isolated mock test only:

```powershell
$project = (Get-Location).Path
docker volume create go-sberdisk-gomod
docker volume create go-sberdisk-gocache
docker run -d --name go-sberdisk-ubuntu --hostname ubuntu-rclone `
  --device=/dev/fuse --cap-add SYS_ADMIN --security-opt apparmor=unconfined `
  --add-host apigw.sberdisk.ru:127.0.0.1 `
  -v "${project}:/project" `
  -v go-sberdisk-gomod:/go/pkg/mod `
  -v go-sberdisk-gocache:/root/.cache/go-build `
  -e CGO_ENABLED=1 go-sberdisk-ubuntu-test:24.04 sleep infinity
```

Build rclone host and plugin INSIDE Ubuntu (same Go compiler/module graph):

```powershell
docker exec go-sberdisk-ubuntu sh -c "cd /project/integrations/rclone && mkdir -p /opt/rclone/plugins && go build -mod=readonly -o /opt/rclone/rclone ./cmd/rclone-host && go build -mod=readonly -buildmode=plugin -o /opt/rclone/plugins/librcloneplugin_backend_sberdisk.so ./plugin && go build -mod=readonly -o /opt/rclone/mockapi ./testdata/mockapi"
docker exec -d go-sberdisk-ubuntu /opt/rclone/mockapi
docker exec go-sberdisk-ubuntu bash /project/integrations/rclone/testdata/mockapi/probe.sh
```

Mount the fixture remote from the module:

```powershell
docker exec -e RCLONE_PLUGIN_PATH=/opt/rclone/plugins -e RCLONE_CONFIG=/tmp/sberdisk-mock/rclone.conf -e SSL_CERT_FILE=/tmp/sberdisk-mock/ca.pem go-sberdisk-ubuntu /opt/rclone/rclone mount sber: /mnt/sberdisk --read-only --daemon --vfs-cache-mode off
```

## Real SberDisk prerequisite

A **separate clean Ubuntu container without `--add-host` mock DNS**
is required for production. It must use the real public API certificate
chain, a freshly authenticated SberDisk JWT stored in a 0600 token file,
and a private rclone.conf referencing that file (not embedding the token).
The user's environment did not expose a token file at the checked
conventional locations; real cloud access and live mount are **NOT tested**.

If testing on a VPS or bare-metal Ubuntu, run FUSE as a dedicated user
with the minimum permissions for the machine. `/mnt/sberdisk` is inside
the Docker container, not a Windows-mounted drive. Write operations
remain disabled until the proprietary API request formats are verified.

## Clean real-SberDisk Ubuntu container (separate from mock)

The following **prepared but not authenticated** container is running:

- Container: `go-sberdisk-live`
- Image: `go-sberdisk-ubuntu-test:24.04`
- Actual DNS: `apigw.sberdisk.ru` resolves to a public IP (no mock host override)
- rclone host: `/opt/rclone/rclone-host-linux-amd64`
- dynamically loaded backend: `/opt/rclone/librcloneplugin_backend_sberdisk.so`
- config: `/run/sberdisk/rclone.conf` in container tmpfs, mode 0600
- expected token: `/run/sberdisk/token.json` in container tmpfs, mode 0600
- future mount: `/mnt/sberdisk` (read-only)

The plugin registration and Windows PowerShell `-CheckOnly` script passed.
Real API authorization and live mount have **not** been performed because
credential transfer was not completed.

### Secure local operator step (Windows PowerShell)

From the project root:

```powershell
.\deploy\docker\ubuntu-rclone-test\connect-live.ps1 -CheckOnly
.\deploy\docker\ubuntu-rclone-test\connect-live.ps1
```

The second command prompts for the fresh SberDisk **Authorization JWT** using
a masked SecureString prompt. The secret is piped through Docker stdin and
written directly to the container's tmpfs, without a file on the Windows
filesystem or credentials in the command line. The script checks that the
separate Go .so module is loaded, runs `rclone lsf` against the real API,
and only if successful starts `rclone mount --read-only`.

Never paste a JWT into a shell command, save it in Git or expose Sber ID
SSO cookies. Tokens shared in chats should be treated as exposed and rotated
when feasible. This is intentionally a separate clean container: do not add
the real JWT to the mocked `go-sberdisk-ubuntu` environment.

## Safe next releases (no loaded plugin overwrite)

After a new Go plugin is built with the same Go/rclone graph as its host,
stop the active mount first:

```powershell
docker exec go-sberdisk-live fusermount3 -u /mnt/sberdisk
.\deploy\docker\ubuntu-rclone-test\update-plugin.ps1 -Release next1 -PluginBinary '.\dist\rclone-ubuntu24.04\new-plugin.so'
.\deploy\docker\ubuntu-rclone-test\mount-live.ps1
```

The updater refuses to run while mounted and creates a fresh immutable
version directory. The `current` symlink switches after registration
checks. The remounter reuses the protected existing JWT and requires no
new copy of secrets. The live read test script can be run using:

```powershell
docker cp .\integrations\rclone\testdata\live-read-smoke.sh go-sberdisk-live:/tmp/live-read-smoke.sh
docker exec go-sberdisk-live bash /tmp/live-read-smoke.sh
```

The test discards file bytes and reports only PASS/FAIL. Stop/remount
only if maintenance interruption is acceptable; do not deploy a plugin
while its binary is loaded by a running mount.
