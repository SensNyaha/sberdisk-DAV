# Completed-torrent cleanup review — 2026-11-17

Subsequent checkpoint: [explicit reviewed executor and recovery](TORRENT_COMPLETION_GC_EXECUTION_ACCEPTANCE.md)
now exist with offline coverage. Statements below about a future executor
describe this earlier planning checkpoint; real destructive approval,
automatic GC, purge and production acceptance remain open.

P0-03 implements a bounded **observation-only** plan. No deletion executor,
automatic GC/purge or production acceptance is added. Separately scoped
approval remains required before any actual destructive live test.

## Behavior

New `sberdisk-chunkfuse -action plan-completion-gc` requires an unmounted,
already-bound format-2 namespace, its original queue/mountpoint and one
completed original infohash. It refuses upload/delete approvals. The live
store is built **without an SDK writer**. The action:

1. Refuses any SDK pending marker, malformed quarantine or unresolved
   replacement plan. Review-open does not recreate lost volume manifests
   or reconcile uncertain source intents. Existing normal mount behavior
   is unchanged.
2. Attests original queue identity, binding and seals. Takes exclusive
   namespace ownership and records fingerprints of namespace metadata,
   every live/tombstoned volume manifest and full active/history queue proof.
3. Scans all reference dependencies, including retired sources. Refuses
   untracked volume directories, duplicated remote VolumeIDs and another
   unfinished torrent registered against a selected path. Limits are
   1,024 volumes, 4,096 total references, at most 128 selected files and a
   4-MiB plan. Review-open checks the volume count and **16-MiB cumulative
   manifest metadata** ceiling before opening all volumes (4 MiB per
   manifest; namespace JSON is also bounded to 4 MiB). Excess produces
   refusal, never evidence retirement.
4. Independently reads each ordinary final and source block, bypassing LRU
   cache, and checks exact size/SHA. Captures provider object ID before and
   after each read; changed identities and duplicate source/final cloud IDs
   are refused. Real IDs must be positive; the explicitly offline emulator
   uses zero. Metadata operations retain the durable operation-count guard;
   payload and network admission use the existing shared budgets.
5. Rechecks local evidence, queue identity and quarantine after network
   reads. Only a successful full review publishes a new private 0600 file
   under a private 0700 directory, with exclusive creation and fsync. An
   existing output is never overwritten. Console output contains aggregate
   byte/object counts and the SHA-256 of the exact plan, without raw paths,
   object IDs, signed URLs or credentials.

The private plan contains exact keys/IDs/sizes/digests and dependencies. Its
`DryRun=true`, `MutationAuthorized=false`, `RequiresFreshReview=true` fields
are explicit. No command consumes it as authorization. It is an observation
over a time interval, not a provider transaction or permission to trust stale
IDs. A future executor needs fresh review under exclusive ownership, expected
ID enforcement, durable per-delete receipts/intents and no blind POST retry.
State fingerprints hash canonical decoded metadata; the output-plan SHA
hashes its exact bytes. The live verifier separately checks raw-file equality.
Active-mount reader pinning is still required for automatic GC; an unmounted
review does not prove it.

## Code

- [Detached reference and metadata observations](../pkg/chunkfs/cleanup_review.go),
  [tests](../pkg/chunkfs/cleanup_review_test.go).
- [Planner/CLI action](../integrations/chunkfuse/completion_gc_plan.go),
  [CLI flags](../integrations/chunkfuse/main.go),
  [writer-free live role](../integrations/chunkfuse/backend_live.go),
  [review-open](../integrations/chunkfuse/namespace.go).
- [Failure/dependency tests](../integrations/chunkfuse/completion_gc_plan_test.go),
  [independent-copy live canary](../integrations/chunkfuse/completion_gc_plan_live_test.go).

## Validation

The previously used local Docker test image was absent; retained evidence
and Go cache volumes remained. Rebuilt a small public-only context using
Ubuntu 24.04 / Go 1.26.10 / FUSE3 / stock Transmission 4.0.5, without source
or credentials in the image. The first shell command lost a regex pipe to
Windows quoting and did not run the intended tests. The corrected command
passed full ChunkFS race tests (**25.822s**). Initial planner output tests
correctly refused a nonprivate test directory; explicit 0700 output fixtures
fixed the harness, preserving production permission checks. Focused planner
race suite then passed (**4.171s**).

