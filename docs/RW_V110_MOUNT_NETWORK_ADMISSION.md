# v110 — mount-wide backend request and application-bandwidth admission

Date: 2026-11-03. Implemented in production Linux FUSE namespace and
tested against the actual Go SDK using an isolated, loopback-only TLS
SberDisk emulator. No real-provider mutation was attempted.

## Problem

v109 controlled up to eight concurrent immutable source GETs **inside
finalization** and reserved up to 64 MiB of finalizer-managed buffers.
It did not constrain a normal FUSE `ReadAt`, new immutable chunk
upload, ordinary completed-file `OpenFinal` or `ReadFinalAt`,
post-publication garbage collection, or another independent client
read operation. Many active torrent files could therefore bypass
the finalization-specific gates.

v110 adds a second, namespace-wide network layer below the existing
shared LRU cache and above the production SDK/guarded transfer-budget
Store. It limits **logical backend operations**, not the number of
individual HTTP requests that one SDK method performs.

## New policy

By default, each independently locked FUSE namespace gets:

| Setting | Default | CLI |
| --- | ---: | --- |
| Concurrent backend Store operations | **8** | `-network-max-requests` (1..64) |
| Aggregate application-payload pacing | **16 MiB/s** | `-network-rate-mibps` (1..1024) |
| Token-bucket burst | 64 KiB | Internal constant |
| Pacing/read chunk | 64 KiB | Internal constant |

The rate applies to all active file volumes in ONE mount, for FUSE
source reads and completed-file reads as well as new chunk uploads,
ordinary final uploads and range reads. A network quota refusal does
NOT automatically retry an unknown provider POST.

**This is not a precise WAN bandwidth shaper:** TLS/HTTP headers,
response metadata, SDK session creation, connection behavior and
server-side traffic are not byte-counted. A `Store.Get` returns a
whole immutable object atomically, so the wrapper **pessimistically
paces the known block size before dispatch**, limiting the
application's request-admission average rather than instantaneous
socket receive throughput. The same principle applies to range reads.
For streaming final uploads and downloads, the wrapper rates source
`Read` calls directly in <=64-KiB increments.

The limiter does not guarantee exact per-second quotas for arbitrary
network traffic generated outside the FUSE namespace (browser,
credential preflight, other processes or other mounts).

## Implementation

New `pkg/chunkfs/network_budget.go`:

- `NetworkBudget`: shared semaphore for concurrent backend calls.
  Cancellation before acquisition or before dispatch returns the
  appropriate context error.
- A single monotonic, mutex-protected token bucket controls
  aggregate application-payload pacing in <=64-KiB increments.
  Cancellation during a long wait releases the operation permit.
- `NetworkStore`: a Store/FinalStore/GCStore wrapper which covers
  `PutOnce`, `Get`, `PutStreamOnce`, `OpenFinal`,
  `ReadFinalAt`, `FinalSize`, `DeleteChunk`, `ChunkExists`.
- Final stream permits are held for the **entire open reader
  lifetime**, then released exactly once by `Close`.
  A request that fails to open its stream also releases its permit.
- Upload stream permits are held through the complete SDK
  `PutStreamOnce`, with the outgoing body paced as the SDK reads it.
- No hidden retry, change to upload-session protocol or relaxation
  of SberDisk sandbox and durable mutation guards.

`integrations/chunkfuse/namespace.go` injects ONE budget/wrapper
for the namespace: `NetworkStore(TransferBudget/SDK) -> ReadCache
-> file Volumes`. All new, restored and tombstoned volumes share
the same instance. The identity of the backend is validated BEFORE
wrapping, retaining the existing cloud-sandbox scope checks.

`pkg/chunkfs/transfer_budget.go` adds `FinalSize` forwarding,
which reserves a zero-payload metadata attempt in the existing
durable cloud test admission ledger before making the remote call.
The v110 network Store also permits and accounts for this metadata
operation.

`integrations/chunkfuse/main.go` accepts two explicit CLI flags.
For example, to request at most four backend operations and 8 MiB/s
in the existing guarded multi-file mount:

```text
-network-max-requests 4 -network-rate-mibps 8
```

The default remains eight and 16 MiB/s. Invalid values cause an
immediate startup refusal, not an unbounded policy.

`integrations/chunkfuse/tree_fuse.go` logs the configured policy
on mount and prints `CHUNKFS_NETWORK_ADMISSION_STATS` at unmount:
peak and current logical operations, admitted application bytes,
and rate. No token, private file path or cloud filename is logged
by the limiter.

## Tests

`pkg/chunkfs/network_budget_test.go`, with `-race`:

1. Two held GETs with a two-permit gate block a concurrent cloud GC
   operation until its context expires. After release, delete and
   existence queries work, with no permit leak.
