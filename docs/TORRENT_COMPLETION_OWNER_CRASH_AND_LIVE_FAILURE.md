# Owner worker crash proof and retained live failure — 2026-11-17

Subsequent checkpoint: the same approved four-ID scope completed via
[explicit recovered startup and mounted consumer](TORRENT_COMPLETION_RECOVERED_STARTUP.md),
with independent cold proof and writer-free completed repeat. The failed
observations and earlier recovered/fenced state below remain historical;
the original execute error cause is still not established.

The exact four-ID soft-delete scope prepared in
[the owner cleanup report](TORRENT_COMPLETION_OWNER_CLEANUP.md) was **explicitly
approved by the user**. The new mounted worker's real acceptance nevertheless
**FAILED before any deletion attempt**. All sources/finals are retained.
The live failure is not converted into a successful test or evidence of
production readiness. Independent GET-only audits and separate local recovery
made progress; the underlying live execution error is not yet established.

Authorization persists for those same four IDs / 262,144 bytes, at most four
selective soft-delete POSTs, preserving the three finals. **No permanent purge
is authorized for this root. Do not ask for the same approval again.** Policy
SHA256 remains
`f20efef2ebebf782ffc99a8908c76e2f99916f2f55657759a135d7eb29871173`.
Private original root/IDs/plans/policy and approval/run records stay in ignored
`dist/` and the original retained Docker volume.

## Actual owned-process crash acceptance (offline)

New tests run the production completion loop/cleanup consumer in an owned
child process using the original locked namespace, transfer ledger and queue.
SDK HTTPS is pinned to the parent's loopback server with its trusted test CA;
external dials are refused, no actual token or TLS bypass exists.

The parent withholds the first selective soft-delete response in two cases:
request received but unapplied, or applied without response. Before killing
the exact child, it verifies the actual worker's durable event/policy/GC
admission and exactly one per-source intent. It waits for **SIGKILL terminal
confirmation and old HTTP-handler termination** before opening a new owner.

- New consumer refuses the unfinished transaction and sends no POST.
- Separate writer-free GET recovery sends no POST. Unapplied uncertainty
  retains the fence and source; it is never guessed safe to repeat.
- Applied uncertainty is confirmed by the exact ownership receipt and Trash
  observation. Separate resume sends only untouched IDs, then the original
  consumer adopts the completed transaction and processes the other job.
- Exactly five original mock sources receive one request each across the
  applied path; foreign trash and all final bytes remain intact. This is a
  namespace-owner process test, **not an actual real-provider/FUSE hard crash**.

Focused race/vet passed **8.163s** package / **7.13s** two-case test. Final
worker/kernel/consent/crash race/vet before diagnostics passed **26.359s**,
10 named passes / 3 gated skips. After safe diagnostic changes, cleanup
race/vet passed **21.751s**; full chunkfuse race/vet passed **259.953s**,
**187 named tests/subtests passed / 30 skips**, zero failures. The later gated
GET-recovery helper was separately compiled/vetted and actually run below;
production sources did not change after that full run.

## Live attempts and preserved state

All attempts used verified TLS, 2 CPU / 2 GiB, immutable artifacts, original
data volume and original 5-MB ledger. No uncertain POST was replayed.

1. **First helper FAIL 20.72s / host20.94s.** Its five-second mount-readiness
   observation expired around actual CLI startup; the helper initially could
   not confirm child exit. Later exact runtime inspection found the child
   zombie/terminal, no mount, GC transactions=0, owned-delete receipts=0.
   Log/ledger were saved and runtime stopped. No replacement was launched
   until termination/no-effects evidence was obtained. The failed attempt
   reserved 49,003 payload bytes during review, without deletion.
2. **Readiness-fixed FAIL 607.21s / host607.50s.** Helper first GET-verified all
   four approved source identities and observed the same CLI/mount with a
   longer deadline. The worker explicitly stopped but the old helper kept
   waiting. GC tx=0/ownership receipts=0, all sources retained. It eventually
   closed descriptors, unmounted and confirmed the CLI terminal. This timeout
   is a retained failure, not proof of a provider request continuing to run.
3. **Diagnostic FAIL 70.86s / host71.17s.** The same approved scope was tried
   only after prior owners were terminal and independent source evidence
   below passed. The new helper reacts to the worker's explicit stop and
   preserves separate logs. Safe diagnostics reported `stage=execute,
   cause=other`; one **prepared GC transaction with attempts={}** and its
   admitted owner intent remained. SDK owned-delete receipts=0, pending=0.
   The same owner exited gracefully; no source was deleted. The cause of
   this original error remains unproven; it is not attributed to corruption,
   TLS, or the same cause as the preceding failure without evidence.

All exact runtimes were stopped after terminal observations, OOM=false,
private tmpfs JWTs discarded. Snapshots of state/queue/journal, failed output,
exact artifacts and ledger remain private. A transient automatic-review HTTP
403 prevented one read-only Docker observation before execution; subsequent
approved observations succeeded. That review failure did not restart a test
or authorize any cloud request.

## Independent real GET observations and recovery

After the second failure, a **nil-writer** SDK adapter downloaded each of the
four still-active original sources using the same existing ledger:
**PASS 16.51s / host16.94s**, all exact IDs/sizes/SHA256 match the approved plan.
A local metadata snapshot also proved all current manifest source hashes and
final hashes/sizes match. This is positive integrity evidence at that boundary;
it does not rule out a transient failed response in an earlier attempt.

After the third owner's termination, a separate nil-writer SDK/namespace
review helper accepted only the exact prepared transaction with **zero
attempts** and the original policy. Production GET-only GC recovery
**PASS 15.33s / host15.66s** reverified the transaction's finals, dispatched no
source removal, and durably changed the local phase to **recovered**. The
fence and all source refs remain. No history/intent was deleted. This is not
completion or permission to ignore the fence.

| Boundary | Original reserved bytes / 5,000,000 |
|---|---:|
| Write-only preparation | 1,784,660 |
| First failed helper/CLI observation | 1,833,663 |
| Second failed worker | 1,948,202 |
| Independent four-source SHA GET audit | 2,210,346 |
| Diagnostic worker stop, prepared attempts=0 | 2,700,530 |
| Separate GET-only recovery, phase=recovered | **2,814,550** |

No ledger reset, cloud write, soft-delete or purge occurred during the audits.
The four original source requests remain unconsumed under the same approval.

## Diagnostic changes and next work

The worker now wraps failures with fixed phase labels and preserves the
original `errors.Is/As` chain. Object review adds fixed source/final and
metadata-before/payload/integrity/metadata-after/identity labels. Only fixed
allowlisted labels/causes are logged, including EOF/unexpected EOF; no raw
Error(), URL, path, ID, hash, policy content or credential is emitted. Privacy
regressions use secret-looking errors/stages and verify they do not escape.
This improves future diagnosis; it does not retrospectively identify the
original `cause=other` error or change retry/cleanup behavior.

The live helper now observes the **same** process for up to 60s during startup,
GET-checks the exact original active IDs before any owner launch, and fails
promptly when the worker explicitly stops. Unique exclusive logs preserve
earlier evidence. The source-audit and zero-attempt GET-recovery helpers have
no SDK writer and never invoke the cleanup consumer.

Current next action: inspect/reuse the retained recovered transaction and
original policy under exclusive ownership, with explicit untouched-only
resume semantics and fresh proof. Do not rerun the new-job-only worker to
guess an outcome, clear its fence, rebuild the fixture or replay POST. Actual
mounted-worker live acceptance, restart integration, finer admission/fairness,
dynamic policy, automatic purge and both full release gates remain open.
