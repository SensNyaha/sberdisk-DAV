# Bounded completion history and active capacity

Date: 2026-11-16. [P0-02](TODO_TORRENT_PIPELINE.md#p0-02), resource work
shared with P0-05. Experimental; no production or full v1 acceptance.

2026-11-17 coverage clarification: this checkpoint's full-suite invocation
omitted `SBERDISK_COMPLETION_CLI`, so the exact automatic completion
stock-client test skipped. Basic Transmission kernel tests did run. The
current test wiring and named passing regressions are documented in
[the progress acceptance](TORRENT_COMPLETION_FAIRNESS_ACCEPTANCE.md).

Subsequent [namespace identity enforcement](TORRENT_COMPLETION_BINDING_ACCEPTANCE.md)
closes the queue-omission gap recorded below. The history experiment and
its stated limits remain evidence of their original checkpoint.

## Problem and resulting behavior

Previously all 64 slots included completed receipts. After 64 torrents the
namespace could not accept another registration. Removing receipts would
also remove the source of restart seals. The new
[history implementation](../integrations/chunkfuse/completion_history.go)
retains full completed jobs separately, byte-for-byte, without consuming
active slots. Original metainfo, file hashes, namespace IDs and seals remain.
No TTL, evidence deletion, SDK marker release or cloud cleanup is added.

The owner archives a completed active record after processing it; a full
registration also reclaims completed active slots. Registered, pending,
verified and blocked jobs are never archived. Duplicate historical
register/enqueue remains idempotent; explicit retry of complete is refused.
Only active hashes are polled. Mount preparation validates active AND
historical jobs and restores all seals before exposing FUSE. Selected
status adds `archived`; aggregate status includes active/history usage and
limits. All status remains local state, not cloud or worker liveness.

| Local policy | Limit |
|---|---:|
| Active jobs | 64 |
| Full history receipts | 1,024 |
| File seal entries in history | 8,192 |
| Serialized history bytes | 67,108,864 (64 MiB) |
| Original metainfo per job / files per job | 2 MiB / 128 |

These are separate bounded local policies, not provider limits. Reaching
ANY history limit retains the completed active job; registration eventually
returns backpressure instead of deleting proof. The worker reports full
history once and stops archive rescans for that owner lifetime; existing
active work still processes. Restart does not create capacity. Do not erase
receipts, reset binding or reset a ledger to bypass limits. Capacity
migration/long-term retirement needs a separately verified design.

The worker reuses its processing result to decide whether to archive;
idle registered metainfo is not parsed again just for archive eligibility.
History is validated on preparation/archive/status, not every idle tick.
This bounds queue/history storage, not all namespace metadata or total RSS.

## Durability and compatibility

Under the existing queue flock:

1. Validate complete job, history integrity and available capacity.
2. Persist binding version **2** before an active receipt can disappear.
3. Create/check private history directory and sync its parent.
4. Exclusively hard-link the unchanged active receipt into history.
5. Fsync history directory, then unlink only the active link and fsync queue.

A crash before linking leaves the active record. After the durable link it
can leave both names; readers require identical validated jobs and restore
one logical receipt. Recovery retires the duplicate active link. Conflict,
symlink, bad permissions, malformed/uncompleted historical receipt or
overflow fails closed. Cancellation is checked during scans and before
retiring the active link. No overwrite/fallback copy or cloud request is
used. Filesystems without supported hard links fail while retaining active
proof; no cross-filesystem move is attempted. This is Linux filesystem
process-crash evidence, not hardware power-loss certification.

Version-1 queues migrate without changing namespace/backend/scope/mountpoint.
Older **queue-enabled** owners reject the version-2 binding. Upgrade the
owner AND producer/status CLI together: old producers cannot see history.
Do not downgrade/reset the binding. This does not yet guard opening a
namespace while omitting `-completion-queue` entirely; keep the SAME flag
and directory on every mount. Durable namespace enforcement of that
requirement remains an explicit P0-02 gap, alongside mutation fairness.

`complete` history does not retire an unknown SDK session. In particular,
the v128 lost-response job may be archived while its original SDK marker
remains. Source GC still refuses admission across that marker, as required
by [the shutdown/cleanup correction](TORRENT_COMPLETION_SHUTDOWN_ACCEPTANCE.md).

## Offline verification

Pinned Ubuntu 24.04 / Go 1.26.10 image, network disabled, existing module
caches, 2 CPU / 2 GiB. Tests cover 64 completed receipts freeing active
capacity, byte-identical full proof, duplicate events/status, restored
write/rename seals, legacy downgrade rejection, link-cut duplicate recovery,
conflicting copies, malformed/unsafe history, cancellation and all three
actual history capacity boundaries. Metadata-only fixtures fill 1,024
receipts, 8,192 seal entries and near 64 MiB on the disposable test disk.
Declared large metainfo is not a large data-file/provider workload claim.

- Focused history race: **40.400s**.
- Complete chunkfuse race/vet with kernel FUSE, stock Transmission and prior
  six SIGKILL/shutdown regressions: **135.609s** initially, **99.363s** after
  avoiding the extra idle metainfo parse.
- A separate owned-child SIGKILL race test: **1.144s** package time. A
  test-only Context observes the normal cancellation check AFTER history
  directory fsync and BEFORE active unlink. It writes a durable guarded
  PID receipt and kills only itself. Parent checks terminal SIGKILL status
  and PID, then reopens the same queue, deduplicates both links and preserves
  all proof bytes. A timeout cannot count as this guarded kill. No production
  fault option, credentials, cloud call or external process selection.

Commands, from `integrations/chunkfuse` inside the offline image:

```sh
go test -race -run TestCompletionHistory -count=1 -v
go test -race ./...
go vet ./...
go test -race -run HistoryArchiveOwnedProcessSIGKILL -count=1 -v
```

Only chunkfuse queue/worker/CLI production code changed; SDK, root ChunkFS
and rclone source are unchanged by this block.

## Real-provider and real-kernel canary

`TestCompletionHistoryRealProviderReadOnlyCopy` passed in **17.02s** on a
NEW local evidence volume copied from the completed v128 fixture. The source
volume was mounted read-only for copying. The old provider sandbox and its
pending SDK marker were reused strictly for GET; no new cloud scope/file,
upload, delete or purge. SDK adapter was constructed with **nil writer**.
TLS chains/hostnames and actual profile authorization were verified.

On the independent copy, the canary moved the original 473-byte completed
record into history, compared its entire bytes, registered **64 local
future jobs**, and rejected number 65. These registrations are metadata
only, not 64 real torrent downloads. Production kernel mount restored the
historical seal, cold-read all **16,507 bytes** from five real source blocks
and compared the original, then rejected an open-FD write with EROFS.
Normal unmount drained active network operations to zero. SDK quarantine
remained byte-identical throughout.

Actual production CLI reported `complete=1`, `registered=64`, active=64,
history jobs/files=1, history bytes=473 and all limits. Selected receipt
reported archived=true, complete and local_state_only=true without private
paths/metainfo/hash/URL. Copy ledger advanced only by **20,480 GET payload
bytes**, from 98,550 to **119,030 / 5,000,000**; original ledger was not opened
for writing. Runtime cgroup peak **20,459,520 bytes**, 2 CPU / 2 GiB, OOM=false.
No provider quota decrease/reclamation is claimed.

Both real kernel owner and test were terminal, mount absent in mountinfo,
runtime idle before explicit stop discarded tmpfs JWT. Exit 137 refers to
stopping idle sleep, not OOM or killing a pending SDK operation. A separate
network-none read-only audit confirmed the ORIGINAL v128 queue still had
version 1 and no history directory. Its SDK/cloud evidence remains intact.
The modified audit copy is retained separately; no private data or binaries
are committed or added to a release ZIP.

## Remaining gates

Enforce completion queue identity in the namespace itself; let unrelated
downloads progress while sealed finals publish; test multi-torrent fairness
and end-to-end long-term capacity retirement. Actual source GC/purge,
expanded sizes/traffic, network topology, session/mid-body and combined
client/FUSE failures remain governed by their existing approval/acceptance
gates. P0-02/P0-05 remain incomplete; this is bounded history evidence.
