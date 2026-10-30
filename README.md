# go-sberdisk — unofficial Go SDK and rclone read-only candidate

> Status: **pre-v1**; not a complete or verified release. It extends the
> supplied starter. The undocumented SberDisk API may change without notice.

## What's implemented

- `pkg/sberdisk`: observed `GET /profile`, `GET /files`, `GET /quote`;
  paginated `ListAll`, `Find`, streaming `GET /download/file/{id}`,
  guarded HTTP Range (only if HTTP 206 and matching Content-Range),
  typed API errors and bounded GET 429/5xx retry with context cancellation.
- `internal/auth`: secure-at-rest Unix 0600 file source, atomic replacement,
  JWT expiry scheduling (unverified claims), AuthManager with 5-day threshold,
  single-flight protection and `action_required` on failed login.
- CLI manual token import / inspect, doctor, list, remote HTTPS pull and an
  mTLS auth-agent that sends **only the SberDisk Authorization JWT**.
- `integrations/rclone`: native `fs.Fs` / `fs.Object` Go backend implementing
  directory listing, file metadata and stream download. Write operations
  deliberately **reject** requests until API contracts are validated.
- Test fixtures use fake credentials; no production tokens are included.

## Build

Core (Go >=1.23):

```bash
go test -race ./...
go vet ./...
go build -o bin/sberdisk ./cmd/sberdisk
```

Custom rclone (rclone v1.75.2 / Go 1.26):

```bash
cd integrations/rclone
go mod tidy
CGO_ENABLED=0 go build -o ../../bin/rclone-sberdisk ./cmd/rclone-sberdisk
```

When unpacking the Windows-produced release ZIP on Linux, run
`chmod +x bin/sberdisk-linux-amd64 bin/rclone-sberdisk-linux-amd64`
before executing the programs.

The custom binary includes the local and SberDisk backends and the
`config`, `lsf`, `copy`, `mount` and `version` commands.

Docker Desktop can build Linux/amd64 binaries without installing Go on the
Windows host. See [Build and operate](docs/BUILD_AND_OPERATE.md).

## Manual bootstrap (Linux)

Use a *fresh* SberDisk JWT obtained from an ordinary Sber ID login.
Never paste tokens into command-line arguments, Git, documents or logs.

```bash
umask 077
read -r -s -p 'JWT: ' JWT; echo
printf '%s\n' "$JWT" | bin/sberdisk token import --file "$HOME/.config/go-sberdisk/token.json"
unset JWT
bin/sberdisk doctor --token-file "$HOME/.config/go-sberdisk/token.json"
bin/sberdisk list --token-file "$HOME/.config/go-sberdisk/token.json" --parent /
```

## rclone on a Linux VPS

Configure `~/.config/rclone/rclone.conf` with *no* inline credentials:

```ini
[sber]
type = sberdisk
token_file = /home/sberdisk/.config/go-sberdisk/token.json
```

```bash
bin/rclone-sberdisk lsf sber:
bin/rclone-sberdisk copy sber: /tmp/sberdisk-download/
mkdir -p /mnt/sberdisk
bin/rclone-sberdisk mount sber: /mnt/sberdisk --read-only
```

The mount may require FUSE3 and `fusermount3`; run as a dedicated
unprivileged account. Files must not be written or deleted through this
candidate.

## Secure auth over NAT

The recommended model is a trusted PC holding its own Sber ID browser SSO
profile (not transferred to the VPS), private Tailscale/WireGuard connectivity,
and mTLS. The PC's auth-agent serves the **SberDisk JWT only**; the VPS calls
`sberdisk auth remote-pull` over HTTPS. The resulting JWT file is atomically
replaced and rclone rereads it on the next operation without remounting.

**Crucial:** the agent does not yet automate Sber ID login or renewal of the
JWT on the trusted PC. A fresh JWT must be imported there following an
interactive Sber ID login when required. Local chromedp authentication has
not been implemented. Do not disable bank MFA/CAPTCHA, TLS validation or
Chromium sandbox.

See [Remote authentication](docs/REMOTE_AUTH.md), [rclone backend](integrations/rclone/README.md),
[Security](SECURITY.md), [API findings](docs/API_FINDINGS.md),
[Roadmap](docs/IMPLEMENTATION_PLAN.md), [Operations](docs/BUILD_AND_OPERATE.md)
and systemd examples in `deploy/systemd`.

## Remaining v1 blockers

1. Obtain **sanitized** request and response schemas for upload sessions,
   mkdir, rename, move and delete. No write methods should be guessed.
2. Implement and test chromedp local refresh with normal SSO and explicit
   `action_required` handling for phone, MFA and CAPTCHA.
3. Test real `lsf`, `copy` and Linux FUSE mount with fresh credentials,
   including download redirect behavior and Range response headers.
4. Test remote mTLS topology end to end, including outbound-only VPS NAT.
5. Set the real open-source Go module path instead of starter placeholder
   `example.com/go-sberdisk`, check licenses and server terms.

This is not an official Sber service or a stable API contract.
