# Completion shutdown with an unknown SDK receipt

Date: 2026-11-16. [P0-02](TODO_TORRENT_PIPELINE.md#p0-02), with a
[P0-03](TODO_TORRENT_PIPELINE.md#p0-03) cleanup admission correction.
**OFFLINE_TESTED; live shutdown acceptance remains open.**

## Reproduced defect and correction

The kernel FUSE/verified HTTPS mock test reproduced a cleanup defect:
after GET-only recovery verified a final, `GarbageCollect` deleted all five
source blocks even though the SDK still retained that final's unknown
upload marker. A verified object does not establish session retirement.
The reproduction deleted only mock objects; no cloud GC was invoked.

`SandboxWriter.CheckCleanupReady` now checks the exclusive owner's local
inflight/quarantine sets and the entire persistent upload journal. Any
pending marker, including a malformed one, blocks cleanup; an unreadable
or missing journal also fails closed. It performs no HTTP, clears nothing
and gives no permission to replay an unknown operation. This conservatively
blocks GC even for an unrelated pending upload in the shared journal.

`Volume.GarbageCollect` invokes optional `GCPreflight` before final readback,
before setting Pruning, and before each source deletion intent. The cache,
network and transfer wrappers forward admission. The SberDisk adapter
checks again immediately before removal. Rejection preserves the source
references and returns `ErrPending` with the underlying cause. Already
completed GC remains idempotent; existing unknown-delete reconciliation
remains read-only. This is point-in-time admission under cooperating
namespace/Volume ownership, **not a distributed transaction or lock**.

## Shutdown test

[`completion_shutdown_test.go`](../integrations/chunkfuse/completion_shutdown_test.go)
uses the production namespace/worker, ordinary kernel unmount, SDK, ledger
and restart path. A test-only direct TLS connection withholds a final
response only after the SDK has fsynced the source SHA-256. Independent
metadata/download establishes applied content (or mock absence) before
unmount. TLS chains/hostnames are verified; there is no proxy, bypass or
production fault option. Upload connections use HTTP/1.1 without reuse;
metadata/download retain normal ALPN negotiation. This is a response-loss
test, not a mid-body crash or proof about normal HTTP/2 stream cancellation.

Unmount must cancel the owner within five seconds, release the withheld
reader without explicit test teardown, persist a blocked/sealed job and
retain the SDK marker byte-for-byte. A cold mount verifies all 16,507 source
bytes and EROFS. Explicit retry performs GET-only recovery: applied becomes
complete, absent stays blocked. Neither outcome opens another upload
connection. The applied mock additionally requires zero source deletions,
five retained references, Pruning=false and an empty GC intent.

The mount now cancels/joins its completion worker before recording final
resource statistics, so shutdown reports drained operations.

## Offline results

- Full root race/vet passed (SDK 8.544s, ChunkFS 26.610s).
- Full chunkfuse race/vet passed in 82.624s, including the six SIGKILL cuts,
  stock Transmission and both new shutdown outcomes.
- Rclone backend/backendrw/mockrw race/vet passed (1.022/1.093/1.044s).
- After refining the test transport and source errno diagnostics, the
  focused kernel shutdown race test passed in 4.221s package time; both
  normal shutdowns took 8ms. The live binary was built separately.

Initial observer code confused namespace file ID with VolumeID and missed
the final boundary. That local-only attempt was stopped after identifying
its exact owned Docker process; no live writes were involved. A later
attempt to wrap the Store for diagnostics was rejected before mount by
the existing concrete backend identity check and was removed. Neither
failure is reported as acceptance.

## First live attempt: failed during source preparation

The one-use v128 attempt exited 1 after 57.25s, before queue enqueue or any
final response gate. The first source FUSE write failed. At shutdown the
network admitted 4,096 payload bytes and had zero active operations. Local
state retained an 8,192-byte logical file, two journal records, a pending
source intent, no committed block, no final, and an empty SDK upload journal.
No upload was replayed and no local intent was cleared.

A separately built GET-only postmortem used the existing private token and
queried only that scope. With both the ordinary transport and the initial
all-host HTTP/1.1 test transport, the root existed, `chunkfs` was absent
(404), and deeper lookups returned 422 for the missing parent. It passed
as a diagnostic operation in 68.34s; **this is not shutdown acceptance**.
The preparation failure's exact cause is undetermined. There is no evidence
for certificate revocation. No folder creation or upload was repeated.

The terminal runtime contained only idle sleep before it was stopped;
OOM=false. Tmpfs credentials were discarded. Its named data volume,
cloud root and pending local intent remain intact; private scope mapping
and non-secret state copies are ignored under `dist/`. No real GC,
soft-delete, purge or expanded workload was attempted.

## Remaining gates

Repeat the revised bounded response-loss test only in a fresh independent
scope; never reset/reuse the failed write scope. Record actual live
shutdown, cold byte comparison, unchanged SDK marker and no upload replay
before calling this boundary LIVE_TESTED. Actual session-creation/mid-body
crashes, general HTTP/2 shutdown, simultaneous client/FUSE failure, live GC,
selective purge, large/endurance workloads and full v1 remain unaccepted.
