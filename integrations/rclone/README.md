# Native rclone backend — read-only release candidate

Current experimental update checkpoint (2026-11-16): the separate
`sberdisk_rw_test` plugin supports client-managed non-atomic replacement
only with `replace_with_backup=true`. It retains a visible previous-file
backup and never automatically prunes it. Actual CLI copyto and fresh RO
readback of both versions passed; live FUSE Update is not yet accepted.
See [v124 configuration/results](../../docs/RW_V124_RCLONE_UPDATE.md).
The ordinary `sberdisk` backend below remains read-only; historical claims
about unknown mutation contracts do not describe the current sandbox SDK.

The backend implements `fs.Fs` / `fs.Object` and is **read-only** while
the undocumented mutation API remains unverified. A native dynamic Go
plugin was successfully tested against a real SberDisk FUSE mount
(including random reads). This is not yet a complete production v1.

## Build (Linux/amd64)

Pin rclone **v1.75.2** and **Go 1.26.11**. Prefer the verified native
plugin plus a matching rclone host compiled with exactly the same
compiler and Go dependency graph. Avoid loading the `.so` into an
independently built or differently versioned rclone executable.

```bash
cd integrations/rclone
CGO_ENABLED=0 go build -mod=readonly -trimpath -o ../../bin/rclone-sberdisk ./cmd/rclone-sberdisk
../../bin/rclone-sberdisk version
```

Optional .so only on Linux/macOS, with **identical Go toolchain, rclone
version and module build graph** as the host:

```bash
cd integrations/rclone
CGO_ENABLED=1 go build -buildmode=plugin -o librcloneplugin_backend_sberdisk.so ./plugin
export RCLONE_PLUGIN_PATH="$PWD"
```

A Go plugin built with the above command is **not** universally loadable by an
off-the-shelf rclone binary. The supported dynamic-plugin test uses
`cmd/rclone-host` without embedding SberDisk and the separate
`librcloneplugin_backend_sberdisk.so`. Never overwrite the loaded .so
while rclone is running; use immutable versioned deployment directories.

## Build (Windows/amd64)

Use the same pinned Go and rclone versions. The Windows executable
embeds the read-only SberDisk backend.

```powershell
Set-Location integrations/rclone
$env:CGO_ENABLED = '0'
go build -mod=readonly -trimpath -o ../../bin/rclone-sberdisk.exe ./cmd/rclone-sberdisk
../../bin/rclone-sberdisk.exe config providers
```

The native Windows verification covers provider registration, local
listing and copying, and simulated SberDisk reads. The Linux VPS uses
the matching host and plugin for its FUSE mount.

## Config

The file specified in `token_file` is the private JSON credential store,
not the JWT itself. It is reread for every operation; a remote-pull or local
AuthManager can replace it atomically without remounting.

```ini
[sber]
type = sberdisk
token_file = /home/sberdisk/.config/go-sberdisk/token.json
```

```bash
chmod 600 /home/sberdisk/.config/go-sberdisk/token.json
bin/rclone-sberdisk --config /home/sberdisk/.config/rclone/rclone.conf lsf sber: -R
bin/rclone-sberdisk --config /home/sberdisk/.config/rclone/rclone.conf copy sber: /tmp/sberdisk-copy --progress
mkdir -p /mnt/sberdisk
bin/rclone-sberdisk --config /home/sberdisk/.config/rclone/rclone.conf mount sber: /mnt/sberdisk --read-only --vfs-cache-mode=off
```

Mount requires a Linux FUSE3 installation and permissions. Run the process as
a dedicated unprivileged user. Do **not** mount it as root or with a
write-enabled filesystem option. A read-only rclone mount does not support
`copy local -> sber:`; writes return `ErrReadOnly`.

## Coverage and limits

