# Explicit GET-recovered owner startup resume — 2026-11-17

The owner-side cleanup mode now supports **explicit startup continuation of
one matching GET-recovered GC transaction**. It does not recover an unknown
POST itself. The normal default still refuses unfinished GC, and the earlier
[real failures/evidence](TORRENT_COMPLETION_OWNER_CRASH_AND_LIVE_FAILURE.md)
remain retained. This is not general production/failure-matrix acceptance.

Add `-completion-cleanup-resume-recovered` to an already authorized live RW
multi mount with its original private policy/SHA, queue/state/sandbox/journal,
and existing chunk/live cleanup approvals. The original policy bytes and
exact target ID/size/SHA allowlist do not change. The flag without that policy
and those approvals is refused before SDK creation. No purge is enabled.

Before exposing FUSE, the original locked owner:

1. Validates the whole local unfinished transaction set and purge fences.
   There may be **at most one** unfinished source-GC transaction. It must be
   `recovered`, exactly match one allowed job, and contain no `intent` or
   unknown attempt: every recorded attempt must already be `confirmed` by
   the separate GET-only recovery. Zero attempts is allowed.
2. Requires its matching immutable event/job and durable admission binding
   to the **same exact policy SHA**, GC plan SHA and event digest. Missing,
   foreign or altered admission blocks the continuation. An existing active
   fence must belong to this transaction; a missing small marker cannot
   hide an unfinished receipt and is reinstated through the normal protocol.
3. Reuses the normal untouched-only GC resume. Namespace/queue/manifests,
   final identities/integrity and remaining source identities/integrity are
   checked again. The existing SDK cleanup quarantine applies. Confirmed
   source requests are never dispatched again; untouched keys receive their
   first POST only after the normal durable per-source intent.
4. Completes the original transaction, records owner completion and retires
   only its own active fence. Only then is the kernel mount exposed. Other
   not-yet-cleaned jobs run through the normal mounted consumer afterward.

Failure leaves the original evidence and fence. No retry loop, synthetic
completion, blanket marker deletion or new provider consistency assumption
was added. Startup has its own ten-minute context; a live test observer waits
on the **same** child through that startup instead of applying the normal
short mount-only readiness window. Until startup finishes there is no FUSE
mount, so no client write can invalidate the retained recovery snapshot.

This is an explicitly requested continuation under the same exact-ID cleanup
authorization. It is not automatic consent for future unknown source IDs,
other roots or permanent purge. The mount still holds global mutation
admission during normal cleanup; finer admission/fairness and dynamic bounded
policies remain open.

## Validation

Targeted actual SDK HTTPS/kernel race/vet passed **29.739s**. Fixtures drive
the real worker into a retained failure, then perform production separate
nil-writer GET recovery before testing this new mode:

- A zero-attempt pre-dispatch failure resumes every original source once.
- An applied-then-503 request is first GET-confirmed; startup skips that
  confirmed ID and sends only untouched IDs, then handles the other job.
- Flag off, unrecovered phase, remaining intent, missing admission, changed
  policy SHA, foreign active fence, second transaction, purge fence and
  unrelated SDK pending marker all refuse before any new source POST.
- Kernel recovered-startup test PASS **4.17s**: resume before mount, normal
  worker afterward, final reads through open descriptors, EROFS and cold RO
  remount. The preexisting mock final bytes and foreign trash remain intact.

Full chunkfuse race/vet passed **288.511s**, 201 named tests/subtests passed /
31 gated skips, zero failures. An additional actual-CLI no-policy/no-approval
refusal test passed race in **2.924s** after that full suite; production sources
were unchanged. Immutable current CLI/helper artifacts were built and vetted.
The bounded real retained-scope observations follow; a local passing fixture
alone does not establish live acceptance.

## Actual retained-scope continuation and cold proof

Under the **same earlier explicit four-ID soft-delete consent**, the immutable
current CLI ran on the original retained volume/queue/policy and 5-MB ledger.
Policy SHA stayed
`f20efef2ebebf782ffc99a8908c76e2f99916f2f55657759a135d7eb29871173`.
All prior owners were confirmed terminal/stopped; the test first GET-verified
that all four original source IDs/sizes were still active. No new disposable
scope, ledger reset, broader deletion approval or permanent purge was used.

**Actual CLI/worker test PASS 83.44s / host83.70s, exit0**:

- The recovered multifile transaction with zero old attempts resumed **before
  FUSE exposure**: two sources were soft-deleted once and its original tx
  completed. This part does not claim a descriptor existed before that GC.
- The mount then opened and the normal consumer completed the single-file
  job, deleting its two exact sources. Descriptors opened on this mount read
  all three ordinary finals byte-for-byte; sealed writes returned EROFS.
- Both retained GC transactions are complete, four total attempts confirmed,
  two owner completion receipts, SDK pending=0 and no active source-GC/purge
  fence. Four exact `.trash-owned` receipts remain; **no purge receipt**.
- The actual owner unmounted/exited gracefully. Its runtime was stopped only
  after terminal observation, OOM=false, observed cgroup peak 39,632,896 bytes,
  private tmpfs JWT discarded. This is a small controlled fixture, not a
  general startup/latency/resource guarantee.

A separate **nil-writer** process reused the independent original GC reviews
and original seeds, observed the three original final IDs/lengths/whole-file
SHA256 and four exact owned source IDs in Trash, source refs=0, then opened
a new **kernel RO** mount. All three cold files matched byte-for-byte;
writable opens returned EROFS. Durable namespace/manifests/queue/journal
evidence digest stayed unchanged. **PASS 23.34s / host23.61s, exit0**.

A third nil-writer process ran the completion consumer on the **already
complete** jobs. It reverified ordinary finals and adopted their retained
completion receipts: **PASS 16.67s / host16.94s, exit0**, no source POST or
new policy admission. Queue proof was byte-identical across all 12 non-hidden
files, independently compared on the host; the audit also verified the full
durable evidence digest. This completed-repeat helper was separately compiled
and vetted after the full suite; production sources did not change.

| Boundary | Original reserved bytes / 5,000,000 |
|---|---:|
| Retained GET recovery before explicit startup | 2,814,550 |
| Actual startup resume + mounted worker + FD reads | 4,030,903 |
| Independent ordinary + kernel cold audit | 4,398,945 |
| Completed writer-free consumer repeat | **4,582,966** |

All three exact runtimes ended/stopped with OOM=false and their private tmpfs
credentials discarded; the cold mount was unmounted before stop. Sources
are now in Trash and the original finals/receipts/ledger remain. Soft-delete
does not establish freed quota. **Permanent purge for this root is not
authorized**. The remaining payload allowance is 417,034 bytes; do not reset
the ledger or silently enlarge it. Exact private plans/IDs, output, approval,
run mappings and audit artifacts remain ignored in `dist/` and the original
volume, not release artifacts.

## Meaning and remaining acceptance

This proves bounded real **recovered startup → mount → owner consumer →
final-only cold read → completed idempotence** with exact approved IDs.
It does not prove a fresh dynamic automatic policy, general mounted-worker
fairness, actual provider/FUSE hard-crash recovery, automatic purge or full
v1 readiness. Startup recovery and normal mounted work are distinguished
above. The earlier `cause=other` execute error is **still not explained**;
neither the separate successful GET recovery nor this successful continuation
retrospectively fixes or erases those failed observations. All independent
integrity and no-replay checks remain in force.