2. An opened normal final-file read stream holds the single
   available permit until its `Close`, including idempotent close.
3. Two concurrent uploads of 128 KiB each with one shared 512-KiB/s
   token bucket take about 377 ms together, meeting the conservative
   admitted-byte lower bound. Aggregate admitted bytes total 256 KiB.
4. Cancellation while the rate limiter waits prevents the
   underlying cloud upload call from being invoked.
5. Ordinary final upload, metadata size and Range-read routes
   all pass through the limiter, without duplicate final POST.
6. Bad concurrency/rate settings are rejected.

`integrations/chunkfuse/backend_network_budget_sdk_integration_test.go`:

- Production SDK against a local TLS mock on OFFICIAL hostnames
  forcibly mapped to `httptest` listener. External destinations
  are rejected. No real account credential enters Docker.
- Creates the real persistent FUSE namespace, uploads four
  immutable blocks, closes/reopens the namespace and proves
  uncached FUSE reads consume backend application admission.
- Repeated reads of the same immutable blocks are served by
  the shared LRU cache without extra backend budget.
- Publishes one ordinary final file, verifies exact SHA-256,
  deletes four source objects, and independently reads
  the final file through FUSE. Only one final remains.
- Tests a custom `networkPolicy` override and fail-closed
  rejection of a zero-value policy.

```
V110_SHARED_NETWORK_PERMITS_COVER_GET_AND_GC_PASS
V110_FINAL_DOWNLOAD_STREAM_HOLDS_SINGLE_PERMIT_UNTIL_CLOSE_PASS
V110_SHARED_APPLICATION_BANDWIDTH_256KIB_PASS
V110_RATE_ADMISSION_CANCELLED_BEFORE_REMOTE_POST_PASS
V110_FINAL_UPLOAD_AND_RANGE_NETWORK_PACING_PASS
V110_REAL_SDK_HTTPS_NAMESPACE_ALL_IO_NETWORK_GATED_PASS uploads=5 deletes=4 payload_admitted=1310862 peak_requests=1
V110_MOUNT_NETWORK_POLICY_OVERRIDE_AND_FAIL_CLOSED_PASS
```

## Full regression and constrained VPS target test

Passed root and FUSE integration module `go test -race -count=1
./...`, `go vet ./...`, Windows cross compilation, kernel FUSE
v90/v91/v92 crash/restart and unmodified stock Transmission v95
crash/restart and byte-exact full-file verification:

```
V110_FULL_RACE_SDK_FUSE_TRANSMISSION_NETWORK_REGRESSION_PASS
```

Reproducible constrained test:

```bat
call scripts\test_v110_network_limited.cmd
```

The runtime container is `--network none --cpus=2 --memory=2g
--memory-swap=2g`. It verifies explicit passing markers for
both v110 network operations and the existing v108 34-MiB
SDK whole-file final and GC integration. cgroup limits are asserted.

```
V108_REAL_SDK_HTTPS_34MIB_PARALLEL_FINAL_GC_PASS bytes=35651707 uploads=36 deletes=35 peak_gets=4
V110_REAL_SDK_HTTPS_NAMESPACE_ALL_IO_NETWORK_GATED_PASS uploads=5 deletes=4 payload_admitted=1310862 peak_requests=1
V110_CGROUP_MEMORY_PEAK_BYTES
1119711232
V110_2CPU_2G_NO_EXTERNAL_NETWORK_ALL_IO_PASS
V110_CONSTRAINED_NETWORK_ADMISSION_TEST_PASS
```

Peak cgroup memory **1,119,711,232 bytes (~1.04 GiB)** includes
the in-process HTTPS cloud emulator, complete test fixture arrays
and Go runtime. It does not predict peak memory for huge
real-provider torrent downloads.

## Remaining acceptance gates

- No v110 cloud write/delete was executed on the **real** SberDisk.
  The original v104 failed streamed-final upload remains in
  quarantine; the previously blocked provider final POST was
  not reattempted by an alternate route.
- No confirmed server-side upload-part resume, append or compose
  endpoint. A whole-file final upload above 32 MiB has been proven
  against a TLS emulator, not on the live provider.
- The provider's soft-delete moves source chunks into Trash and
  does not immediately return account quota. Selective permanent
  deletion remains separately guarded and is not exercised here.
- Global logical network concurrency applies only to FUSE Store
  operations under ONE namespace. Internal SDK requests are not
  individually counted and unrelated mounts have separate gates.
  System-wide socket traffic policing requires OS-level facilities.
- For large immutable `Get` and Range operations the admitted
  application byte rate is a conservative precharge and should
  not be interpreted as a precise NIC-level cap.

No torrent client was reimplemented; stock Transmission remains
the supported test client writing into the FUSE destination path.