`List` pages through `GET /files`; `NewObject` finds a file by
listing its parent. `Open` uses the per-file `downloadUrl` from
the listing and streams from the exact allowlisted host
`https://download.sberdisk.ru` with the SberDisk Authorization cookie.
Nonzero ranges require actual HTTP 206 with a matching Content-Range.
The older unqualified `GET /download/file/{id}` returned HTTP 422
in a real test and is only a fallback when `downloadUrl` is absent.

Unit tests cover signed URL host restrictions, cookie isolation,
redirect rejection, streaming, pagination and ranges. Live tests on
2026-10-30 confirmed read-only FUSE listing and random reads. See
`docs/LIVE_ACCEPTANCE.md`.

No write calls (upload, rename, delete, move) are made in this candidate.

## Ubuntu 24.04 dynamic-plugin + FUSE integration check (2026-10-30)

This is now a verified **dynamically loaded** rclone backend, not just an
out-of-tree backend compiled into a custom binary. A standalone CLI or an
OpenList plugin was **not** used for these tests.

The Ubuntu 24.04.5 test container builds two artifacts with Go 1.26.10,
rclone v1.75.2 and the Ubuntu GCC/glibc toolchain:

- `cmd/rclone-host`: rclone host deliberately does not import the SberDisk backend.
- `plugin`: `librcloneplugin_backend_sberdisk.so` registers the backend at load time.

Without `RCLONE_PLUGIN_PATH`, rclone does **not** list the `sberdisk` provider.
With it, `sberdisk` is listed and no Go plugin loading errors occur.

Observed via an isolated local HTTPS mock SberDisk API (NOT the real cloud):

- `rclone lsf sber: -R` lists a root file and nested directory/file.
- `rclone copy sber: /tmp/sberdisk-copied` copies both with exact content.
- `rclone mount sber: /mnt/sberdisk --read-only --daemon` succeeds.
- `findmnt` reports `fuse.rclone` with read-only mount options.
- Reading `/mnt/sberdisk/hello.txt` and the nested file succeeds.
- Creating a file via FUSE fails with `Read-only file system`.

See `deploy/docker/ubuntu-rclone-test/README.md` for Docker image,
separate plugin build, mock DNS/TLS, FUSE launch and verification commands.
No production API calls or real credentials were used. A live cloud mount
cannot be claimed until a user-authorized fresh JWT is available.

The Ubuntu-matched binaries are preserved at
`dist/rclone-ubuntu24.04/rclone-host-linux-amd64` and
`dist/rclone-ubuntu24.04/librcloneplugin_backend_sberdisk.so`.
They must remain paired with the exact Go and rclone build graph.

## CI kernel FUSE integration

The Ubuntu CI workflow runs
[`scripts/ci_rclone_plugin_fuse.sh`](../../scripts/ci_rclone_plugin_fuse.sh)
with a local TLS mock and a required `/dev/fuse`. It verifies that the host
does not embed the backend, loads the separately built plugin, runs recursive
listing and copy, mounts the mock read-only through kernel FUSE, compares both
files byte-for-byte, and checks that a write fails specifically with Linux
`EROFS`. The script pins
`apigw.sberdisk.ru` to loopback, refuses conflicting host overrides, and
disables proxy environment variables before using a dummy fixture credential.
It never contacts SberDisk or uses user credentials. A missing FUSE device is
a hard CI failure, not a skipped integration.

## TLS certificate validation (per remote)

To bypass certificate verification only for the SberDisk backend:

```ini
[sber]
type = sberdisk
token_file = /run/sberdisk/token.json
insecure_skip_verify = true
```

The default is `false`. This option does not change the operating
system's trusted CA store or other rclone remotes. Encryption remains
enabled, but server identity is not authenticated. Use only with
awareness of interception risk. The SDK exposes the corresponding
`ClientOptions.InsecureSkipVerify` setting.

Verified on Ubuntu 24.04 with a standalone .so loaded dynamically
by the rclone host: live `lsf` and FUSE read-only mount were successful.
