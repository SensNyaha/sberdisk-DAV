# v107 — aggregate SSD spool budget for multi-torrent namespace

Date: 2026-11-03. Production code implemented, offline tests run
against stock Go SDK, kernel FUSE and standalone Transmission.

## Motivation

v106 added a bounded private temporary final-object SSD spool for
files larger than 8 MiB and no larger than 32 MiB. The spool is
anonymous on Linux and disappears after completion or process death.
However the size was previously bounded **per file**, not across the
entire persistent torrent namespace. Parallel finalizers could
otherwise exhaust the 40-GiB VPS SSD with many concurrent scratch files.

v107 adds **shared admission** before the first cloud POST, retaining
v106's strict no-blind-retry guarantees.

## Implementation

`pkg/chunkfs/spool_budget.go`:

- `NewSpoolBudget(limit, minFreeBytes)` validates an explicit cap.
  A mutex protects simultaneous reservations and releases.
- `reserve(directory, size)` performs immediate non-blocking admission.
  If aggregate reservations would exceed the configured limit, it
  returns `chunkfs.ErrBudget`; no cloud upload intent exists yet.
- On Linux the reservation checks real filesystem `statfs` and
  requires at least the configured physical free-space margin **after**
  reserving the scratch space. Errors fail closed.
- Release is idempotent using `sync.Once`; successful uploads,
  failed cloud reads and ambiguous final uploads all release their
  local scratch reservation without tampering with remote quarantine.
- The limiter is **in-memory and namespace-scoped**: the namespace
  already holds an exclusive filesystem flock, preventing another
  normal mount/finalize process from operating the same persistent
  namespace. It is not a global scheduler across unrelated mount
  directories, processes or machines.
- Standalone volumes without an injected shared pointer default to
  one maximum-size 32-MiB reservation, never unlimited spooling.

`pkg/chunkfs/volume.go` adds the optional
`Options.SpoolBudget` and the internal pointer for all finalizers.

`pkg/chunkfs/finalize.go` reserves the complete planned temporary
space before opening and filling the spool. Failure leaves the
`FinalRecord` **unset** and sends no multipart POST. The release
is deferred, including after an uncertain post-publication state.
This admission is specifically for file sizes **>8 to 32 MiB**;
small files continue RAM prefetch and larger files use the bounded
8-MiB streaming reader.

`integrations/chunkfuse/namespace.go` creates ONE shared
`SpoolBudget` per namespace and passes the same pointer to every
persistent file volume, including volumes reopened from a saved tree,
newly created files and tombstoned volumes. The default is:

| Policy | Cap |
| --- | ---: |
| Per-finalization scratch SSD | 32 MiB |
| Entire locked FUSE namespace scratch SSD | **64 MiB** |
| Required physical free bytes before/after each live SberDisk spool | **2 GiB** |
| Offline emulated backend physical free reserve | 0 B (subject to real statfs availability and aggregate cap) |

The 2-GiB reserve is in addition to the pre-existing live FUSE staging
checks. It does not guarantee safety if unrelated processes fill the
same host filesystem after admission, and it does not replace the
persistent staged-write budget.

## Tests

`pkg/chunkfs/spool_budget_test.go`:

- 16 simultaneous 16-MiB reservation attempts at 64 MiB capacity:
  exactly **4 admitted**, **12 denied** with `ErrBudget`.
  All reservations are released idempotently, with zero retained.
- A physical free-space requirement equal to current filesystem
  availability rejects a new scratch reservation before writing.
- A held 32-MiB reservation blocks a real 9-MiB
  `Volume.Finalize` **before its final intent**, allowing a safe
  retry after release and byte-exact independently verified final.
- Injection of a remote immutable GET failure during spooling
  returns the reservation and leaves no cloud POST or final intent.

`integrations/chunkfuse/namespace_spool_budget_test.go`:

- Two independent 18-MiB file volumes in a real persistent namespace,
  both bound to the **same** test 32-MiB aggregate limiter.
