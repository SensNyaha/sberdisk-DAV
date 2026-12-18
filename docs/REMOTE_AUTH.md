# Remote authentication

For v1 use [manual one-shot SSH delivery](RUNBOOK.md#разовая-доставка-с-доверенного-пк-windows).
The Windows task has no triggers. Run it explicitly after loss of the tmpfs
credential. Historical hourly trials below describe an earlier configuration.

Operator decision, 2026-12-18: private-network JWT delivery from a trusted
computer behind NAT remains an untested optional feature. Do not run acceptance
tests for this topology or make it a v1 release gate. The v1 path is the
one-shot SSH delivery above.

## Private mesh and mTLS (untested behind NAT, outside v1)

**Preferred over local SSO on a VPS**. An auth-agent runs on a trusted
Windows/Linux computer and reads a protected SberDisk JWT file.
The VPS obtains **only the SberDisk Authorization JWT**, not any Sber ID
browser cookie, OIDC response or browser profile.

Transport: private Tailscale/WireGuard address + HTTPS with a trusted
private CA, a dedicated server certificate and a client certificate.
The agent binds only an explicit private IP (not 0.0.0.0, not public).
The VPS initiates the HTTPS pull, so the VPS needs no publicly reachable
inbound port. Ensure Tailnet ACL permits VPS -> agent TCP 9443;
if using bare WireGuard arrange actual peer-to-peer/NAT routing first.

Generate certs with a dedicated private CA by following your approved PKI
procedure. Server SAN must contain the name passed in --server-name.
The CA should issue certificates only to this dedicated agent and VPS:
any client cert signed by that CA is authorized. Never place the CA's
private key, any client private key or live JWT in Git.

Trusted PC (example, private overlay address 100.80.10.20):

```bash
sberdisk auth-agent serve --listen 100.80.10.20:9443 \
  --ca /secure/ca.crt --cert /secure/agent.crt \
  --key /secure/agent.key --token-file /secure/token.json
```

VPS (example) retrieves and atomically stores a new JWT:

```bash
sberdisk auth remote-pull \
  --endpoint https://100.80.10.20:9443 \
  --server-name sberdisk-agent.internal \
  --ca /secure/ca.crt --cert /secure/vps.crt \
  --key /secure/vps.key \
  --token-file /home/sberdisk/.config/go-sberdisk/token.json
```

A one-shot timer can run `remote-pull` (see deploy/systemd). For continuous
synchronization, use the production watcher instead of that timer:

```bash
sberdisk auth remote-watch \
  --endpoint https://100.80.10.20:9443 \
  --server-name sberdisk-agent.internal \
  --ca /secure/ca.crt --cert /secure/vps.crt --key /secure/vps.key \
  --token-file /home/sberdisk/.config/go-sberdisk/token.json \
  --interval 5m --attempt-timeout 45s
```

`deploy/systemd/sberdisk-auth-watch.service` is an example foreground
service; adapt its addresses, paths and permissions before installation.
Do not run the watcher and the old pull timer against the same file. It
validates changed JWTs against the provider before atomic replacement,
preserves the old file on failure, and skips rewriting unchanged tokens.
Polling failures back off with redacted status output. SIGINT/SIGTERM stops
the process; service restart is bounded in the template.
Credential JSON is limited to 64 KiB on reads and writes; duplicate object
keys are rejected so a token file cannot select credentials ambiguously.

Automatic renewal and the watcher compare the token file with its contents
before the network request. If another command published credentials during
that request, the automatic writer leaves the newer file in place. The
watcher reports a retry when the current credentials differ from the ones
it verified. Imports and automatic writers use the same local lock. The
program creates its persistent `.sberdisk-token-guards` directory beside the
token file. Its lock files contain no credentials. Keep this directory in
place while any writer can use the token file. Commands using older binaries
and scripts that write the token file directly do not take this lock.

To enable PC-side background renewal, add the following paired options to
`auth-agent serve` using the dedicated profile from `BROWSER_AUTH.md`:

```text
--browser-path ABSOLUTE_CHROME_PATH --profile-dir ABSOLUTE_DEDICATED_PROFILE
--renew-check-interval 1h --renew-timeout 45s
```

The token-file must also be absolute in this mode. The agent checks renewal
eligibility immediately, then periodically; the default AuthManager
threshold is five days before JWT expiry. HTTP serving remains independent
of the browser worker. Failed renewal retains an available old token and
reports `action_required`; normal interactive sign-in is needed when SSO
requires MFA/CAPTCHA/confirmation. Never operate the same dedicated profile
from multiple browser-renewal processes.

The older mTLS-agent/watch design above is a supported implementation path,
but it is **not** the path currently installed on the production VPS. Current
deployment status is recorded below. The agent never supplies SSO cookies to
VPS.

Rclone reads the token file on each API call, so its mount does not have to
restart after successful replacement. A still-unexpired JWT rejected by
the provider is checked independently by the PC background worker in v120:
an actual profile 401 requests one cooldown-limited renewal. Other failures
back off without launching a browser. This occurs on the PC check interval
(default 1h), not immediately upon a consumer error. See
[v120 results and limits](RW_V120_SERVER_AUTHORITY_RENEWAL.md).

Windows: protect token and mTLS private keys with a user-specific NTFS ACL.
Example for a dedicated account (adapt account and path):

```powershell
icacls C:\sberdisk-secrets /inheritance:r
icacls C:\sberdisk-secrets /grant:r "$env:USERNAME:(OI)(CI)F"
```

Run auth-agent as a regular user via Windows Task Scheduler at logon,
without any JWT embedded in the task command. Do not expose port 9443 through
a router or public firewall.

## Existing-SSH fallback when no private overlay is available

The current VPS has no Tailscale/WireGuard peer and its sshd disables TCP
forwarding. Do not enable forwarding or add a public auth listener for this
setup. The repository also provides a one-way PC-to-VPS delivery path over
the existing SSH service:

- `deploy/ssh/sberdav-token-push.sh` is intended as the forced command for a
  dedicated SSH key. It accepts no command or arguments, runs as `sberdav`,
  and imports to the fixed tmpfs token path. It first normalizes an existing
  root-owned 0600 token through the root-owned token-owner helper, so the
  unprivileged importer can verify/compare it before atomic replacement.
  `token import --verify` checks the
  candidate with verified-TLS `GET /profile` before the atomic save. A failed
  check leaves the previous token in place; importing an identical valid token
  does not rewrite the file or disturb the mount.
- `deploy/ssh/renew-and-push-vps.ps1` runs headless `browser-renew` once
  when invoked without switches on the configured trusted PC, then sends only
  the JWT on SSH stdin. SSH host verification is strict and uses the existing
  pinned `known_hosts`; the task contains paths only, no JWT, SSO cookies or
  SSH private-key contents. The remote authorized key must force the importer
  and use OpenSSH `restrict`; do not grant it shell or forwarding access.
- If renewal needs MFA or the SSO session has expired, the current token is
  retained. The task skips delivery and reports
  `renewal=manual-login-required delivery=not-attempted`. It never
  automates MFA or relaxes TLS verification.

This fallback uses the already exposed SSH endpoint and adds no listener or
forwarding. A one-shot delivery and provider verification passed with a
temporary `restrict` key against an isolated tmpfs token and candidate shadow
mount; the mount passed read/`EROFS` both before and after a successful restart.
The temporary key and shadow artifacts were removed afterward. On 2026-12-16,
the dedicated restricted key, fixed forced command, verified-TLS token import,
and hourly interactive-session Task Scheduler worker were installed and
provider-verified. The runner has a bounded retry policy for unexpected exits
and stops safely when manual SSO/MFA is required. A second hourly time trigger
was installed as recovery after a terminated worker. Its restart behavior passed
an isolated forced-termination probe, and the actual auth task was reinstalled
with this trigger and delivered a provider-verified token. The actual auth
worker was subsequently force-killed and recovered by the next hourly trigger.
The real natural-threshold renewal path passed with a synthetic two-day expiry
hint and the dedicated SSO profile, without modifying the live token. A fresh
VPS reboot then delivered the tmpfs token and an enabled shadow path unit
started the RO mount automatically. On 2026-12-16 the exact reviewed candidate
was switched into `/mnt/sberdisk`; API, two full sentinel SHA checks, EROFS and
the same checks after a service restart passed. Production remains read-only.

The current deployment is the **public-VPS SSH fallback**, not the preferred
private-overlay pull. This VPS has no Tailscale/WireGuard peer; no live
outbound-only/NAT test has been done. Do not claim that topology as accepted or
enable a new listener/forwarding rule without explicit design approval. A
future live `action_required` attended recovery case is also open. The
historical quota variance is accepted under the user's updated criterion; see
[RELEASE_STATUS.md](RELEASE_STATUS.md).

On 2026-12-16 a separate read-only FUSE shadow unit recovered after its own
cgroup lost and regained network access. The same mount PID read both sentinel
files with their recorded full SHA-256 values; the production mount stayed at
PID `22454` and remained read-only. This is isolated egress-loss coverage for
the SSH-delivered-token consumer, not a NAT/private-overlay acceptance. See
the timestamped evidence in [RELEASE_STATUS.md](RELEASE_STATUS.md).