Full root `go test -race -count=1 ./...` and `go vet ./...` passed, including
ChunkFS **27.089s** and SDK **9.116s**. Initial full chunkfuse race/vet passed
**152.929s** with 126 passed / 16 gated skips. Review subsequently added the
duplicate-cloud-ID refusal and missing/pending-manifest regression; their
final validation and real-provider observation are recorded below.

Final full chunkfuse race/vet after those checks passed **153.380s**, 130
passed / 16 gated skips. Final review then moved aggregate metadata admission
before Volume opens: a 20-MiB local metadata fixture now returns ErrBudget
at the 16-MiB ceiling. The subsequent full race/vet passed **155.900s**,
**131 passed / 16 gated skips**. Named stock automatic completion, held-final/
sealed-fsync progress and explicitly enabled client crash/resume tests ran;
skips remain opt-in real-provider/Windows-agent tests and the child helper.
Current immutable CLI and test artifacts built successfully. Root/rclone
mutation behavior is unchanged; no current rclone plugin acceptance is
inferred from chunkfuse tests.

Offline commands use network-none containers with 2 CPU / 2 GiB and shared
module/build caches, actual kernel FUSE and explicit stock-client crash opt-in:

```sh
go test -race -count=1 ./...
go vet ./...
cd integrations/chunkfuse
go build -o /project/dist/sberdisk-chunkfuse-gc-review
SBERDISK_V116_OFFLINE_CRASH_TEST=1 \
SBERDISK_COMPLETION_CLI=/project/dist/sberdisk-chunkfuse-gc-review \
go test -race -count=1 -json ./...
go vet ./...
```

## Real-provider GET-only acceptance

Retained successful sealed-fsync evidence was copied to a separate named
audit volume with the original volume mounted read-only. The copy retained
the original queue binding, source refs and **557,072 / 5,000,000-byte**
ledger; it did not receive a fresh budget. Original local paths inside the
container were preserved to attest the original binding. No new cloud root,
source object, final, upload, soft-delete or purge was created.

`TestCompletionGCPlanRealProviderReadOnlyCopy` passed **57.31s**. It verified
server authorization with normal TLS, then invoked the actual production
CLI once for each original completed job. Both private plans contained one
source and one independently verified final with positive provider IDs.
Independent SDK metadata GETs matched those IDs/sizes; independent retained
originals matched final SHA/size. Raw namespace/manifests/queue/SDK evidence
were byte-identical before and after. Copy ledger advanced exactly **213,000
bytes** to **770,072**: two padded sources **131,072** plus ordinary finals
**81,928**. Provider quota reclamation was not performed or claimed.

After the local early-metadata bound was added, the **current bounded CLI**
was independently exercised on the SAME audit copy in a new private output
directory, without resetting its ledger or replacing earlier plans. Both
fresh actual-provider reviews passed in **51.05s**. Every plan field except
CreatedAt matched the earlier observation, including IDs/digests/dependencies.
A controller independently hashed raw metadata/queue/journal file contents
before and after and observed equality. Ledger advanced **770,072 → 983,072 /
5,000,000**, exactly another **213,000 GET payload bytes**. Four observation
files describe two unique sources/finals; they do not create four cloud sets.

Both runtimes enforced 2 CPU / 2 GiB, read-only root and private tmpfs JWT,
with no FUSE device or SYS_ADMIN capability. Cgroup peaks were **32,714,752**
and **17,612,800 bytes**, respectively. Metadata/HTTP/TLS overhead and the
independent metadata-only verifier are outside the payload ledger. Each
CLI/test/controller handle was terminal and process inventory showed only
idle sleep plus the observer before its exact runtime was stopped. OOM=false;
exit 137 describes stopping idle sleep. Tmpfs credentials were discarded.
Original evidence ledger independently remained **557,072**, unchanged.
Audit copy, all private plans, original history, sources and finals remain;
none are committed or added to a release ZIP.

Use `-action plan-completion-gc -multi -completion-queue ...
-completion-infohash ... -mountpoint ... -gc-plan-output ...` with the
**same** state/backend/sandbox/block/resource/ledger settings as the original
mount. Output must be new and outside state, queue, SDK journal and mount
paths, under a private directory. There is no apply-plan command. Do not
discard history, clear quarantine or reset a ledger to obtain a plan.

## Remaining work

Actual source deletion, lost-delete-response recovery through the new queue
integration, active reader dependencies, selective permanent purge and quota
reclamation remain open. No account-wide trash cleanup is allowed. Original
source refs/quarantine/history must stay intact until a separately reviewed
and approved destructive scope is implemented and exercised. Large live
tiers, endurance and both release gates retain their existing blockers.
