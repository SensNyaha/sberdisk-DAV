# Remote JWT pull over private mesh + mTLS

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

A timer can run this pull daily (see deploy/systemd). The agent must already
have a valid SberDisk JWT. A trusted Windows PC can now *attempt* normal
browser SSO renewal with a dedicated Chrome profile:
`docs/BROWSER_AUTH.md`. This mechanism is implemented and unit-tested
but **has not completed a live Sber ID SSO or unattended renewal test**.
When normal SSO requires user confirmation or MFA, manual interactive
sign-in is still necessary. The agent never provides SSO cookies to VPS.

Rclone reads the token file on each API call, so its mount does not have to
restart for a successful remote-pull. If server rejects the JWT despite a
locally later expiry, operator action is needed.

Windows: protect token and mTLS private keys with a user-specific NTFS ACL.
Example for a dedicated account (adapt account and path):

```powershell
icacls C:\sberdisk-secrets /inheritance:r
icacls C:\sberdisk-secrets /grant:r "$env:USERNAME:(OI)(CI)F"
```

Run auth-agent as a regular user via Windows Task Scheduler at logon,
without any JWT embedded in the task command. Do not expose port 9443 through
a router or public firewall.
