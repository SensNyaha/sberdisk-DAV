# Build, install and operate — read-only candidate

## Build with Docker Desktop

From the repo on a Windows machine with Docker Desktop:

```powershell
$root = (Get-Location).Path
docker run --rm -v "${root}:/src" -w /src golang:1.25 sh -c 'go test ./... && go vet ./... && go build -o /src/sberdisk-linux-amd64 ./cmd/sberdisk'
```

The root SDK uses the Go standard library, requiring Go >=1.23.
Use `golang:1.26` for `integrations/rclone`; rclone v1.75.2 requires Go 1.26.

## Manual login Windows and Linux

Log in through the normal Sber ID website in an ordinary browser and export
only the resulting SberDisk JWT via an operator-approved method. Do not save
SSO cookies or OAuth codes. Do not paste the token into shell arguments,
chat or logs. Linux:

```bash
umask 077
read -r -s -p 'New SberDisk JWT: ' JWT; echo
printf '%s\n' "$JWT" | ./sberdisk token import --file "$HOME/.config/go-sberdisk/token.json"
unset JWT
./sberdisk token inspect --file "$HOME/.config/go-sberdisk/token.json"
./sberdisk doctor --token-file "$HOME/.config/go-sberdisk/token.json"
```

Windows PowerShell: protect secrets directory with your account's NTFS ACL,
and pipe a locally entered JWT to `sberdisk.exe token import`; avoid
command-line arguments containing tokens. The CLI does not support Windows
DPAPI yet. Network shells, shell history and other processes can expose
unprotected environment variables.

## VPS with no graphical desktop

Recommended: use a remote agent on a trusted PC and private overlay network;
see `docs/REMOTE_AUTH.md`. Bootstrap the JWT manually on the trusted PC,
not by storing an Sber ID SSO browser profile on the VPS.

An unimplemented local SSO prototype must **not** be run as root or by turning
off the Chromium sandbox. The local `chromedp` bootstrap/refresh has not
been implemented or tested. If later added, use temporary VNC bound only to
localhost and reachable via an SSH tunnel, with explicit MFA handling.

## Diagnostics

- `doctor` checks `GET /profile` and authorization (server is authoritative).
- HTTP 401: token rejected/expired/revoked; use trusted PC sign-in, remote-pull
  or manual replacement. Parsing expiry is just a scheduling hint.
- HTTP 403: insufficient access; never auto-retry as a different identity.
- HTTP 404: missing entry.
- HTTP 409: conflict on future mutation requests (not implemented).
- HTTP 429/5xx: GET requests use bounded backoff with cancellation.
- HTTP 302 on download: cross-host redirects deliberately blocked.
- HTTP Range not honored: offset request fails closed.
- FUSE mount issues: check `/dev/fuse`, FUSE3 packages, permissions, systemd
  journal and exact custom-rclone build.
- If private VPN or mTLS fails, keep the existing still-valid JWT and restore
  connectivity/CA/certificates. Never bypass TLS verification.
