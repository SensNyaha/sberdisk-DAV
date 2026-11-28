# Automatic scoped purge of dynamically owned sources — 2026-11-18

An opt-in owner worker now follows completed dynamically owned source GC with
permanent selective purge. It reuses the SDK's exact-owned Trash receipts,
permanent-attempt/completion records and writer-free GET recovery. It never
scans a Trash folder for names and never treats soft-delete consent as purge
authority. Historical/manual GC and foreign Trash are excluded.

## Explicit large-source policy (2026-11-28)

Version 2 with Mode `owned-scoped-purge-large` explicitly supports a concrete
cumulative source-byte allowance up to 16 GiB, bound to the exact source-GC
policy SHA and original ownership. The separate purge approval is required.
Version 1 retains its 1000000000-byte cap; mixed version/mode pairs fail.
The 64-job / 4096-source ceilings and all origin/Trash receipts, final proof,
quota verification, cumulative spend and unknown-outcome fences remain.
Each large-policy job gets at most two hours, bounded by parent cancellation;
legacy jobs retain ten minutes. This does not replay unknown requests or
implicitly replace an existing ledger. Use the matching
[explicit source-GC format](TORRENT_COMPLETION_DYNAMIC_OWNED_GC.md#explicit-large-source-policy-2026-11-28)
for larger dynamic source sets. A small loopback policy lifecycle alone is
not large real-provider acceptance.

## Original version-1 checkpoint

The separate private canonical policy has Version1, Mode
`owned-scoped-purge`, GCPolicySHA256 (the exact persisted version3 source-GC
policy) and Owned binding/limits:

```json
{
  "Version": 1,
  "Mode": "owned-scoped-purge",
  "GCPolicySHA256": "<exact-source-GC-policy-SHA256>",
  "Owned": {
    "State": "/private/original-state",
    "Queue": "/private/original-queue",
    "Scope": "/_go_sberdisk_rwtest_example12345678",
    "QueueID": "0123456789abcdef0123456789abcdef",
    "MaxJobs": 1,
    "MaxSourceObjects": 4,
    "MaxSourceBytes": 262144
  }
}
```

Use canonical ownerPurgePolicyBytes encoding and final newline for the SHA.
`-completion-purge-policy` and `-completion-purge-policy-sha256` enable it only
on an original live RW multi mount with its queue, explicit
`-approve-trash-purge`, `-approve-live-cleanup` and `-approve-live-writes`.
A validated policy is also required by the live-backend role gate. GC can run
on the same mount using its original version3 policy and deletion approvals,
or the purge-only worker can consume already completed owned GC. The source
GC policy/ledger remain unchanged. Ordinary rclone remains read-only.

The 4-MiB `owner-purge-policy.json` ledger retains its exact policy and original
whole-job reservations. MaxJobs (1..64), MaxSourceObjects (1..4096) and
MaxSourceBytes (1..1,000,000,000) are cumulative lifetime limits, **not new live
traffic authority**. Reservations are durable before tx/intent; restart,
stale-proof deferral and completed adoption never reset/refund them. Changed
policy, missing enabled ledger, missing reservation/origin or corruption fail
closed. There is no policy rotation or automatic receipt pruning.

PurgeProtocol2 and a strict OwnedPurgeProtocol1 binding fence older owners and
no-mount producers. Their absence after a valid ledger write can complete the
interrupted capability upgrade; enabled capabilities without proof are never
recreated. Capabilities never downgrade, including later manual purge. GC
owner digests normalize monotonic capabilities so completed source-GC proofs
remain valid after activation.

Each eligible GC must be complete, scoped, tagged with the exact original
version3 policy, match its durable GC reservation and have its original
cleanup result. Source UploadOwned ID/size/SHA receipts remain required.
Initial capture and final revalidation hold namespace admission, while fresh
independent final ID/whole-SHA and exact owned-Trash proofs run outside it.
Stale whole-namespace/queue/physical-manifest observations defer before effects.
A fresh per-job purge reservation contains the complete exact source set;
partial historical/manual purges are not silently adopted as new authority.

Version2 purge txs bind their source-GC receipt and irreversible policy SHA.
After durable admission and local source/dependency/seal proof, the worker
releases namespace mutation admission. Disjoint writes/fsync and producer
callbacks can proceed. Selected immutable seals/routes, original job/queue
ownership and all physical manifests/current source namespaces are rechecked
before each exact permanent-delete intent. Source GC is already complete;
selected sources have no live references. Source IDs come only from that GC,
not a basename or a mutable global snapshot. V1 manual txs retain global
fencing. SDK quarantine remains conservative/global for cleanup admission;
this is not general scheduler fairness or endurance acceptance.

An attempted permanent POST is durable first. Any unknown outcome stops the
consumer, preserves scoped fence/SDK evidence and never retries the POST.
A new RW owner refuses pending txs by default. Run separate unmounted
GET-only recover-completion-purge with the exact retained tx plan/SHA first.
Only `-completion-purge-resume-recovered` with the same policy can resume
untouched sources before exposing a new mount; unresolved intents or a
foreign/second tx refuse startup. Completed repeats reverify final/absence
proof without a writer or new permanent effects.

Quota snapshots are observations, not deletion authority. SDK-confirmed
absence can remain durable even if a later final GET/quota observation fails;
retain evidence and recover without repeating POST. Available quota can also
change through unrelated producers; interpret deltas in that context.

Offline validation:

- Final full chunkfuse race PASS480.250s / host489.73s: **292 named passes /
  39 gated skips**. Vet and immutable production CLI/helper build PASS.
- Actual stock Transmission future torrent → automatic final → dynamic owned
  GC → automatic permanent purge → fresh nil-writer cold kernel RO passes;
  the two older finals and foreign/live sources remain. Production mounted
  lifecycle entry point, existing open final FD/EROFS and cold RO pass.
- Applied/unapplied unknown responses preserve one attempted POST. Disjoint
  acknowledged write/fsync and callback progress survive separate GET-only
  recovery; explicit startup resumes untouched sources only. Actual owned
  child SIGKILL while real loopback HTTPS purge is held covers both outcomes
  and durable unrelated namespace/queue changes. These are OFFLINE faults,
  not a real-provider mid-POST crash claim.
- Lifetime job/object/byte caps survive restart without payload work for
  ineligible candidates. Missing/changed/corrupt ledger/origins/reservations
  refuse dispatch. Manual historical GC/foreign Trash are excluded. Actual
  pre-owner-purge CLI rejects the strict capability, accepts its supported
  control, then rejects again after durable capability-upgrade recovery.
- A final test-helper-only change waits for durable fence removal as well as
  phase complete before unmounting the real CLI; subsequent vet/build PASS.
  No production changes followed the complete race run.

Two initial offline harness failures were preserved: a single-file metainfo
builder rejected a slash-containing negative path before reaching its fence,
and a stock test inspected a namespace after closing it. Corrected tests use
the actual producer fence and validate older files in the live cold namespace.
No provider request or mutating actor was retried for these offline failures.

The bounded real-provider action uses the existing root26cb fixture and
original **4,743,676/5,000,000** ledger, without reset. A private exact review
pins one already GC-owned 65536-byte Trash source, its retained 4096-byte
final, four old final IDs and four old Trash IDs. It authorizes at most one
permanent POST, no new uploads and no old Trash purge. Real verified-TLS acceptance **PASS106.14s / host106.47s**:

- The helper first used a nil-writer adapter to verify the selected original
  final ID/whole SHA and all five exact owned Trash IDs. It then closed the
  namespace/transfer owner and launched the **actual immutable production
  CLI** with the new policy and original resource bounds.
- The CLI mounted FUSE, automatically selected the one dynamically owned GC
  job and permanently purged exactly its one 65536-byte source. One version2
  scoped tx, one confirmed intent, quota observation retained; no active fence
  or pending SDK operation remained. The existing open final descriptor read
  correctly before/after purge; writes returned EROFS.
- After exact CLI unmount and confirmed terminal exit, a fresh nil-writer
  adapter proved original final-ID/whole SHA and exact expected source absence
  with SDK completion receipt. Four original final IDs and all four old Trash
  IDs were unchanged. Both unrelated source IDs/references and whole block
  SHA matched their original snapshots. No new uploads or old Trash purge.
- Independent available quota grew by **65,536 bytes**. A nil-writer completed
  consumer verified the same tx with the entire state/queue/journal evidence
  digest unchanged, then fresh cold kernel RO read the selected whole final
  and refused writable opens. This is one healthy bounded purge acceptance,
  not real-provider mid-request crash acceptance.

The original ledger advanced **4,743,676 → 4,911,612/5,000,000**, no reset:
167936 bytes = two 65536-byte source proofs plus nine 4096-byte final-read
reservations. **88,388 bytes remain**, AttemptedOps239. The same CLI/helper
terminated, mount was absent (exit32), exact idle runtime stopped/OOM=false,
peak38,375,424 bytes; private tmpfs JWT discarded.

Host independently compared the saved evidence: **19 original queue records
and all 7 original SDK journal records remain byte-identical**. The only
changed original queue record is its monotonic capability binding; exactly two
new queue records (purge policy/tx) and two SDK purge receipts were added.
Current source GC policy remains spent; the new one-job purge policy is also
**CONSUMED**. Do not replay its mutating actor or remove ledgers/history to
obtain capacity. Private exact IDs/policy/review/binary hashes, CLI log,
observations and stop/evidence maps remain ignored in
`dist/owner-purge-live-*`. The readonly preparation's image lacked Python;
using two exact readonly cat operations completed that local review without
network or ledger changes.

The complete same-mount future stock/final/GC/purge/cold cycle is proven
OFFLINE. Real-provider composition uses the same fixture and prior stock/GC
receipt followed by this separately enabled production CLI purge, with a
remount between stages. A new real uninterrupted future-torrent lifecycle,
real purge fault cuts, lifetime policy rotation, general fairness,
large/endurance/target-VPS acceptance and production remain open. Existing
SDK global cleanup quarantine and queue/ledger metadata ceilings still apply.
