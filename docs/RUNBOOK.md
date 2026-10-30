# Go SberDisk read-only candidate — runbook

This describes **implemented** features, not future commands. For build and
installation details see `docs/BUILD_AND_OPERATE.md`.

## 1. Verify the binaries

```bash
./sberdisk-linux-amd64 help
./rclone-sberdisk-linux-amd64 version
```

## 2. Secure manual login

Perform Sber ID sign-in in a regular browser on your trusted computer.
Extract **only** a fresh SberDisk JWT through an authorized, locally controlled
process. Never copy Sber ID SSO cookies to a VPS.

```bash
umask 077
read -r -s -p 'JWT: ' JWT; echo
printf '%s\n' "$JWT" | ./sberdisk-linux-amd64 token import --file /home/sberdisk/.config/go-sberdisk/token.json
unset JWT
./sberdisk-linux-amd64 doctor --token-file /home/sberdisk/.config/go-sberdisk/token.json
```

## 3. Remote agent (recommended)

First establish a real Tailscale/WireGuard path between VPS and trusted PC,
with private CA / mTLS certificates. See `docs/REMOTE_AUTH.md` for the exact
`auth-agent serve` and `auth remote-pull` commands.

An agent can only send a JWT already present in its protected token file.
Re-login still needs an operator when server SSO ends or MFA is needed.
The VPS has outbound HTTPS access to the agent; no public inbound VPS ports.

Run the `deploy/systemd/sberdisk-auth-pull.timer` once networking and
credentials are configured. Make sure the private key and token directory
are inaccessible to other users.

## 4. Read-only rclone

```bash
mkdir -p /mnt/sberdisk
./rclone-sberdisk-linux-amd64 lsf sber:
./rclone-sberdisk-linux-amd64 copy sber: /tmp/sberdisk-copy
./rclone-sberdisk-linux-amd64 mount sber: /mnt/sberdisk --read-only --vfs-cache-mode=off
```

Never enable RW until real API write contracts are verified and live
testing is explicitly authorized in a disposable test directory.

## 5. Diagnostics

- 401: stale/revoked JWT; issue fresh login on trusted PC and re-pull.
- 403: permission issue; do not retry as another identity.
- 404: path missing.
- 429/5xx: SDK read-only requests use bounded retries; check rate limits.
- 302 on download: cross-domain redirect deliberately refused.
- Range not honored: partial resume fails closed.
- If auth-agent is unreachable: check overlay peer connectivity, port, mTLS
  chain, server SAN, ACLs and expiry; never turn off TLS verification.
- FUSE errors: check FUSE3 installation, `/dev/fuse`, permissions and journal.
- Inspect CLI exit codes and systemd journal; do not log full cookies/JWT.

## 6. Required before real v1

Implement and verify local chromedp SSO reuse, upload sessions and file
mutations, signed download redirect host allowlist, real FUSE tests, end-to-end
NAT topology test and official repository module path.
