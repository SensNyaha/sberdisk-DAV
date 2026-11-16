# v119 — automatic trusted-PC renewal and Linux token watcher

Date: 2026-11-16. A native Windows background worker renewed a missing
**test candidate** token through the existing dedicated Sber ID profile.
The Linux production `auth remote-watch` obtained the new JWT over mTLS
and recovered an uncached real-provider read on the same kernel RO FUSE
mount and open descriptor. No controller invoked `browser-renew` or a
second `remote-pull` during recovery. Full v1 remains incomplete.

## Production changes

- `auth-agent serve` accepts paired absolute `--browser-path` and
  `--profile-dir`, plus `--renew-check-interval` (default 1h) and
  `--renew-timeout` (default 45s). Its background AuthManager checks on
  startup and periodically, retaining the five-day eligibility threshold
  and failed-generation cooldown. The HTTP handler reads FileSource
  independently, so browser activity does not block serving a saved token.
  Renewal flags without browser configuration are rejected before listening.
- `auth remote-watch` continuously pulls from a private literal-IP mTLS
  endpoint. Changed credentials must pass a real provider profile request
  before atomic replacement. Unchanged tokens are not rewritten; failed
  transport/verification preserves the existing consumer file.
- Both loops use serial attempts, deadlines, bounded exponential backoff,
  cancellation and whitelist-only status logs. The watch loop survives
  the CLI's ordinary 45-second command timeout. SIGINT/SIGTERM cancels the
  foreground service. Raw errors and JWTs are absent from polling status.
- `deploy/systemd/sberdisk-auth-watch.service` is an editable template,
  not an installed service. Use it instead of a one-shot pull timer; do
  not run competing writers to the same token file.

## Controlled real execution

Windows credentials and PKI stayed in a fresh private directory. Production
NewAgentServer listened on 127.0.0.1, reached through Docker Desktop's
private gateway. Only CA/client certificates and the client key entered
Linux tmpfs. No JWT, server key or browser profile was copied. The wrong
TLS server identity was rejected.

The original v116 volume was attached **readonly**. A separate audit volume
copied its namespace, journal and original transfer ledger, without resetting
the cap/baseline. The kernel mount used production RO mode without an SDK
writer. An initial read matched the independent local seed; write-open
returned EROFS.

The controller requested moving only this Windows test's newly created
candidate token to its own backup path. The working protected token was
untouched. The running background manager detected the missing candidate
and obtained a distinct, server-validated JWT through normal headless SSO.
A local invalid consumer token caused an actual HTTP 401/EIO on uncached
block 1. The running watcher (90-second interval) automatically received
and verified the new JWT. That block then matched the seed with unchanged
kernel mount ID and open FD.

Coordinated results:

```text
--- PASS: TestV119AutomaticAgentAndWatcherMountedRecovery (103.85s)
V119_WINDOWS_HOST_AUTOMATIC_SHUTDOWN_ACKNOWLEDGED
--- PASS: TestV119WindowsAutomaticRenewAgent (148.85s)
authenticated_requests=2 background_renewals=1
```

The watcher logged two `updated` events with zero failures and exited
cleanly on SIGINT. Authenticated test-only completion then closed the
Windows fixture; this route is absent from the production API. The Linux
mount was confirmed unmounted before stopping the idle runtime. Runtime
exit 137 came from explicitly stopping its sleep PID 1 after both tests
returned 0; OOMKilled=false. Stopping discarded tmpfs credentials/keys.
Private receipts and the audit volume remain outside release inputs.

- Linux limits: 2 CPU / 2 GiB, no additional swap, read-only root. Measured
  cgroup peak **38,838,272 bytes** excludes native Windows Chrome/agent.
- Audit ledger: **52,953,088 → 53,739,520 / 150,000,000** payload bytes,
  three pessimistic 256-KiB GET reservations including the failed read.
  Cache: three misses, two retained blocks. This is not TLS wire traffic.
- Original ledger remained **52,953,088 bytes / 140 operations**; original
  and audit tree JSON matched byte-for-byte. Original fixture RW=false.
- Provider file writes/deletes: **zero**. Account quota was not separately
  sampled in this run; no quota delta is claimed.

## Earlier attempt and lifecycle correction

The first v119 consumer passed in 215.94s and recorded automatic recovery,
but its Windows fixture later reached the 1,200.02s deadline because the
controller did not deliver a stop receipt. That attempt is not a clean host
pass. Its state was preserved. The subsequent change made consumer success
notify the same authenticated host fixture and gracefully close it. The
coordinated run above used a fresh one-use local scope after that change;
it created no cloud files or upload retries.

## Validation and limits

Tests cover serial execution/backoff/deadlines/cancellation, log redaction,
valid-token fallback, unchanged-file preservation, provider validation
before replacement, and non-blocking mTLS serving during browser activity.
CLI tests reject public endpoints, unsafe intervals, partial browser
configuration and ineffective renewal flags.
Full root-module race/vet and full chunkfuse race/vet passed after the final
changes (chunkfuse 52.439s, including real offline kernel-FUSE tests).
Production Linux and Windows auth CLI binaries were rebuilt.

This missing-candidate scenario with an existing profile is not a multi-day
SSO-expiry soak or fresh-profile bootstrap. No MFA, TLS or browser sandbox
bypass occurred. No persistent task/service was installed. Actual Internet
dual-NAT/overlay, expired SSO requiring human action, non-Windows browsers,
multi-GB concurrent writes and ordinary rclone RW remain open. Polling the
token file did not itself make a still-unexpired JWT rejected by the provider
trigger PC-side browser renewal in v119. The subsequent
[v120](RW_V120_SERVER_AUTHORITY_RENEWAL.md) adds independent PC-side profile
checks and bounded renewal on actual 401.
