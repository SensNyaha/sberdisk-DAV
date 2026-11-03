# v109 — namespace-global finalization RAM and immutable GET admission

Date: 2026-11-03. Implemented in production Go chunkfs and integrated
into the persistent Linux FUSE namespace. Offline regression-tested,
including actual stock Transmission and the production Go SDK against
a loopback-only SberDisk HTTPS simulator.

## Motivation

v108 limits the ordered parallel source reader to four workers with
up to 8 MiB of admitted blocks, followed by an independent 8-MiB
prefetch queue. These limits were **per finalizer**. If multiple
torrent files complete simultaneously, unrestricted per-file
finalization could multiply both buffered data and remote GET
concurrency. v107's shared **SSD spool** quota does not constrain
the memory pipeline used for files above 32 MiB.

## New global admission policy

`pkg/chunkfs/final_ram_budget.go` implements `FinalRAMBudget`
with two separate guards, one instance per exclusively flocked
FUSE namespace:

| Resource | Production default |
| --- | ---: |
| Total fixed finalization RAM reservation | 64 MiB across all files |
| Concurrent immutable-source GET operations | At most 8 across all finalizations |
| Small final (<=8 MiB) reserved accounting | 12 MiB |
| SSD-spooled final (>8–32 MiB) reserved accounting | 8 MiB |
| Parallel cloud-source final (>32 MiB, blocks <=2 MiB) | 24 MiB |
| Sequential cloud-source final (>32 MiB, blocks >2 MiB) | 40 MiB |

The reservation amounts conservatively account for finalizer-owned
prefetch queues, immutable block result buffers, and extra copying.
They **do not** represent a precise operating-system RSS cap: TLS
and HTTP buffers, Go heap overhead, independent 16-MiB mount cache,
kernel FUSE, application staging and the test emulator are additional.
Actual process memory must still be monitored and subjected to real
load tests.

The reservation is acquired before the first verification GET and
before any durable final upload intent. If there is insufficient
available admission capacity, it returns `ErrBudget` immediately.
This failure is safe to retry later because **no cloud POST/session
has been attempted**.

A shared semaphore limits source chunk GETs across every active
finalization, including the independent full-source SHA-256 pass,
small-file prefetch, private SSD spooling and parallel ordered
large-file fetch. While a caller waits for a permit, context
cancellation terminates its wait; permits are always released after
success, error or cancellation. The budget checks cancellation
both before acquiring a permit and after acquisition, before making
the actual provider GET.

The reservation is held until finalization has ended, including
ambiguous upload results, and is returned exactly once via
`sync.Once`. **Local RAM reservation release never clears a durable
uncertain cloud upload intent** and cannot permit a blind second POST
under the same immutable pathname.

## Integration

`pkg/chunkfs/volume.go`: `Options.FinalRAMBudget`, attached to
each Volume. Standalone non-namespace volumes get a private,
conservatively bounded default instance.

`integrations/chunkfuse/namespace.go`: one 64-MiB / 8-GET
`FinalRAMBudget` is created after taking the namespace's
exclusive `.tree-lock`. The pointer is shared with every
new, reopened or tombstoned file volume. This is a **per-mount**
admission controller: unrelated mounts, other machines and
non-finalization application reads are not covered.

`pkg/chunkfs/finalize.go`: all immutable-source reads during
the finalization are transparently wrapped in a
`finalReadLimitedStore`; final file publication and independent
verification retain all existing v90–v108 semantics. Other FUSE
operations are unchanged. No provider endpoint, uploader HTTP
request shape, torrent client or persistent on-disk schema changed.

## Tests

`pkg/chunkfs/final_ram_budget_test.go`:

- 25 concurrent 24-MiB reservation attempts with a 64-MiB limit:
  exactly **2 admitted**, 23 denied. Idempotent release restores
  zero reserved bytes.
- Sixteen concurrent fake provider GET requests with a 3-request
  test cap: exactly three can be active, the rest wait. Cancellation
  releases all workers and tokens.
