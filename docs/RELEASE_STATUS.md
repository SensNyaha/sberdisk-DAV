# Release candidate audit — 2026-10-30

## Current checkpoint — 2026-12-12

**v1 is not ready for production.** The 4 GiB stock publication, cleanup of all
1,491 source chunks, independent cold full-SHA read, and EROFS check passed.
The provider quota reduction was 8,537,580 bytes short of the sum of purged
source sizes; the cause remains unproven, so the quota gate stays open.

The retained alpha cleanup transaction is partial: 352 of 613 source removals
are confirmed, one earlier uncertain source remains retained, and 260 sources
are unattempted. Two bounded 64-source passes completed. A third pass was
interrupted by SSH SIGPIPE after six additional confirmations; its owner receipt
is durable, but one `Volume.GCKey` still needs GET-only reconciliation. The
GET-only recovery stopped at local progress validation with `invalid object`;
the transaction, manifest, fence, and cumulative ledger remained unchanged.
The validator incorrectly rejected a retained reference alongside a different
confirmed pending key. A focused Linux `-race` regression for that crash cut
now passes after the fix; deployment and live GET-only recovery remain open.
The final `files/alpha.bin` (335,544,337 bytes, SHA-256
`188163e8d0d3404c80e981819531734826e86f288eda695c5bca099bdeee7b11`) remains
unchanged. Never replay any uncertain DELETE or start purge from this partial
state.

Attended Sber ID/MFA, verified-TLS `GET /profile`, and one protected credential
handoff to VPS tmpfs passed. Headless renewal still returns `action_required`;
unattended refresh, reconnect, expiry, reboot recovery and credential rotation
remain open. The production mount remains read-only.

Targeted Linux recovery diagnostics and the new crash-cut regression under
`-race` passed. The two completed live passes exited 0 after exact target and
receipt reconciliation. The interrupted third pass exited 141; no purge or
upload occurred. The cumulative ledger is 31,879,004,554 / 64,000,000,000 bytes
and 12,504 operations, with no reset or refund. Exact plans, receipts, hashes
and logs remain in ignored local `dist/` evidence and are not part of this
document.

Latest sample after safe cleanup: SSD 70% used with about 12.46 GB free;
about 2.49 GB RAM available; swap and OOM counters zero. The production
read-only service had no restart. The test mount is absent. Removed the
completed focused test's temporary source/cache tree and archive, freeing
about 173 MB after preserving its output. Reusable Docker images and Go module
caches remain; shared Docker build cache was left intact.

## Remaining release gates

- Reconcile the uncertain alpha DELETE without replaying it; complete remaining
  alpha/beta GC and scoped purge.
- Establish causal quota-release evidence and explain the 4 GiB discrepancy.
- Complete mixed-workload endurance and crash/recovery acceptance.
- Validate unattended auth renewal, reconnect, expiry, reboot and rotation.
- Obtain green hosted CI for the current source range.
- Complete production rollout, rollback and final v1 acceptance.
