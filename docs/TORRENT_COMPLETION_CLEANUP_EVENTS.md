# Durable completion-to-cleanup events — 2026-11-17

Subsequent checkpoint: a first opt-in exact-ID soft-delete consumer is now
implemented/offline-tested in [the owner cleanup report](TORRENT_COMPLETION_OWNER_CLEANUP.md).
Its new real fixture is prepared without deletion; wider automatic admission
and actual worker live acceptance remain open. Initial outbox-only statements
below record the earlier checkpoint.

P0-03 now has the **local durable outbox** needed to connect automatic
completion to cleanup. Normal completion publishes an immutable review event;
the worker repairs missing events from completed active/history records at
startup. This is `IMPLEMENTED/OFFLINE_TESTED` with a bounded real retained-queue
observation. **The cleanup consumer/admission policy is not implemented by
this block, so automatic cloud GC/purge remains disabled.** A completed queue
record or event never authorizes deletion or proves current cloud integrity.

## Commit order and replay

The completion worker keeps the existing independent torrent verification,
seals and bounded finalizer. After saving `State=complete`, it emits
`cleanup-event-<infohash>.json` under the original private queue flock:

1. The event binds queue identity, backend/scope/state, original infohash,
   canonical whole completed-job SHA256, entries/seals SHA256, file count
   and total final bytes. No timestamp makes duplicate delivery deterministic.
2. Temp 0600 + file fsync + exclusive link + directory fsync publish it.
   Existing exact events are not overwritten; matching content is re-synced
   after a possible lost fsync observation. Corrupt/foreign/symlink/oversize
   evidence is retained and stops publication.
3. Archive requires the event to be durable **before** unlinking the active
   completed record. The existing full history remains unchanged.
4. On RW worker startup, one bounded local scan reconciles completed active
   and historical jobs. It repairs the complete-save → event gap without a
   new Transmission callback or final upload. Bulk capacity accounting is
   scanned once under the queue flock, not once per historical job.

Kernel RO mounts do not start this worker or backfill events. Registered,
pending, verified and blocked jobs do not become cleanup events. An outbox
failure retains the complete job and stops the worker instead of a half-second
retry/log storm. Ordinary namespace I/O remains available; this local outbox
does not create a cloud writer or a mutation fence/permission.

Limits: **1088 events, 4 MiB total, 16 KiB per event**, plus a 4096-entry raw
queue-directory admission bound. Reaching either event count or bytes gives
backpressure, not deletion of receipts. There is no TTL/automatic evidence
removal. A legacy queue without an identity remains readable by status;
event publication never invents its identity. Mount the original namespace
with the upgraded binaries to establish/validate its queue binding first.

## Local commands

```sh
sberdisk-chunkfuse -action reconcile-cleanup-events \
  -completion-queue /private/original-queue
sberdisk-chunkfuse -action completion-status \
  -completion-queue /private/original-queue
```

Reconcile needs no cloud credentials, namespace writer, callback or mutation
approvals. The command's existing 10-second context may leave a partial but
durable batch on slow storage; rerunning it only repairs missing exact events.
The RW mount worker uses its own cancellable lifetime context at startup.
`completion-status` adds `cleanup_review_events`, `cleanup_event_bytes` and
their limits; it exposes counts only, not queue IDs/paths/metainfo or secrets.
These are local event counts, **not pending-delete counts**: a retained event
may refer to a job whose cleanup was already completed manually. A future
consumer must reconcile retained GC/purge receipts and never reselect those IDs.

## Validation

- Initial targeted race/vet passed in **3.750s**: actual completion emission,
  cross-file/empty-file layout, archive retention, concurrent duplicate replay,
  active/history startup gap repair, corrupt/foreign/symlink/oversize refusal
  and event-count backpressure.
- After bulk-scan/legacy/status/worker-stop review, full chunkfuse race/vet
  passed in **295.663s**, 172 named tests/subtests passed / 25 gated skips,
  zero failures. Existing kernel, stock-client, fairness, GC/purge and crash
  tests remained green. Root SDK/ChunkFS/rclone sources were unchanged.
- Additional targeted race/vet passed in **7.674s**, including independent
  byte-cap backpressure, actual owned-child SIGKILL before outbox publication
  and actual legacy-status CLI without recreating identity. The SIGKILL cut
  uses a metadata-only completed-job fixture: it proves local outbox recovery,
  not a new real-provider finalization/process-crash observation.
- Current CLI and opt-in real helper were separately compiled and vetted
  after adding that helper; no production sources changed after the full run.

Actual real retained-queue observation: **PASS 10.76s test / 11.19s host**, exit 0.
The current immutable CLI ran `reconcile-cleanup-events` twice on the original
single/multifile fixture after its approved GC/purge. Two exact completed-job
events appeared and stayed byte-identical. Original binding/jobs review digest
did not change; actual aggregate CLI status reported the two events safely.
A nil-writer SDK adapter then used verified-TLS metadata GETs to observe all
three original final provider IDs/sizes and four completed-owned-purge IDs
absent with valid completion evidence. No payload was read, no cloud mutation
or SDK recovery commit occurred. This does **not** refresh whole-file SHA proof.

The original ledger stayed **4,902,294/5,000,000 reserved bytes**, with metadata
operations advancing only its operation count. Exact runtime helper was
terminal before stop; OOM=false, observed cgroup peak 25,518,080 bytes, private
tmpfs JWT discarded. Private events/raw results/mapping/ledger remain in the
retained volume and ignored `dist/`, not release artifacts.

## Next acceptance

Implement a bounded owner-side cleanup consumer and explicit per-scope policy:
fresh independent ordinary-final integrity, current source-reader/dependency
admission, exact-ID ownership, retained uncertain-operation evidence, GET-only
reconciliation and untouched-only resume. Do not run the unmounted CLI against
the live owner or treat the event as a reviewed destructive plan. Integrate
completed manual GC/purge history without replay; preserve progress of other
torrents and shared budgets. New real destructive scopes/expanded payload
limits still require separate approval. Ordinary final layout, large/resource/
endurance and both full v1 release gates remain open.
