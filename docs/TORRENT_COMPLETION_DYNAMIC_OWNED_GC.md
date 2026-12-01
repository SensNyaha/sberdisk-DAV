# Bounded automatic GC of owned torrent sources — 2026-11-18

Follow-up: [scoped owner purge](TORRENT_COMPLETION_OWNER_PURGE.md) now adds
separate irreversible policy/caps and actual production CLI quota/cold proof.
The checkpoint below remains the original GC-only acceptance, with its
original ledger values and limits.

## Explicit large-source policy (2026-11-28)

Version 4 with Mode `owned-soft-delete-scoped-large` explicitly opts into
up to 16 GiB of cumulative owned source bytes. The actual reviewed policy
must still set its concrete MaxJobs, MaxSourceObjects and MaxSourceBytes;
the 64-job / 4096-reference ceilings, ownership receipts, final SHA proofs,
live reference guards, transfer ledger and unknown-POST fences remain.
Version 3 retains its 1000000000-byte ceiling. Mixed version/mode pairs are
rejected. A new format cannot silently replace an existing policy ledger;
old binaries reject it. The policy itself never grants permission to delete.

Mounted version-4 jobs have separate two-hour proof and serial deletion
windows under the same owner cancellation. The worker stops starting
source deletions five minutes before the effective serial deadline.
Recovered startup has a two-hour overall deadline. Legacy jobs retain
ten minutes. The existing recovery fence preserves unknown POSTs and
requires GET recovery before explicit resume.
See [phase boundaries and regression evidence](LARGE_AUTOMATIC_LIFECYCLE.md#separate-deadlines-for-mounted-large-gc).
See [large purge format](TORRENT_COMPLETION_OWNER_PURGE.md#explicit-large-source-policy-2026-11-28).
The small loopback lifecycle validates this format and durable no-replay
semantics; it does not stand in for the separate large real-provider gate.

## Original version-3 checkpoint


Version-3 `owned-soft-delete-scoped` policy selects future completed jobs from
the original queue, rather than requiring an operator to enumerate provider
IDs in advance. This is experimental source **soft-delete** only. Automatic
purge/quota reclaim, policy rotation, general fairness and production remain
open. Version-1 global and version-2 exact scoped policies remain supported.

The private canonical policy uses the existing exact SHA/approval flags:

```json
{
  "Version": 3,
  "Mode": "owned-soft-delete-scoped",
  "Plans": null,
  "Owned": {
    "State": "/private/original-state",
    "Queue": "/private/original-queue",
    "Scope": "/_go_sberdisk_rwtest_example12345678",
    "QueueID": "0123456789abcdef0123456789abcdef",
    "MaxJobs": 2,
    "MaxSourceObjects": 8,
    "MaxSourceBytes": 524288
  }
}
```

Use the original namespace/queue identity and canonical `cleanupPolicyBytes`
encoding, including final newline, then its SHA-256. Mount still requires live
RW multi-file SberDisk sandbox mode, the original queue, private journal and
separate chunk-delete/live-cleanup approvals. Purge approval is forbidden for
this mode. The ordinary rclone backend remains read-only.

Limits are cumulative for the persisted policy's lifetime: 1..64 jobs,
1..4096 source objects, 1..1,000,000,000 source bytes (parser ceilings, **not new
live-test authority**). Existing transfer/staging/object limits still apply.
A single bounded private queue ledger, `cleanup-owned-policy.json`, stores the
complete policy and each original event/review/target reservation. The ledger
is limited to 4 MiB. A reservation is durable BEFORE a GC tx or source intent;
even a subsequent stale queue observation does not refund it. A later fresh
review must match its exact original target identities. Restart retains the
reservations; a changed policy cannot silently reset them. Capacity exhaustion
keeps sources and permits other completion work. There is no policy rotation,
record pruning or automatic quota reclamation in this block.

Queue GCProtocol=3 and OwnedCleanupProtocol=1 are durable before exposing
the dynamic worker. The new strict JSON field also makes old no-mount
producers refuse; the numeric GCProtocol range check alone was insufficient. New owners retain it even without a
cleanup worker. A valid ledger persisted just before the capability-write
crash can finish the monotonic upgrade; protocol3 without its ledger fails
closed. A transaction's OwnedPolicySHA256 binds its source effects to the
reservation. Missing reservations for such transactions, changed policy,
foreign queue/state/root, corruption or lost authority block further effects.

For a new completed event, local capture still checks the entire namespace,
physical manifests, queue, seals and live/tombstoned source dependencies.
Source metadata identifies which private UploadOwned receipt to read BEFORE
expensive payload GETs. Missing historical origin skips the job without payload
reads or adoption. Every eligible source then needs independent current
ID/size/whole SHA proof, and every final needs independent ID/size/whole SHA
proof. Reacquiring namespace admission revalidates the whole observation and
local origins before reservation/admission. Source-origin receipts alone do
not authorize deletion. Old manually handled GC jobs are not adopted as new
dynamic authority.

The admitted transaction reuses scoped protocol2 seals/route/reference
protection and releases namespace admission for disjoint producers. Before
each exact source delete intent, it rechecks the persisted policy reservation
and that source's original private ID/size/SHA receipt. The SDK retains its
global conservative quarantine. Every attempted POST is durable first; unknown
outcomes stop the worker and are never retried automatically. Separate
unmounted writer-free GET recovery and explicit same-policy recovered startup
can resume only untouched sources, within the original lifetime reservation.
Completed repeats verify finals and do not replay source mutations.

Offline validation:

- Final full chunkfuse race suite PASS329.036s / host336.67s, 265 named passes /
  38 gated skips; vet, production CLI and immutable helper build PASS.
- Future-job stock Transmission/kernel/final/dynamic-GC/cold RO acceptance;
  actual mounted production cleanup entry point; lifetime caps across restart;
  missing legacy origin without payload/adoption; missing/corrupt/changed
  policy/origins/reservations; post-admission dispatch rechecks; unknown delete
  response with separate writer-free recovery and untouched-only resume.
- Actual owned child SIGKILL at applied/unapplied held source requests with
  durable unrelated producer progress; recovery sends no POST, an unapplied
  unknown remains blocked. These are verified-loopback HTTPS tests, not real
  provider mid-request crash acceptance.
- Actual pre-owned CLI refuses the new strict capability, accepts its supported
  protocol2 control, and refuses again after the same ledger restores the
  capability. Original exact v1/v2 policy tests and their crash/fence coverage
  remain in the full suite.

An initial dynamic crash harness reused an exact-plan waiter that returned
immediately for zero prelisted plans; the corrected test drives the same
owner until actual dynamic results exist. An initial full run found that old
no-mount producers ignored a numeric GCProtocol range change; the additional
strict OwnedCleanupProtocol field fixed that case. Both failures and their
original logs remain ignored in dist; the final complete suite passed after
these fixes. No real-provider mutation was attempted by the failed offline
runs.

The real-provider action is bounded to one future 4-KiB stock torrent, one
64-KiB owned source soft-delete and retained finals/unrelated sources. It uses
the existing original root26cb transfer ledger at 4,068,135/5,000,000 without
reset and authorizes no purge. Real verified-TLS acceptance **PASS53.74s / host54.00s**. The policy was
persisted with an empty admission list before the torrent hash/source ID
existed. Stock Transmission downloaded the new 4096-byte torrent through the
same RW kernel mount and its actual current producer CLI enqueued completion.
The owner verified/published its ordinary final and automatically selected and
soft-deleted exactly one new 65536-byte source. One dynamic admission, one
complete scoped tx and one confirmed attempt bind that source to the policy;
no active GC/purge fence or SDK pending remained.

A fresh nil-writer adapter checked the new final's independent API ID/whole
SHA and exact owned source in Trash. It read six files through a cold kernel
RO mount/EROFS checks: the three original finals, the preceding 4-KiB final,
the new dynamic final and the source-backed canary. All four old final IDs
matched before/after their cold whole-SHA reads. Both unrelated source IDs,
keys and manifest SHA references were unchanged; the old retained source also
received a fresh whole-block GET, and the canary's cold source read validated
its whole immutable block against its original manifest. Five ordinary finals,
two active source references and five Trash sources now remain. No purge or
quota-reclamation claim. Existing completed soft-delete actions were not
replayed.

The original ledger advanced **4,068,135 → 4,739,580/5,000,000**, no reset.
The same helper/stock client terminated, kernel mount was absent (exit32),
exact idle runtime stopped/OOM=false, peak32,854,016 bytes; tmpfs JWT discarded.
Policy/action/helper/CLI hashes and exact IDs are retained privately in ignored
`dist/owned-policy-live-*`; the action is consumed and must not be rerun.
One-job capacity is spent; source preservation beyond that cap is intentional.

A separate **nil-writer completed consumer PASS12.46s / host12.77s** loaded
the same persisted policy and spent reservation after restart. It read exactly
4096 bytes, reverified the new final and confirmed the entire state/queue/
journal evidence digest unchanged (transfer ledger and hidden locks excluded).
Host independently compared **20 queue and 7 journal files byte-for-byte**.
No SDK writer, new source mutation, reservation reset or proof rewrite. Current
original ledger **4,743,676/5,000,000**, **256,324 remaining**, AttemptedOps185.
The exact idle runtime stopped/OOM=false, peak19,992,576 bytes; tmpfs JWT
discarded. Private evidence: `dist/owned-completed-repeat-*`.

The full suite preceded a test-helper-only extension that enables this
GET-only repeat for version3; its subsequent vet/build and actual real repeat
passed. No production code changed after the final full race suite.

This closes the bounded future-job automatic **soft-delete** step only. It
does not prove automatic purge/quota reclamation, lifetime policy rotation,
large/endurance workloads, arbitrary producer fairness, real-provider dynamic
GC mid-POST crashes or full production acceptance. The one-job policy is spent;
never rerun its mutating actor or remove ledger/history to obtain capacity.
Next P0-03 work: bounded automatic owned purge using these durable receipts,
retaining unknown-outcome recovery and independent final/dependency proofs.
