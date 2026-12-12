# Release candidate audit — 2026-10-30

## Current checkpoint — 2026-12-12

**v1 is not ready for production.** The 4 GiB stock publication, cleanup of all
1,491 source chunks, independent cold full-SHA read, and EROFS check passed.
The provider quota reduction was 8,537,580 bytes short of the sum of purged
source sizes; the cause remains unproven, so the quota gate stays open.

The retained alpha cleanup transaction is blocked with 218 removals confirmed
and one uncertain DELETE intent. A bounded GET-only recovery verified that the
exact source is still active. It made no provider mutation and left the durable
transaction, final and fence unchanged. Do not replay the unknown DELETE.

Attended Sber ID/MFA, verified-TLS `GET /profile`, and one protected credential
handoff to VPS tmpfs passed. Headless renewal still returns `action_required`;
unattended refresh, reconnect, expiry, reboot recovery and credential rotation
remain open. The production mount remains read-only.

Targeted Linux recovery diagnostics and `go vet` passed. The new live recovery
reached the provider but stopped because the original source is still active;
it did not exercise the transport-family fallback. Exact runtime plans,
receipts, hashes and logs remain in ignored local `dist/` evidence and are not
part of this document.

Latest resource sample after the bounded recovery: SSD 70% used with about
12.48 GB free; about 2.5 GB RAM available; swap and OOM counters zero. The
production read-only service had no restart. Only the exact temporary test
binary and runner were removed; reusable Docker and Go caches were retained.

## Remaining release gates

- Reconcile the uncertain alpha DELETE without replaying it; complete remaining
  alpha/beta GC and scoped purge.
- Establish causal quota-release evidence and explain the 4 GiB discrepancy.
- Complete mixed-workload endurance and crash/recovery acceptance.
- Validate unattended auth renewal, reconnect, expiry, reboot and rotation.
- Obtain green hosted CI for the current source range.
- Complete production rollout, rollback and final v1 acceptance.
