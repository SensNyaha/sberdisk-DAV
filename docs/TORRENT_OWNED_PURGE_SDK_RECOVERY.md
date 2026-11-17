# Owned selective-purge SDK recovery — 2026-11-17

Later checkpoint: [whole-list CLI and separately approved real four-ID
purge/quota/cold acceptance](TORRENT_COMPLETION_REAL_PURGE.md) are now recorded.
The initial SDK-only observations and limitations below remain historical.

P0-03 now has durable SDK reconciliation for one exact previously owned
trash ID. This is `IMPLEMENTED/OFFLINE_TESTED`; only the new read-only
inspection has real-provider observations. **No permanent-delete request
was sent.** The earlier four-ID soft-delete approval does not permit purge.
An unmounted purge planner/executor, fresh final/dependency preflight and
separately scoped irreversible consent remain required.

## Protocol

`SandboxWriter.PurgeTrashedOwned` keeps its existing single-ID
`POST /trash/files/delete` payload and explicit `allow` argument. It now:

1. Validates the exact original root/path/ID/size against the existing
   private pre-soft-delete ownership receipt. Refuses pending SDK operations,
   in-flight work and a restored active original ID; takes the writer's same
   path claim and GET-checks the exact trash entry/name/size.
2. Fsyncs the existing size-bound pending marker for
   `trash-permanent-v1:<original>:<id>`, then exclusively creates/fsyncs an
   immutable `.trash-purge-attempted` receipt before the one POST.
3. Retains evidence on transport/body/non-2xx/visibility uncertainty. A fresh
   writer refuses an existing attempt instead of sending again.
4. On GET-observed absence, fsyncs an immutable `.trash-purge-absent` receipt
   **before** retiring only this purge's pending marker. Ownership/attempt/
   completion receipts remain; future completed repeats only reverify.

The attempted receipt must use **O_EXCL**, not an idempotent "ensure".
A regression pauses owner A after its trash GET, lets owner B purge and
retire its marker, then resumes A. Without exclusive creation A can replay
POST using stale preflight. The final implementation refuses it and preserves
a late pending marker for GET-only reconciliation.

New `Client.InspectOwnedTrashPurge` uses only GET/local reads, without a
`SandboxWriter` or filesystem changes. New `Client.RecoverOwnedTrashPurge`
also has no writer or POST capability, but **does perform local durable
commits**: matching attempt + observed absence permits recording completion
and retiring only the exact intent. It never clears another upload/purge
marker. A legacy `trash-permanent-v1` purpose with a size-bound v2 pending
record can be upgraded; unknown/corrupt/unbounded legacy evidence remains
blocked. Missing trash without an attempt/pending record is not recoverable.

`ExpectedAbsent` means the ID was not observed at its original path or in
Trash over a GET interval. It is not proof of absence everywhere in the
account, route atomicity, server acknowledgement or reclaimed quota.
Callers must exclude external restore/move, hold exclusive namespace
ownership, verify finals/dependencies and confirm the earlier mutation
process/request is terminal before recovery. The SDK primitive cannot infer
those namespace/application guarantees. A different active ID at the old
path is reported and left untouched; reappearance of the original trash ID
blocks recovery/completed repeats.

New records are private regular files, bounded to **2,048 bytes**, with exact
version/phase/original digest/intent digest/ID/size and strict parsing.
Symlink/public/corrupt receipts fail closed. Records are not automatically
pruned; collection-level retention/resource policy remains P0-05 work.
This does not add a distributed SDK owner lock or power-loss acceptance.

## Offline validation

Network-none Docker runs use 2 CPU / 2 GiB and retained caches.

- Original completed-repeat regression **FAIL 0.048s**: the old primitive
  returned trash HTTP 404 instead of verifying a completed receipt.
- The initial recovery implementation's stale-owner regression **FAIL
  0.055s**; exclusive attempt creation fixed it. Focused race suite then
  **PASS 1.207s**. Later full-root tests include the additional completion-
  before-retirement and original-ID reappearance/new-active-ID cases.
- Full root race/vet PASS, including SDK **8.880s**, ChunkFS **25.950s**.
  Tests cover applied/absent 503 with fresh-writer no replay, read-only
  inspection, writer-free recovery, foreign quarantine, legacy exact intent,
  corrupt/symlink evidence, restored/changed ID metadata, source-vs-purge
  intent separation, completion-before-retirement crash-state fixtures and
  stale preflight across two SDK owners. These are mocked HTTP/fault-state
  tests, not actual process-kill or real permanent-delete acceptance.
- Dependent complete chunkfuse race PASS **190.076s**, **144 passed / 23 gated
  skips**, with current CLI, actual kernel/stock Transmission and explicit
  client-crash opt-in. Its original command was interrupted by user pause;
  the same surviving container was observed to finish and its JSON result
  was preserved. Vet was subsequently run separately with observed exit 0.
- Native rclone backend/backendrw/mockrw race/vet PASS **1.043s / 1.186s /
  1.068s**. The first interrupted auto-remove run had no delivered result;
  only these separately saved final results are claimed.

## Real GET-only observation

The new SDK inspector examined the four owned trash objects from
[approved source GC](TORRENT_COMPLETION_REAL_REVIEWED_GC.md). Original
state/queue/journal/ledger were mounted **read-only**; output used another
volume. The test transport refused every non-GET, nonofficial host and any
request beyond 64. No SDK writer, recovery commit, final payload download
or permanent-delete call existed in this helper.

Its retained private observation reports **4 objects / 262,144 bytes**,
**8 GET requests**, verified TLS, exact owned trash entries, no purge attempt/
completion/pending marker, three locally completed final-only manifests and
unchanged raw evidence including the original transfer ledger. This is a
candidate observation; **fresh cloud-final readback is explicitly false**.
It cannot authorize an irreversible execution.

The user paused while tool calls were returning. On resume, process
inventory showed the helper terminal and its completed observation file
present. That artifact was validated/exported; the original test exit/time
was not delivered, so no command-level live PASS/duration is inferred.
The exact idle runtime was stopped/OOM=false and tmpfs JWT discarded;
memory peak **18,022,400 bytes**, source/evidence volumes retained. No live
test was duplicated because its initial output was interrupted.

## Next

Build the whole-list purge plan/executor around completed GC receipts,
fresh ordinary-final IDs/SHA and all dependencies, durable per-plan fencing,
bounded metadata/quota probes and this SDK recovery. Prepare a concrete
private reviewed scope before requesting irreversible test approval. Keep
automatic GC/events/layout and full release gates open. The observed
selective endpoint is still **not exercised on the real provider**.

Code: [SDK purge](../pkg/sberdisk/trash_purge.go),
[recovery/records](../pkg/sberdisk/trash_purge_recovery.go),
[offline tests](../pkg/sberdisk/trash_purge_recovery_test.go),
[real read-only inspector](../pkg/sberdisk/trash_purge_review_live_test.go).
