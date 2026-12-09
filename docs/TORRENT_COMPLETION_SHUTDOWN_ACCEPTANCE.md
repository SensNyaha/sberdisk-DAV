# Completion shutdown with an unknown SDK receipt

Date: 2026-11-16. [P0-02](TODO_TORRENT_PIPELINE.md#p0-02), with a
[P0-03](TODO_TORRENT_PIPELINE.md#p0-03) cleanup admission correction.
**Bounded live response loss and same-fixture GET-only completion proved.**
The original live writer harness exited 1 on a later cold-read HTTP 502;
the separate GET-only follow-up passed. The full writer harness was not rerun.
General production, session-creation/mid-body crashes and live GC remain open.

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

On 2026-12-09 the kernel fixture was extended with verified TLS HTTP/2 final
upload cases for both applied and absent provider outcomes. The HTTP/2 handler
withholds the final response until unmount cancels the request stream. The
Linux test binary cross-compiles, but this extension has not yet run under
Linux kernel FUSE or `-race`; it is not acceptance evidence yet.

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

## Gates after the first preparations

Repeat the revised bounded response-loss test only in a fresh independent
scope; never reset/reuse the failed write scope. Record actual live
shutdown, cold byte comparison, unchanged SDK marker and no upload replay
before calling this boundary LIVE_TESTED. Actual session-creation/mid-body
crashes, general HTTP/2 shutdown, simultaneous client/FUSE failure, live GC,
selective purge, large/endurance workloads and full v1 remain unaccepted.
The third attempt and its GET-only follow-up below supersede only the
bounded response-loss gate, not the broader remaining gates.

## Revised live preparation and safe diagnostics

A second independent v128 scope used the upload-only HTTP/1.1 gate and
normal metadata/download ALPN. It also failed before enqueue/response loss,
after 183.80s: FUSE returned EIO, not ENOSPC. Shutdown drained all network
operations; admitted application payload was 16,384 bytes. The retained
manifest had one committed 4-KiB block, a second pending source intent,
two staged records, logical size 12,288 and no final. SDK pending count
was zero. Both scopes remain independent and neither upload was replayed.

GET-only metadata found both exact source objects, each 4,096 bytes. An
initial verifier incorrectly used the legacy ID download endpoint instead
of the metadata's signed URL; both checks failed at download, not metadata.
The verifier now uses the existing SDK pinned-host `DownloadURL` when
present, with the ID endpoint only as fallback. This also corrects its
independent final readback. A fresh GET-only pending-source read through
the ordinary transport passed full SHA-256 comparison in 34.10s. Original
state/journal were not opened by a writer or modified by recovery.
The same bounded SHA-256 read also passed with the unarmed gate transport
in 33.34s. Thus the original transient failure did not reproduce on these
reads; neither comparison establishes its precise cause.
Both diagnostic processes were terminal before idle runtime stop. Its
cgroup peak was 25,575,424 bytes, OOM=false; tmpfs JWT was discarded and
the source objects/evidence volume remain. Full chunkfuse race/vet after
the logger/signed-verifier changes passed in 76.051s. Focused redaction
race passed in 1.019s and both kernel shutdown outcomes in 4.019s.

The runtime's source failure was silent because the logger recognized SDK
upload/HTTP errors but excluded a generic `ErrPending` wrapping remote
verification failure. The logger now includes those quarantined errors and
uses only the existing fixed transport category. It still never formats
Error(), URL, path, session/response text or credentials; EIO/retry behavior
is unchanged. Regression tests pass a secret-bearing URL error and generic
cause and verify safe output plus EIO. This exposes the category for future
failures; it does not retroactively establish the missing original cause.

Commands used within the pinned offline Docker build/runtime:

```sh
# Root module; SDK/ChunkFS and normal GC regression.
go test -race ./...
go vet ./...
# integrations/chunkfuse, with actual /dev/fuse and SYS_ADMIN.
go test -race -run Diagnostics -count=1 -v
go test -race -run TestCompletionShutdownDuringUnknownHTTP -count=1 -v
go test -race ./...
go vet ./...
# integrations/rclone
go test -race ./backend ./backendrw ./mockrw
go vet ./backend ./backendrw ./mockrw
```

Build/test cache volumes supplied all dependencies with GOPROXY=off,
GOSUMDB=off and external network disabled. Live opt-ins invoke only the
exact selected test in a separate read-only-root container; token enters
private tmpfs via stdin, never an image or command argument.

## Third live attempt and same-fixture completion

The third independent v128 scope committed all five source blocks and
published the final. The test withheld the upload response after durable
source SHA-256, independently compared the applied ordinary final, then
normally unmounted the owner. Its guarded checks passed: owner exit within
five seconds, withheld reader exited without test teardown, queue blocked
with its seal, and SDK pending marker/source checksum retained. No precise
shutdown millisecond receipt survived the later test failure; only the
enforced bound is claimed.

The next cold mount encountered a real HTTP **502** on its first source GET.
It exited 1 after **381.38s**. This was read unavailability, not a successful
read with different bytes. Both mount owners were terminal and resource
statistics reported active=0. No upload was repeated to make this pass.

The separately built `TestCompletionRealProviderShutdownGETOnlyFollowup`
opened the SAME state/ledger/queue and SDK marker with the ordinary verified
TLS transport. Its adapter is constructed with **nil SDK writer**, making
cloud mutations unavailable. It requires the original guarded boundary,
blocked seal, five committed sources and the unchanged unknown final intent;
it never creates or resets a scope. It passed in **21.79s**:

- Cold kernel FUSE compared all **16,507 bytes** to the independent original.
- The restored open descriptor rejected writes with EROFS.
- Explicit completion retry ran production GET-only `RecoverFinal`, verified
  final SHA-256 and completed the queue; SDK upload marker remained byte-identical.
- All **five 4-KiB source refs** remained; Final.Verified=true, Pruning=false.
- Durable reserved application payload was **98,550 / 5,000,000 bytes**;
  cgroup peak **26,316,800 bytes**, under 2 CPU / 2 GiB, OOM=false.

Expected retained object payload is 20,480 source bytes plus the 16,507-byte
ordinary final, **36,987 bytes**. The initial writer failed before saving its
quota baseline/result, so no measured before/after quota delta is claimed.
No GC, soft-delete, session replay, purge or new cloud file was used by the
follow-up. Initial source-preparation scopes and their evidence also remain.

The common test recovery procedure now uses a writer-free adapter in both
mock and live paths. Up to three explicit read/reconciliation attempts are
bounded and logged; a successful byte mismatch fails immediately. This is
test-only availability handling, not a change to production retry policy.
The applied mock reopens a writer only afterward for its zero-delete GC
admission regression; that branch never runs live. Focused kernel race
passed in **4.461s**, vet passed; complete chunkfuse race/vet passed after
the extraction in **92.907s**. Root/SDK/rclone checks above cover the unchanged
production cleanup code.

The idle runtime naturally completed its 3,600-second sleep with exit 0,
after the writer test and GET-only helper had both exited. OOM=false; tmpfs
credentials were discarded. A host teardown check encountered the already
stopped runtime and performed no restart. A separate network-none container
with the evidence volume mounted read-only then independently confirmed
queue complete, one SDK pending marker, five source refs, verified final,
no pending source and Pruning=false. No credentials entered that audit.

To reproduce the read-only follow-up, only after the original writer is
known terminal and its guarded response-loss fixture is retained:

```sh
SBERDISK_LIVE_SHUTDOWN_GETONLY_FOLLOWUP=1 \
SBERDISK_LIVE_TEST_ROOT=<exact-retained-v128-root> \
./completion-shutdown-getonly-followup.test \
  -test.run='^TestCompletionRealProviderShutdownGETOnlyFollowup$' \
  -test.v -test.timeout=12m
```

It advances local GET-reconciled queue/Volume metadata and the existing
transfer ledger; it does not clear the SDK quarantine. Keep all evidence.
The acceptance is a bounded HTTP/1.1 upload-response loss with normal owner
shutdown plus separate process cold recovery. It is not a green rerun of
the entire writer script, a mid-body SIGKILL, HTTP/2 stream cancellation,
session expiry, automatic source GC or production readiness.
