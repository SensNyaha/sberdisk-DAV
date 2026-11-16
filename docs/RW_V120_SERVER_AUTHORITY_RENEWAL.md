# v120 — server rejection overrides distant JWT expiry

Date: 2026-11-16. The background trusted-PC agent now checks the current
credential with `GET /profile` rather than treating unverified expiry as
proof of authorization. An actual HTTP 401 requests one generation-aware,
cooldown-limited browser renewal. Other failures preserve the file and
back off. The replacement is checked once; no recursive renewal occurs.

`auth-agent serve` uses `VerifiedRenewalStep` whenever browser renewal is
configured. Its default check interval remains one hour. Thus a revoked
but apparently unexpired credential can recover on a later PC-side check;
this is not an immediate consumer-to-PC refresh notification. HTTP serving
remains independent of browser activity, and only the service JWT is
returned to the consumer. A failed preemptive renewal is still reported as
action_required even if the old credential currently passes profile checks.

## Real provider and mounted-file test

A fresh private Windows candidate initially copied the working token.
Only that candidate was moved to its own backup, then replaced by a
**synthetic local fixture** with an unverified expiry 30 days ahead. This
was not a real issued JWT or an actual account-wide revocation. The working
token was untouched. The same background worker queried the real public
provider, observed **one profile HTTP 401 despite the future expiry**, and
performed **one real headless SSO renewal** with the existing dedicated
Chrome profile. The new token passed actual server verification.

Linux received credentials only through the production mTLS
`auth remote-watch` CLI. Client PKI entered tmpfs through stdin; JWTs,
browser profiles and server keys were never copied to Linux. Wrong server
identity was rejected. The initial real RO FUSE read passed; an invalid
local consumer fixture then caused an uncached metadata 401/EIO. The running
watcher automatically received and verified the new JWT at its next poll,
and the same open FD/kernel mount read that block correctly. No manual
browser-renew, second remote-pull, remount or process replacement occurred.

```text
V120_REAL_PROVIDER_PROFILE_401_DESPITE_FUTURE_EXPIRY
--- PASS: TestV120WindowsServerRejectedCandidateAgent (164.13s)
--- PASS: TestV120ServerRejectedAgentAndWatcherMountedRecovery (117.64s)
authenticated_requests=2 background_renewals=1 provider_unauthorized=1
```

The watcher recorded two successful `updated` events and stopped cleanly
on SIGINT. The authenticated fixture completion protocol closed Windows
automatically. Both tests returned 0, FUSE was unmounted, and then the idle
sleep runtime was explicitly stopped (container exit 137, OOMKilled=false).
Tmpfs credentials were discarded; private receipts/audit data are retained.

- Runtime: 2 CPU / 2 GiB, no additional swap, read-only root;
  cgroup peak **38,060,032 bytes**, excluding native Windows Chrome/agent.
- Audit payload ledger: **52,953,088 → 53,739,520 / 150,000,000** bytes,
  accounting for three 256-KiB GET reservations, including failed reading.
  Cache: three misses, two retained blocks. These are not wire-byte totals.
- Original v116 fixture volume remained RW=false. Its tree and volume
  manifest matched the audit copy byte-for-byte after recovery; the original
  cap/baseline was retained. No original state reset.
- Provider file writes/deletes: **zero**. No new cloud namespace, upload,
  unknown POST replay, source pruning or Trash change operation was issued.
  Account quota was not separately sampled; no measured quota delta is claimed.

## Tests and remaining scope

Focused auth/CLI race/vet passed after the final test addition. Tests prove
32 concurrent rejection checks cause one successful renewal, repeated
failures share cooldown, and TLS/network errors plus 403/429/503 do not
start browser renewal. Replacement rejection does not recursively refresh;
provider-accepted fallback does not hide a failed preemptive renewal.
Linux/Windows production CLI binaries and both live test binaries were
built. The preceding v119 full root/chunkfuse race/vet and primary rclone
backend race/vet passed; no FUSE production code changed in v120.

The run used Docker Desktop's private gateway and an existing Windows SSO
profile. Real account-wide JWT revocation, multi-day SSO expiry, initial
bootstrap, real MFA fallback, non-Windows browsers, installed background
services, Internet NAT/mesh, multi-GB concurrent RW and ordinary rclone RW
remain unaccepted. No TLS/browser sandbox bypass or MFA manipulation was
used. Full v1 is incomplete.
