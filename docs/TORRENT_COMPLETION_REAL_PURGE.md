# Approved selective purge and cold final-only proof — 2026-11-17

P0-03 has **bounded real-provider acceptance** for the four previously
soft-deleted owned sources of the retained normal single/multifile stock
Transmission fixture. The user separately approved irreversible purge of
exactly those four IDs / 262,144 bytes, at most four selective POSTs, preserving
all three ordinary finals. This does not authorize other destructive scopes.
Automatic cleanup and production acceptance remain open.

## Actual production action

The immutable CLI from the reviewed `add8ac9` block was bound readonly into
a fresh Docker Linux runtime with verified TLS, 2 CPU / 2 GiB, private tmpfs
credentials and the **original** data volume/ledger. Exact plan SHA256:
`872f545005d038adf61ffb6b923c18ee0f53e4911b08392930954ba0df9c6f75`.
It was compared against the originally approved soft-delete key/ID/size/SHA
set before execution. No writer option for uploads or account-wide trash
operation was supplied.

`execute-completion-purge` exited **0 in 68.25s**:

```text
phase=complete source_objects=4 confirmed_objects=4 complete=true
quota_observed=true observed_available_delta=262144
```

The CLI performed fresh independent final/dependency review, four exact owned
selective purges through the SDK, GET-observed absence, durable per-ID
completion and post-purge ordinary-final verification. No uncertain response
or POST retry occurred. All four SDK attempted/absent receipt pairs remain;
SDK pending=0 and both source-GC/purge active fences are absent. Binding
retains `GCProtocol=1,PurgeProtocol=1`.

The provider's available-quota observation increased by **262,144 bytes**;
its used bytes decreased by the same amount, total unchanged. The retained
post-purge audit observed the same available value. This supports reclamation
for this controlled small scope; it is not a general consistency/timing
guarantee for the undocumented endpoint or activity by other clients.

## Independent cold observation and completed repeat

New writer-free `TestPurgeApprovedCleanupRealColdAudit` reuses the earlier
source-GC cold verifier with an explicit purge mode. It requires both exact
private reviews, complete purge receipt, original source identities and
original per-file seeds. It performs no SDK recovery or POST.

Actual result: **PASS 25.21s** test / **25.62s** host command, exit 0:

- Three final files / 184,021 bytes retain their original provider ID,
  length and SHA256; uncached ordinary reads and seed comparison pass.
- Four exact owned IDs are absent at their original paths and in Trash;
  attempted/completed records validate, pending=0, zero source references.
- A new kernel read-only FUSE mount reads all three complete files byte for
  byte; writable opens return EROFS. The same mount terminates gracefully.
- Namespace/manifests/queue/journal evidence digest is unchanged across
  the audit. Only the existing transfer ledger advances; local audit output
  is separate. Absence is bounded original-path/Trash observation, not a
  global account proof against independent move/restore.

Actual production `recover-completion-purge` then exited **0 in 33.06s**
without a writer or any mutation-approval flags. It reverified this completed
operation and all finals. The final transaction is **byte-identical** to the
pre-repeat complete receipt; no new purge request or quota rewrite occurred.

The unchanged 5-MB durable ledger was never reset:

| Boundary | Reserved payload bytes |
|---|---:|
| Before real plan | 3,798,168 |
| Plan complete | 3,982,189 |
| Purge and final reverification complete | 4,350,231 |
| Independent ordinary + kernel cold audit | 4,718,273 |
| Completed GET-only CLI repeat | 4,902,294 |

All three exact runtimes were stopped after confirming terminal helpers;
the cold FUSE mount was already unmounted. OOM=false, private tmpfs JWTs
discarded, original volume/evidence retained. Completed-recovery runtime
observed memory peak 17,637,376 bytes; this is not whole-pipeline endurance
or peak-memory acceptance. Private exact plans, IDs, receipts, raw results
and ledger snapshots stay in ignored `dist/` and the retained volume, not
in release artifacts. No further whole-final audit fits the remaining
97,706-byte allowance; a larger live cap still needs separate approval.

## Actual process-crash tests on a local provider

Added five real owned-child SIGKILL cuts, with the production SDK and a
verified test-CA HTTPS server restricted to loopback. There is no real token,
external network, production fault hook or TLS bypass. The parent confirms
the exact child signal/terminal state and old HTTP-handler termination
**before** establishing the recovery owner.

| Cut | Fresh writer-free outcome |
|---|---|
| Queue intent persisted, SDK not called | Remains blocked; no inference that replay is safe |
| POST received, unapplied, response withheld | Attempt/pending preserved; no POST on recovery |
| POST applied, response withheld | GET-only confirmation; resume sends untouched IDs only |
| SDK completion before queue confirmation | Durable completion recognized; no repeated ID |
| Queue complete before child return | Completed GET-only idempotence |

Five-cut race run passed **24.48s**; all purge tests passed **65.095s** and
vet passed. Every fixture also retains unrelated trash and unchanged final
bytes. Two initial **test-harness failures** are retained privately: wrong
plan-parent mode (18.567s) and an unread HTTP request body preventing peer
death observation in the unapplied case (27.366s). The fixes use the existing
0700 private-plan helper and bounded body drain. Production purge code did
not change after the reviewed CLI block.

The new pending-purge kernel test uses a writer-free adapter after an
applied-then-503 SDK result: RW mount is rejected; a RO kernel mount reads a
final and returns EROFS while preserving the exact SDK marker and fence.
It passed in 4.28s inside the final **full chunkfuse race/vet run, 289.602s**:
162 named tests/subtests passed, 25 gated skips, zero failures.
Only test sources changed after the preceding full root/rclone suites; no
production-code rebuild or mutation replay was needed for this acceptance.

## Limits and next work

This accepts healthy manual four-ID selective purge/quota and real final-only
cold reads, plus **offline** process-crash behavior. It does not accept an
actual real-provider purge SIGKILL, server-side restore/move race, arbitrary
trash contents or general-purpose production RW. Existing strict history
limits, conservative unsent-intent block and exclusive-owner contract remain.
Automatic GC/purge admission and durable events, ordinary user-facing final
layout, >100-MB tiers, resource/endurance and full release gates remain open.
The earlier bootstrap hang is retained; successful early-logger test audits
do not establish a production startup fix.
