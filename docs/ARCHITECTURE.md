# Архитектура v1

New CLI multi namespaces use namespace3 and publish original torrent paths
under `files/`, requiring the original private completion queue. Manifest2
routes, caller-bound SDK receipts and publication binding capability fence
old owners/producers and preserve provenance through final/GC/purge review.
Existing namespace1/2 keep their legacy paths. See
[ordinary publication contract, upgrade and acceptance](ORDINARY_PUBLICATION_NAMESPACE.md)
for the current implementation and remaining real cleanup/fault gates.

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

The SDK, read-only rclone backend, manual/remote auth and experimental browser
login/renew code are implemented. `pkg/chunkfs` and the separate Linux
`integrations/chunkfuse` implement experimental immutable-block random writes,
normal final-file publication, recovery and shared resource admission. They do
not enable writes in the ordinary rclone backend. Dated v104-v125 reports
distinguish real-provider observations from loopback HTTPS/FUSE tests.
The agent can run a serial periodic browser-renewal worker independently of
its FileSource HTTP handler. A consumer `auth remote-watch` verifies changed
JWTs with the provider before atomic replacement; both loops have bounded
attempts/backoff and cancellation. They transfer no SSO profile.
The browser-enabled agent also probes current credentials with the provider;
only actual 401 requests a generation-aware, cooldown-limited refresh.
Network errors/403/429/5xx preserve the credential and back off.
`finalize-batch` locks one namespace, preflights a completed-file manifest
and schedules groups of up to two finals that fit the shared RAM policy.
Each file retains its own durable final intent and independent verification;
partial completion is not atomic across the batch and never retries a POST.
An opt-in completion queue now lives beside the owner namespace: stock
Transmission emits a local registered-infohash event; the owner verifies
original metainfo pieces across file boundaries and persists file seals
before calling this same batch finalizer. Seals restore before remount and
preserve open readers while rejecting mutation. Six real process-kill cuts
now cover pending/seal/intent/SDK return/Volume verification/queue commit;
five recover to completion, one safely blocks without POST replay. Sources
are retained. Unknown-HTTP shutdown and automatic GC remain open.
See TORRENT_COMPLETION_ACCEPTANCE.md, TORRENT_COMPLETION_CRASH_ACCEPTANCE.md
and the current TODO.md backlog.
The SDK also offers non-atomic ReplaceWithBackup: verified create-only
candidate, durable reservations, original-to-backup rename, candidate-to-target
rename and independent verification. Uncertain phases require GET-only
inspection; no automatic retry/rollback or cloud backup deletion occurs.
Experimental sberdisk_rw_test Object.Update/Put(existing) use this protocol
with replace_with_backup=true. Wrapper metadata changes only after matching
fresh provider ID/size, and reads snapshot an immutable delegate. Uncertain
writes expose both rclone no-retry interfaces. Ordinary sberdisk stays RO.
See RW_V124_RCLONE_UPDATE.md, RW_V123_CLIENT_MANAGED_REPLACEMENT.md,
RW_V122_PUBLIC_CLIENT_CONTRACT.md,
RW_V121_BATCH_PUBLICATION.md, RW_V120_SERVER_AUTHORITY_RENEWAL.md,
RW_V119_AUTOMATIC_AGENT_AND_WATCHER.md,
RW_V118_WINDOWS_AGENT_MOUNT_ROTATION.md, RW_V117_REAL_SSO_AND_AUTH_HANDOFF.md,
RW_V116_REAL_TRANSMISSION_CRASH_RESUME.md,
RW_V115_REAL_RECEIPT_CRASH_RECOVERY.md,
RW_V114_REAL_LARGE_PARALLEL_FINAL.md,
RW_V113_REAL_DIRTY_SIGKILL_RECOVERY.md
and RW_V112_REAL_FUSE_AND_TRANSMISSION.md
for current actual-provider acceptance and limits. Ordinary rclone remains read-only.