- Validates reservation cost selection for small RAM, temporary SSD,
  parallel large and sequential large finalizations; rejects
  invalid limit settings.
- Full 34-MiB finalization denied due to a held global RAM
  reservation before the first cloud GET or upload intent.
- A later cloud GET failure after a single multipart POST leaves
  the final in durable quarantine, returns all RAM and GET permits,
  and refuses a second POST.

`integrations/chunkfuse/namespace_final_ram_budget_test.go`:

- Two independent 18-MiB file volumes of the same persistent
  namespace, both using one intentionally reduced 8-MiB
  finalization RAM budget.
- The first multipart is deliberately held. The second file
  fails with `ErrBudget` **before its upload intent**.
- Once the first finishes and releases RAM admission, the second
  file successfully finalizes.
- Both final objects are independently downloaded and checked
  byte-exact, with no retained RAM reservations or GET permits.

Existing v108 34-MiB production SDK -> HTTP session -> TLS loopback
emulator -> ordinary final SHA-256 -> source GC -> restart/readback
also continues to pass with this new global limiter.

## Full regressions and constrained VPS-profile test

Root Go module `go test -race -count=1 ./...`, its
`go vet ./...`, Windows cross-compilation, separate
`integrations/chunkfuse` module race/vet/build, real Linux
kernel FUSE v90–v92 and unmodified stock Transmission
crash/restart test v95 all succeeded:

```
V109_FULL_RACE_SDK_FUSE_STOCK_TRANSMISSION_REGRESSION_PASS
```

Use `scripts/test_v109_ram_get_limited.cmd` to repeat the isolated
test-container run. The container uses `--network none`,
`--cpus=2`, `--memory=2g`, `--memory-swap=2g`, and
`--pids-limit=256`. It verifies cgroup settings and requires
specific passing markers instead of permitting silent skipped tests.

```
V109_SHARED_64MIB_RAM_CONCURRENT_ADMISSION_PASS
V109_GLOBAL_GET_PERMITS_CAP_THREE_AND_RELEASE_ON_CANCEL_PASS
V109_RAM_AND_GET_PERMITS_RETURNED_AFTER_UNCERTAIN_POST_NO_RETRY_PASS
V109_TWO_INDEPENDENT_FUSE_FILES_SHARE_RAM_BUDGET_AND_SAFE_RETRY_PASS
V108_REAL_SDK_HTTPS_34MIB_PARALLEL_FINAL_GC_PASS bytes=35651707 uploads=36 deletes=35 peak_gets=4
V109_CGROUP_MEMORY_PEAK_BYTES
1169342464
V109_2CPU_2G_NO_EXTERNAL_NETWORK_GLOBAL_RAM_GET_PASS
V109_CONSTRAINED_SHARED_RAM_GET_TEST_PASS
```

The observed cgroup peak was **1,169,342,464 bytes (~1.09 GiB)**
for these controlled tests. The mock server deliberately holds
uploaded files in memory and the test process holds fixture copies;
this does not predict production VPS memory at 1-TB scale.

## What remains unverified

No real-provider upload was attempted in v109. The previously
blocked real SberDisk finalization POST was not reissued or evaded.
Real SberDisk source chunks and a quarantined previous upload session
remain untouched.

There is no confirmed provider-side resumable byte-range upload,
append or compose API. Multi-sessions create separate ordinary files,
not segments automatically merged by the provider. The live provider
has not accepted a >32-MiB final through this pipeline, and the
provider's server-side per-object size, long-multipart timeout,
performance/rate limits and Trash quota reclamation remain unknown.

The global GET controller applies to immutable source GETs **inside
finalization**, not downloads issued by other mount reads or the
full normal-file verification `OpenFinal`. It is not a complete
global network egress throttle. As a future enhancement, extend
the shared admission to all readback paths and coordinate global
network/worker limits across separate mounts.
