# Experimental owner-side completed-torrent cleanup — 2026-11-17

Subsequent checkpoint: the new four-ID scope was explicitly approved, but
live worker attempts failed before deletion. Actual offline worker SIGKILL
tests, safe diagnostics, positive real source GET audit and retained
zero-attempt GET-only recovery are recorded in
[the current report](TORRENT_COMPLETION_OWNER_CRASH_AND_LIVE_FAILURE.md).
Its approval persists; initial preparation-only statements below are historical.

P0-03 now has a first **mounted owner-side soft-delete consumer** of the
durable cleanup outbox. It is opt-in and accepts an exact reviewed source-ID
allowlist, not a wildcard scope. Implementation/SDK HTTPS/kernel tests pass;
**the new worker has not yet deleted anything on the real provider**. A new
real stock-client fixture and concrete four-ID policy are prepared for
separate destructive consent. This is not general automatic lifecycle or
production acceptance.

## Admission and transaction reuse

`-completion-cleanup-policy` is a private canonical JSON object with
`Version=1`, `Mode=exact-owned-soft-delete` and `Plans` containing existing
completed-job GC plans. The policy binds original queue ID/state/backend/
scope, job infohash, final identities/SHA and each source key/provider ID/
size/SHA. Its exact raw/canonical SHA256 is supplied separately. At most
64 jobs, 128 finals and 4096 distinct sources fit a 4-MiB file. The mode
does not authorize permanent purge.

On an RW `-backend sberdisk -multi` mount, the policy and original queue
must match the locked namespace. The CLI also requires the existing
`-approve-chunk-delete -approve-live-cleanup` flags; live mounting retains
its `-approve-live-writes` requirement. A hash alone is not consent. The
cleanup flags cannot be combined with RO/other actions or purge consent.
Without a policy, the existing mounts retain all source objects.

The completion loop invokes the consumer after completion/archive work:

1. Load the immutable event and compare it to the exact current complete
   job/seals and queue identity. Missing events wait; corrupted/foreign
   evidence stops the consumer, without a retry storm.
2. Under the **existing owner's namespace mutation admission**, run the
   same uncached final/source/dependency planner. Compare exact targets
   with the allowlist while allowing unrelated old review timestamps and
   global metadata snapshots to be replaced by a fresh review.
3. Reuse the existing exact-ID source-GC executor. Its normal unmounted
   entry point is unchanged; a new admitted-review entry point avoids
   recursively taking the owner's mutex. No second namespace owner or
   subprocess cleanup CLI opens the mounted state.
4. Persist the normal GC transaction/fence, then an immutable local
   `cleanup-gc-intent-<hash>.json` binding event digest, policy SHA and GC
   plan SHA **before** source pruning/POST. The existing SDK/Volume intents,
   ownership receipts, exact Trash proof and source-ref retirement apply.
5. Only a complete GC writes `cleanup-gc-result-<hash>.json`. Receipts and
   policy/event evidence are retained. On restart, a matching prior complete
   manual GC, including sources subsequently purged, is adopted by target
   identity and final verification without another soft-delete POST.

Proof reads use a new uncached NetworkStore over the original store/transfer
ledger and the mount's shared network budget. There is no cache-based
existence inference or transfer reset. Existing external snapshot pins still
block Volume GC before pruning. The policy never authorizes a source ID that
was not in its reviewed plans; a stale target refuses before POST.

## Failure and operational limits

The consumer sends only first soft-delete requests. Any unknown/error result
stops it. If a transaction/fence remains, the live owner also poisons namespace
mutations **before releasing admission**, preserving the whole-namespace
snapshot needed by recovery. Existing final read operations still work.
New producers are fenced by the durable queue protocol. The old owner must
terminate before separate unmounted GET-only recovery/untouched-only resume;
the worker does not automatically clear or replay an intent. A recovered
matching complete transaction can then be adopted by the next owner. An
unsent-looking window is not guessed safe.

This initial mode holds **global mutation admission across review and GC**.
Other torrents' writes/metadata changes and completion processing may wait;
same-volume reads may wait for its Volume lock during GC. It does not prove
fairness/continuous progress during cleanup. Current exact-ID policies are
normally prepared after finalization; wildcard automatic cleanup of newly
uploaded unknown IDs is not supported. These are material remaining P0-01/03
gaps, not the final desired user workflow. Purge automation is also absent.

Keep the original private policy/plans/events/intents/GC receipts/ledger.
Use the existing GC recovery commands with the exact retained transaction
plan. Do not remove a fence or rerun the mounted worker to guess whether an
unknown POST was sent. A failure before any transaction/POST stops only the
consumer and leaves ordinary namespace progress available.

## Validation

- Existing GC focused race/vet passed **13.493s** after the admitted-review
  refactor. Manual GC entry points retain their fresh whole-plan comparison.
- All cleanup-focused tests passed race/vet **27.014s**; strengthened actual
  worker-completion/restart checks passed **15.934s**. Tests cover exact-ID
  automatic SDK soft-delete, cold writer-free reopen/idempotence, adoption
  of already-purged manual GC, applied/unapplied 503, mutation freeze,
  restart refusal without replay, stale policy and actual CLI consent refusal.
- Full chunkfuse race/vet passed **256.001s**, **183 named tests/subtests
  passed / 26 gated skips**, zero failures. Kernel worker cleanup passed
  **4.01s**: five 4-KiB mock sources, two files, open descriptors retain final
  bytes, sealed writes return EROFS, graceful unmount and cold RO remount.
  Existing stock-client, GC/purge crash and outbox tests also passed.
- A subsequently added opt-in live-worker helper compiles/vets but remains
  gated, unexecuted without new consent. Production policy decoder reviewed
  the concrete real four-ID policy **without SDK/network**: race PASS 1.032s.
  An initial local harness used a wrong expected SHA and was refused (0.023s);
  the corrected harness derives SHA from file and installs Linux mode 0600.
  No production source changed after the full run.

## New real write-only preparation

A unique disposable root/volume was created using the existing normal-path
stock Transmission single/multifile harness, current immutable CLI and
verified TLS. **PASS 134.88s test / 135.05s host, exit 0**:

- True stock-client download into real SDK/FUSE, independent automatic final
  proof, same open-FD reading/EROFS, cold remount and three ordinary finals
  totaling **184,021 bytes**.
- Exactly four retained **64-KiB** sources / **262,144 bytes**, two current
  actual-CLI GET-only GC plans and their private exact-ID policy. No delete
  or purge approval/request was supplied; sources/finals/evidence retained.
- New independent ledger **1,784,660/5,000,000** (per-file cap 1 MiB), no reset.
  The older completed-purge fixture stays at its own existing cap/ledger.
- Helper and stock clients terminal, kernel mount removed before exact idle
  runtime stop. OOM=false, cgroup peak **37,277,696 bytes**, tmpfs JWT discarded.

Concrete policy SHA256:
`f20efef2ebebf782ffc99a8908c76e2f99916f2f55657759a135d7eb29871173`.
Private exact root/IDs/paths, plans, policy/review, runtime mapping, results and
ledger are in ignored `dist/` and the retained Docker volume. They are not
release artifacts. The new live-worker acceptance needs **separate consent
for these four source soft-deletes**, at most four POSTs, no purge, preserving
all three finals. Earlier approvals applied to another already-completed root.

After that acceptance: independent ordinary/final-only cold proof, unknown
owner-crash cuts, source-reader/resource/fairness acceptance, finer admission,
bounded dynamic policy and automatic purge remain. Ordinary cloud final
layout, large workloads, auth/topology and both full release gates stay open.
