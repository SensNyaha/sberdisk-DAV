# Explicit cumulative lifecycle policy rotation — 2026-11-18

The local CLI can explicitly increase the lifetime limits of existing owned
source-GC/permanent-purge policies and, with separate authority, the payload
ledger ceiling. It preserves the original cumulative admission lists,
reservation counters, attempted-operation count, SDK receipts, completion
history and original policy authority of every old transaction. Mounting with
a different policy or transfer maximum still refuses an implicit change.

This is a local maintenance operation on an unmounted original namespace,
not an automatic limit increase. It constructs neither an SDK client nor a
network-capable store. Credentials, mounts and cloud mutation flags are
rejected before backend construction. Ordinary rclone remains read-only.

## Plans, locking and authority

`plan-lifecycle-rotation` takes the original private state/queue/SDK journal,
the two canonical next policy files and their SHA-256 values, a proposed
`-max-live-transfer-bytes` and a new private `-lifecycle-rotation-output`.
Namespace, payload-ledger and queue locks exclude active owners. Original
queue identity, namespace binding, completed GC/results/purge receipts and
SDK quarantine are validated locally. Planning issues no API requests and
does not rewrite original state or receipts.

The private, bounded 4-MiB plan binds the exact old GC/purge/binding/budget
file hashes, their decoded contents, the next policies/ceiling and a digest
of original namespace/manifest/queue/SDK metadata. Paths and IDs stay in the
private plan. Metadata traversal is bounded to 20,000 records/256 MiB; each
record is private, regular, non-symlink and at most 4 MiB. Payload files are
not read. Policy bindings cannot change; limits can only increase. A changed
source-GC policy requires its previously admitted sources to have complete
purge proof, avoiding stranded old-policy work. A purge-only expansion can
retain the original source-GC policy. No policy deletion or spend reset is
used to regain capacity.

`apply-lifecycle-rotation` requires the exact plan file/hash plus
`-approve-lifecycle-expansion`. Raising the payload maximum additionally
requires `-approve-transfer-limit-increase`. The approved plan and small
prepared receipt are fsynced before target changes. Every original target
and metadata digest must still match. The binding changes first, followed
by source policy, purge policy and payload ceiling. The actual payload
`IncreaseLimit` uses the reviewed SHA under its exclusive lock and preserves
ReservedBytes/AttemptedOps exactly. A failed durable write poisons the handle.

Prepared receipts and an active marker fence current owners/producers. New
ledger format2 raises the corresponding OwnedCleanupProtocol/OwnedPurgeProtocol
to2; older strict owners/producers refuse it. Upgrade mount and producer CLI
together. A process loss before the binding update leaves the old metadata
consistent; old binaries do not understand the new preparation marker.
Any resulting old-client metadata progress makes exact recovery refuse rather
than overwrite it. After the first binding update the old capability is refused.

## History and recovery

Ledger format1 remains the default until explicit rotation. Format2 retains
up to64 ordered previous policies. Each revision closes a SHA-256 hash-chain
prefix of the same admission list, binds its original policy and cumulative
count, and validates historical jobs/objects/bytes against that policy's
limits. Original GC and purge transactions remain bound to the policy that
admitted them; they are never reassigned to the latest policy. Current limits
apply to the entire list, including all earlier reservations.

`recover-lifecycle-rotation` accepts only an already authorized prepared
receipt and the same exact plan/hash, without new approval flags. It permits
only the reviewed old or deterministic new bytes for each target and unchanged
original evidence. It rolls forward locally; it never rolls back, clears SDK
quarantine, deletes cloud objects or repeats a POST. Removing the active
marker does not hide a prepared receipt. Unexpected state stays fenced.
Completed repeats after later legitimate jobs/rotations validate historical
policy authority and nondecreasing counters, then leave all bytes unchanged.

## Validation and live boundary

Full root race/vet passes: **581 named passes / 6 gated skips**, including explicit increase/restart without refund,
concurrent duplicate increase, stale review, cancelled context, changed or
oversized ledger, and closed handle. Focused lifecycle race tests cover a
new GC/purge job after rotation, two rotations including purge-only expansion,
tampered history/prefix/policy, owner locks, credential/approval role guards,
actual CLI planning/apply/completed recovery and the old producer's supported
format positive control followed by new-format refusal.

Six actual owned child SIGKILL boundaries cover durable intent, binding,
source policy, purge policy, payload ceiling and completed receipt. A separate
local process recovers each cut with original spend/attempts preserved. These
are OFFLINE local metadata crashes, not real-provider fault acceptance.
The first new-job test exposed a remaining purge executor capability1 check;
it now accepts1..2 while exact persisted ledger/history validation remains
mandatory. The initial CLI fixture had a non-private output directory and
was corrected to0700; the production privacy guard was preserved.

Full chunkfuse race **PASS572.889s / host581.17s**, **321 named passes /
40 gated skips**; vet and immutable CLI/helper builds PASS. This includes the
six owned SIGKILL cuts, actual CLI, old-producer positive/refusal control,
stock future final/GC/purge/cold and existing kernel/fault regressions. No
production code changed after this full run began.

The actual production CLI also planned successfully against the retained
original Docker volume with network disabled and no credentials. Independent
before/after SHA lists of every original state/queue/SDK file were identical;
spend and operation counters stayed exact. The local planning runtime exited
with OOM=false. Private canonical next policies, exact old/new plan, binary
SHA and bounded action review remain ignored under
`dist/lifecycle-rotation-*` and `dist/lifecycle-next-*-policy.json`;
full test evidence is `dist/policy-rotation-full*` / `policy-rotation-root.txt`.
No real limit increase or new cloud lifecycle is accepted merely by generating
a plan; this preparation made no API calls and applied no rotation.
At the planning checkpoint the original root had4,911,612/5,000,000 reserved
bytes and239 attempts, leaving88,388 bytes. The user subsequently authorized
payload as large as needed. The exact reviewed6M plan was then applied locally:
only four reviewed metadata targets changed, with the two durable plan/tx
records added; all original spend/attempts/admissions/receipts survived.
The exact local runtime exited/OOM=false without network/credentials. Actual
production CLI uninterrupted future stock/final/GC/purge/quota/cold7 then
PASS140.29s, with fresh completed GET-only CLIs PASS57.09s and all evidence
unchanged. Latest ledger5,829,555/6,000,000,334 attempts, two lifetime jobs spent.
[Current live evidence](TORRENT_COMPLETION_ROTATED_STOCK.md). Broader
fairness/endurance/fault acceptance and production remain open.
