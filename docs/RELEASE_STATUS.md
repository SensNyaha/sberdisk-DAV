# Release candidate audit — 2026-10-30

## Current checkpoint — 2026-12-12

**v1 is not ready for production.** The 4 GiB stock publication, cleanup of all
1,491 source chunks, independent cold full-SHA read, and EROFS check passed.
The provider quota reduction was 8,537,580 bytes short of the sum of purged
source sizes; the cause remains unproven, so the quota gate stays open.

The retained alpha cleanup transaction remains partial: 346 of 613 source
removals are confirmed, one exact source from the earlier uncertain DELETE is
retained, and 266 sources are still unattempted. The new GET-only recovery
proved that retained source was still active without replaying the DELETE.
Two separately reviewed live passes then soft-deleted exactly 64 sources each.
The final `files/alpha.bin` (335,544,337 bytes, SHA-256
`188163e8d0d3404c80e981819531734826e86f288eda695c5bca099bdeee7b11`) and
the retained source reference are unchanged. The transaction is not complete;
do not replay the uncertain DELETE or start purge from this partial state.

Attended Sber ID/MFA, verified-TLS `GET /profile`, and one protected credential
handoff to VPS tmpfs passed. Headless renewal still returns `action_required`;
unattended refresh, reconnect, expiry, reboot recovery and credential rotation
remain open. The production mount remains read-only.

Targeted Linux recovery diagnostics and `go vet` passed. Both live cleanup
passes exited 0 after exact target/receipt reconciliation. The cumulative
ledger is 30,650,073,448 / 64,000,000,000 bytes and 12,136 operations, with no
reset or refund. Exact plans, receipts, hashes and logs remain in ignored local
`dist/` evidence and are not part of this document.

Latest resource sample after pass 2: SSD 70% used with about 12.47 GB free;
about 2.57 GB RAM available; swap and OOM counters zero. The production
read-only service had no restart. The test mount is absent. Reusable Docker
and Go caches were retained.

## Remaining release gates

- Reconcile the uncertain alpha DELETE without replaying it; complete remaining
  alpha/beta GC and scoped purge.
- Establish causal quota-release evidence and explain the 4 GiB discrepancy.
- Complete mixed-workload endurance and crash/recovery acceptance.
- Validate unattended auth renewal, reconnect, expiry, reboot and rotation.
- Obtain green hosted CI for the current source range.
- Complete production rollout, rollback and final v1 acceptance.