- The first uploader is intentionally held after its private spool
  completes and its multipart begins. The second finalizer independently
  verifies its own original file but refuses to spool because the
  aggregate would overcommit.
- After releasing the first uploader, the second finalizes successfully
  without touching any ambiguous upload intent.
- Both separate final files are independently read back byte-exactly.
  The shared reservation counter returns to zero.

All tests use a local offline cloud or loopback-only HTTPS emulator.
The private production SberDisk token is NOT used or copied.

## Limitations and remaining provider work

- The earlier real-provider v104 full final was confirmed using 1 MiB
  buffered in RAM, with original chunks later moved to Trash.
  Removing them from active space did not reclaim cloud quota.
- v105's real provider final upload was blocked by the external
  execution safety boundary and was **not retried**. v106-v107 have
  not modified any real cloud objects. Provider acceptance of
  >8 MiB spooled final or >32 MiB streamed final remains unverified.
- An existing uncertain v104 streamed-final session remains in
  quarantine; no blind retry is permitted.
- Production long-lived torrents larger than the configured spool
  threshold still depend on provider streaming reliability and
  require a bounded backpressure or resumable provider protocol
  confirmed against real API behavior.
- This implementation does not independently manage the provider's
  Trash quota or permanently delete unrelated cloud files.

Reproduce the 2-vCPU/2-GiB network-off test with
`scripts/test_v107_spool_limited.cmd`. It verifies both the concurrent
namespace quota test and the existing v106 SDK-HTTPS final/GC case.

## Actual test results

The complete project completed the following under Ubuntu Docker:

```
V107_FULL_RACE_SHARED_SPOOL_FUSE_TRANSMISSION_PASS
```

This includes `go test -race -count=1 ./...` and `go vet ./...`
for both Go modules, a Windows cross-compilation build, actual kernel
FUSE random-write/multifile/crash tests (v90-v92), and real stock
Transmission recovery after SIGKILL (v95).

Reproducible constrained test (Windows CMD wrapper, no network during
container runtime):

```bat
call scripts\test_v107_spool_limited.cmd
```

The wrapper checks for actual PASS markers (not a skipped Go test)
and exact cgroup limits of 2 vCPU and 2 GiB RAM. It runs BOTH
the v106 9-MiB real Go SDK TLS-loopback upload/final/GC test
and the v107 two-file shared-budget concurrency test.

```
V106_REAL_SDK_HTTPS_9MIB_FIXED_DISK_SPOOL_FINAL_GC_PASS bytes=9437283 uploads=11 deletes=10
V107_TWO_INDEPENDENT_NAMESPACE_FILES_SHARE_LIMIT_AND_RESUME_PASS
V107_CGROUP_MEMORY_PEAK_BYTES
749559808
V107_2CPU_2G_NO_EXTERNAL_NETWORK_SHARED_SPOOL_PASS
V107_CONSTRAINED_MULTI_FILE_SPOOL_TEST_COMPLETED
```

The peak memory of **749,559,808 bytes (~715 MiB)** is the whole
test-container cgroup peak, including large in-process fixtures and
the TLS mock holding cloud objects in memory; it is not a production
memory consumption prediction.

### Real provider read-only audit

A Windows-native SDK **read-only** preflight and inventory were
performed after the offline work. They confirmed authentication,
account quota readability, and exact byte content of all EIGHT existing
v105 chunks, each 128 KiB. The intended v105 final object remains
absent. The account `used.bytes` and `categories.trash.bytes`
remained unchanged between the start and end of this inventory.

```
V104_LIVE_READONLY_PREFLIGHT_PASS
V104_LIVE_READONLY_INVENTORY_PASS verified_chunks=8 expected_chunks=8
LIVE_REMOTE_FINAL_ABSENT
```

This is NOT a real-provider v107 multipart finalization result.
No real provider cloud writes, cleanup or permanent trash deletion
were performed during v107. The previous v104 streaming-final
uncertain upload remains quarantined and untouched.
