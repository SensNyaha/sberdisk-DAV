# Namespace-enforced completion queue identity and seals

Date: 2026-11-16. [P0-02](TODO_TORRENT_PIPELINE.md#p0-02).
Experimental; full Torrent Storage v1 and production remain unaccepted.

2026-11-17 coverage clarification: this checkpoint's full suite omitted
`SBERDISK_COMPLETION_CLI`; the exact automatic completion stock-client test
skipped, while basic Transmission kernel tests ran. Subsequent test wiring,
named actual passes and a new bounded live progress test are recorded in
[the progress acceptance](TORRENT_COMPLETION_FAIRNESS_ACCEPTANCE.md).

## Closed bypass

Before this change, queue-enabled mounts restored seals, but omitting
`-completion-queue` reopened the namespace without them. Volume final state
could reject byte writes while namespace rename/unlink still bypassed the
queue policy. A queue path alone also could not detect an empty replacement
at the same location. The historical bounded-history report recorded this
gap; this block closes it for queue-bound namespaces.

[`completion_binding.go`](../integrations/chunkfuse/completion_binding.go)
adds an immutable private queue identity and namespace format **2**. On the
first guard-aware queue preparation, the owner durably records:

- The exact completion queue directory and its random 128-bit ID.
- Compact file ID / size / SHA-256 seals in `tree.json`.
- The unchanged existing namespace entries, backend, scope and tombstones.

Queue identity is a private 0600 atomic/fsynced local file, not a credential.
Existing format-1 namespaces migrate when opened with their original queue.
Unbound/manual format-1 namespaces remain compatible; the program cannot
guess the old queue location if the operator omits it on the very first
migration. Upgrade queue-enabled owners using the original queue flag.
After migration, omission is refused on both RO and RW mounts. Old owners
reject namespace format 2 even when they omit the queue flag entirely.

Loaded format-2 namespaces begin with mutation admission closed. Create,
write, truncate, fsync, rename, unlink and manual finalization/cleanup cannot
mutate data until the original queue is attested. The queue must have the
same path and ID, preserve every stored seal and match file IDs/sizes/paths.
Missing identity is never regenerated for a bound namespace. A changed ID,
empty replacement, missing historical receipt or conflicting seal fails
closed before exposing FUSE. Malformed guard metadata and downgraded JSON
that still carries guard fields are rejected.

Pending-source reconciliation on namespace open retains its existing
GET-only behavior; it cannot replay a PUT. The live fixtures had no pending
source, and their denied mount checks admitted zero source payload. CLI
root verification still performs its normal authenticated metadata GET;
the claim is refusal before mount/mutation, not zero network traffic.

## Seal commit ordering and safe reads

The owner first persists the verified queue job, then persists the
namespace seals, and only then may send a first final POST. A crash between
the local commits leaves the verified queue proof: preparation can restore
the additional seal. It cannot discard a namespace seal absent from the
queue. A failed namespace commit poisons the owner rather than acknowledging
an uncertain local transition. Subsequent namespace saves retain all guard
fields and seals. Seals are bounded by existing active/history policies
(at most 16,384 distinct entries).

Read-only multi-file mounts now accept `-completion-queue`. They attest and
restore the same queue/seals, set kernel RO, and **do not launch the worker**.
They neither finalize nor archive jobs. Legacy migration can update local
metadata; use an independent audit copy when preserving original evidence.
For an already migrated intact namespace, valid remount leaves the guard
bytes unchanged. SDK read-only construction remains writer-free.

Direct low-level Volume/SDK access is not a security boundary against an
operator who can rewrite private state. Do not strip guards, reset identity
or downgrade metadata to regain access; restore a consistent backup with
the original paths and full queue/history instead.

## Offline evidence

Pinned Go 1.26.10 / Ubuntu 24.04, network disabled, existing dependency
caches, 2 CPU / 2 GiB:

- Focused completion race suite passed in **52.304s** after adding omission,
  mutation/manual-finalizer denial, missing/empty/changed identity, alternate
  queue, lost historical proof, legacy migration and malformed guard tests.
- Actual kernel RO mount restored the seal and preserved the active complete
  job byte-for-byte, proving no completion/archive worker ran.
- Complete chunkfuse race/vet passed in **136.787s**, including stock
  Transmission, history capacity tests, owned-process history-link SIGKILL,
  all six queue SIGKILL boundaries and unknown-response shutdown/recovery.
- Two earlier fault tests reopened a namespace without preparing the queue;
  their setup was updated to follow the new production requirement. Their
  uncertain-outcome and exactly-one-upload assertions remain intact.

Commands inside the offline image, from `integrations/chunkfuse`:

```sh
go test -race -run TestCompletion -count=1
go test -race ./...
go vet ./...
go build -o <new-immutable-cli-artifact>
go test -c -o <new-immutable-live-test-artifact>
```

No root SDK, ChunkFS library or rclone source changed in this block.

## Real-provider / real-FUSE acceptance

A new local evidence volume was copied from the retained original v128
fixture, with its source mounted read-only. It began with namespace format
1, an active complete job and its unknown SDK upload marker. No new cloud
scope/file, upload, delete or purge was created. All SDK adapters were
constructed without a writer and used normal verified TLS.

`TestCompletionBindingRealProviderReadOnlyCopy` passed in **30.61s**:

1. RO mount with the correct queue migrated local metadata, cold-read all
   **16,507 bytes** and rejected a writable open with EROFS. The active
   complete job remained byte-identical and unarchived: no worker ran.
2. RO and RW mount attempts without the queue returned the guard error.
3. Temporarily missing identity on the audit copy was refused, with no
   silent replacement. Original identity was restored before continuing.
4. After explicit LOCAL archival, a correct RW kernel remount with a
   writer-free SDK read every byte again and enforced the restored seal.
5. Namespace guard, queue identity, full completed proof and SDK pending
   marker remained byte-identical across valid remounts.

Both real mounts drained active operations to zero and exited normally.
Copy ledger advanced from **98,550 to 139,510 / 5,000,000 bytes**, exactly
**40,960** bytes for ten 4-KiB source GETs. Denied mounts admitted zero source
payload. Profile/root metadata, HTTP/TLS overhead are outside that ledger.
Canary-recorded cgroup peak **27,234,304 bytes**, 2 CPU / 2 GiB. No measured
provider quota decrease/reclamation is claimed; cloud mutations=0.

Separate actual CLI controls on the SAME copy and flags:

| Owner/control | Observed result |
|---|---|
| Previous owner, legacy format 1, no queue, kernel RO | mounted; normal unmount; exit 0 |
| Same previous owner after migration, no queue, kernel RO | `invalid namespace`; exit 1; no mount |
| New owner after migration, no queue, kernel RO | original-queue-required error; exit 1; no mount |
| New owner after migration, correct queue, kernel RO | mounted; normal unmount; exit 0 |

The old positive control rules out an invalid old command/configuration as
the reason for its later refusal. The new positive control also tests the
actual CLI's newly supported RO-plus-queue flag path. CLI controls admitted
zero source payload; final ledger remained 139,510. Every process handle was
confirmed terminal before launching another owner. No timeout justified a
replacement owner or upload replay.

Mountinfo confirmed no remaining mount and only idle sleep remained before
runtime stop discarded tmpfs JWT. OOM=false; stop exit 137 refers to idle
sleep. Original v128 read-only-volume audit still showed namespace version
1, no identity and no history directory: source evidence was not migrated.
The modified copy is retained separately. No runtime data, tokens or
binaries are committed or added to a release ZIP.

## Remaining work

Final publication still holds the namespace mutation lock; unrelated
downloads need progress/fairness work next. Long-term history retirement,
global metadata/resource endurance, source GC/selective purge, larger live
tiers, general mid-body/session and combined client/FUSE failures retain
their existing gates. P0-02 stays IN_PROGRESS and full v1 remains open.
