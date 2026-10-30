# Архитектура v1

```text
go-sberdisk/pkg/sberdisk (HTTP SDK)
       ^                 ^
       |                 |
cmd/sberdisk       rclone out-of-tree backend
       ^                 ^
       |                 |
  AuthManager / CredentialSource
          /             \
      local             remote
  chromedp on VPS   HTTPS over Tailnet
  saved SSO profile      ^
                       auth-agent on trusted PC
                       (browser profile ONLY here)
```

`manual` is a third fallback credential source. The rclone backend must not know how to refresh JWT; it only asks the token source for fresh credentials on each operation (or within a safely invalidated cache). Swapping the JWT must not require unmounting the filesystem.

## Authorization modes

- `local`: headless Chromium with an isolated persistent profile on VPS, bootstrap via SSH-tunnel + VNC if needed. Security tradeoff: compromise of VPS can expose Sber ID SSO. Do NOT auto-bypass CAPTCHA or strong verification. No Chromium `--no-sandbox`.
- `remote`: trusted Windows/Linux/macOS agent owns the SSO profile; VPS holds only SberDisk JWT. **VPS initiates outbound pull**, protected with authenticated TLS and overlay access (Tailscale/WireGuard). Do NOT claim ordinary HTTP will bridge two NATs. Pair devices and revoke credentials. No public relay in v1.
- `manual`: import JWT from stdin, optionally through a local helper. Refresh must be opt-in rather than silently breaking the mount.

## Roles of components

- SDK: file paths, pagination, stat, streaming download, sessioned upload, filesystem-safe error classification.
- AuthManager: parse JWT expiry (unverified for scheduling), refresh 5 days before expiry with jitter/backoff, atomic credential handoff, notify on user action needed.
- rclone integration: implement upstream fs.Fs/fs.Object APIs using proven SDK methods; optional features only when verified.
- Auth agent: minimal TLS API returning scoped credential; use single-flight concurrency; don't transmit Sber ID session cookies.

## Source of truth

Existing Go starter provides read-only API operations; integration code and local/remote auth agents are to be implemented by coding model. See IMPLEMENTATION_PLAN.md.
