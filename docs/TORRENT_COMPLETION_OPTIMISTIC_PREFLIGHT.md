# Owner cleanup optimistic GET preflight — 2026-11-17

New source-GC jobs now release the namespace mutation admission during their
initial independent cloud proof. This is a bounded improvement to P0-03;
**the admitted GC transaction still holds the global mutation lock**. It is
not scoped-transaction fairness, dynamic cleanup policy, automatic purge or
production acceptance.

The owner captures the complete local namespace/queue/dependency observation
under `ioMu`, including live/tombstoned volume ownership and selected clean
completion seals. Only detached plan values cross the cloud GET phase. Final
and source bytes still use the uncached, shared network/transfer budgets,
metadata-before/after identity checks and whole-object SHA256 verification.
No namespace pointer, queue flock or namespace mutation lock is retained by
this initial network phase.

After GET, the owner reacquires admission and compares the **whole** queue,
namespace and volume manifest snapshots. It checks again when entering the
existing executor, and the queue compares its digest atomically at durable
transaction admission. A producer can race `ioMu` because it has a separate
flock; a changed digest at that boundary is also deferred before binding
upgrade, GC tx/fence or source-delete intent.

A changed observation is discarded, never implicitly rebased. The consumer
remains active and schedules a fresh proof after per-job exponential backoff
(1, 2, 4, ... seconds, capped at one minute). Backoff never sleeps inside the
owner loop; other allowed jobs remain eligible. This in-memory map is bounded
by the existing at-most-64-job exact-ID policy. Persistent transfer accounting
is unchanged across restart; there is no new payload allowance or counter reset.

Stable observations reuse their independently proven objects after local
revalidation instead of performing another full network review inside the
pre-admission callback. The executor's **post-intent** independent final/source
proof, expected provider-ID deletion, owned-Trash confirmation and source-ref
retirement remain unchanged. These steps retain `ioMu`. A failed proof after
admission retains the transaction/fence and freezes namespace mutations, as
before. Complete/recovered transaction paths also keep the prior admission
and separate GET-only recovery rules. No persisted schema, CLI approval flag
or compatibility protocol changed.

Offline evidence includes a controlled pause before the independent final
payload read while the same owner permits another file's write/fsync, a new
file, and a producer's register/enqueue. The kernel variant performs actual
FUSE write/fsync/read while that proof is paused. Completed targets remain
sealed. Changed snapshots leave no GC tx/admission intent/POST or poison;
the next eligible attempt performs fresh proofs and completes exact source GC.
Cancellation, a namespace edit after successful proof, the producer race at
transaction admission and bounded backoff are covered too. Existing unknown
delete/SIGKILL/recovery/cold-mount regressions remain required.

Full chunkfuse `go test -race -count=1` with kernel FUSE and network disabled:
**PASS 274.210s, 209 named passes / 34 gated skips, no failed tests/race**.
`go vet ./...` passed. The focused worker/planner/recovery/kernel suite passed
in 64.769s before the final admission-race regression was added; that regression
is included in the full-suite result above.

The first real writer-free helper **FAILED in 5.08s** at its inherited local
mock's five-second readiness barrier, before a final payload read. Its original
immutable helper/log/result are retained privately. The persistent ledger
remained **4,582,966/5,000,000 bytes**. After the helper was terminal, its idle
runtime was stopped, OOM=false, observed cgroup peak 16,248,832 bytes, credential
tmpfs discarded. This is a test waiting error, not a provider/TLS/authentication
diagnosis. The revised live helper waits on the same process for up to one
minute for metadata traversal, then explicitly cancels/drains on timeout;
its separate artifact passed vet/build. Production code did not change after
the full race suite. The original FAIL is not overwritten by that correction.

Revised helper **PASS 17.54s / host18.06s, exit0** on the original completed
owner fixture, verified TLS, **nil SDK writer**. Both jobs' three retained
finals matched the original provider IDs/sizes/whole-file SHA256. A controlled
barrier before the first final payload read proved `ioMu.TryLock` and queue
review could proceed; it is not an injected live HTTP stall or a live torrent
write. The kernel write/producer-progress evidence above uses the offline
verified-CA SDK fixture. This live check covers the new production optimistic
planner on actual local state and cloud objects, not a fresh automatic GC job.

The complete durable state/queue/journal digest was unchanged (excluding the
explicitly charged transfer ledger and lock files). Exactly **184,021 bytes**
were reserved, ledger **4,766,987/5,000,000**, **233,013 bytes remaining**.
No source GET, SDK writer, upload, delete, purge or new cleanup approval was
used. All four previously approved sources stay in Trash and all three finals
remain. This root has no purge authorization. The same helper terminated;
its idle runtime was stopped, OOM=false, observed peak 20,623,360 bytes, private
JWT tmpfs discarded. Both failed and successful immutable artifacts and
redacted observations remain in ignored `dist/owner-optimistic-*` files.

Remaining limits: sustained unrelated writes can repeatedly invalidate the
whole-list observation and delay cleanup or consume its finite proof budget.
Backoff limits retry frequency, not total needed traffic. The worker still
serializes completion processing while it awaits proof, and admitted cleanup
still blocks unrelated writes/callbacks. A future finer admission protocol
must also scope the conservative SDK pending-upload guard: current pending
journal evidence stops the consumer even before a GC tx exists; it is not
treated as a harmless stale snapshot or automatically cleared.
It must explicitly change durable snapshot/recovery and queue fence semantics;
simply unlocking the current transaction would invalidate its recovery proof.
Fresh dynamic end-to-end lifecycle, real-provider failure matrix, quota
reclamation automation, large/endurance and both full v1 release gates remain
open. The earlier [unexplained execute failures](TORRENT_COMPLETION_OWNER_CRASH_AND_LIVE_FAILURE.md)
remain retained; this refactor does not identify their cause.
