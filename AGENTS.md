# Maintainer notes — pre-v1 read-only release candidate

This repository originated from the supplied, verified Go starter. Do NOT
overwrite the working source or mistake it for an empty skeleton.

Read in order:
1. PROMPT_FOR_CODING_MODEL.md (target full v1 acceptance contract)
2. docs/API_FINDINGS.md (observed endpoints and unknown mutation schemas)
3. docs/ARCHITECTURE.md
4. docs/IMPLEMENTATION_PLAN.md
5. SECURITY.md
6. README.md and CHANGELOG.md (current implementation, tests and gaps)

Implemented in this iteration:
- Go SDK: pagination, parent-based stat, stream download, 206/Range guard,
  typed errors, GET retries, cancellation, 401 refresh-source hook.
- AuthManager and manual token store, remote pull + mTLS auth-agent.
- Native out-of-tree rclone backend (read-only); custom linux/amd64 binary
  built against rclone v1.75.2 / Go 1.26.10.
- Mocked SDK tests, mTLS test, backend mock tests and CI/config/systemd docs.

Not implemented or not verified:
- Local chromedp auth/bootstrap and headless SSO renewal.
- Automatic SSO renewal at trusted auth-agent PC.
- Mutating HTTP APIs (upload, mkdir, rename, move, delete): schemas unknown.
- Real SberDisk JWT/rclone/FUSE end-to-end and full NAT topology tests.
- Real module path (example.com/go-sberdisk is a starter placeholder).

Security:
- No real cookies, JWT, HAR, OIDC state, mTLS private key or browser profile
  may be committed or included in the release ZIP.
- No TLS or Chromium sandbox bypass, no attempts to circumvent MFA.
- No write/delete tests outside an explicit disposable directory.
- Never claim the requested full v1 acceptance criteria have passed.
