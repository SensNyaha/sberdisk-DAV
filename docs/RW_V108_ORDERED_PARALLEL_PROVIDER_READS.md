# v108 — ordered, bounded parallel cloud reads for large ordinary final files

Date: 2026-11-03. This version implements a **four-worker,
SHA-256-verified, ordered immutable-chunk reader** for final files
above the existing 32-MiB local SSD spool threshold. It uses only
the established SberDisk API contract and does not claim the provider
supports a segmented / resumable ordinary-file upload protocol.

## Protocol investigation — important conclusion

Existing read-only public JavaScript research in
`SBERDISK_FRONTEND_JS_API_AUDIT_20261102.md` and
`SBERDISK_JS_API_AUDIT_V2_20261102.md` found:

1. The frontend creates an upload session with
   `POST https://upload.sberdisk.ru/upload/session` or an array of
   independent sessions via `POST /upload/multisessions`.
2. For each file it sends **one** multipart FormData body containing
   the entire file to `POST /upload/file/{sessionId}`.
3. The browser frontend rejects files larger than
   10,485,760,000 bytes (~9.77 GiB). This is a CLIENT threshold,
   **not** evidence of a validated server maximum.
4. The public upload call sites studied do **not** show
   `Content-Range`, `partNumber`, `chunkSize`, server-side
   `compose`/`append`, or a way to resume the byte offset
   within an ordinary upload. `multisessions` means several
   separate files, **not reassembly of one file from partial POSTs**.

Consequently, v108 does **NOT** invent an upload-part endpoint, send
unknown POSTs, claim that resuming multipart upload works, or try to
store one huge torrent file as many unjoined permanent cloud objects.
The ordinary final remains **one independently verified object**,
with original chunk objects separately eligible for controlled GC.

## Implementation

New `pkg/chunkfs/parallel_source.go`:

- A maximum of **four simultaneous GET workers**, plus a dispatcher
  and ordered consumer.
- At most 8 MiB of admitted chunk payloads in the reordering layer,
  including fetched-but-not-consumed blocks. Memory used by HTTP
  transport copies, Go runtime and the separately bounded LRU
  read-cache is additional.
- A token is acquired before a chunk is scheduled and released only
  once its logical bytes are consumed. Network concurrency and
  read-ahead do not grow with file size.
- Remote `Get` results are required to match the **full immutable
  block length** and the persisted SHA-256. Bad bytes are never
  delivered. Failure is terminal: later `Read` calls cannot silently
  skip a corrupt block.
- Future blocks may finish out of order, but the consumer exposes
  only the original POSIX byte order. Missing/sparse blocks return
  zero bytes; the last padded block is trimmed to the exact logical
  byte length.
- On cancellation, workers use the canceled context, stop scheduling,
  and release their goroutines.
- Parallel reading is used only if the immutable cloud block size is
  at most **2 MiB**. Larger blocks fall back to the previous
  sequential source to avoid excess memory use.

The total final upload pipeline for a >32-MiB file is:

```text
immutable SberDisk chunks
   -> 4 concurrent verified GETs (<=8 MiB of admitted block payloads)
   -> ordered POSIX reader
   -> existing fixed 8-MiB prefetch queue
   -> production SDK: one whole-file multipart POST
   -> independent final GET + SHA-256
   -> separately approved source-chunk GC
```

The ordinary one-file multipart POST is still subject to provider
timeouts, backpressure, quota, and undocumented size/expiry limits.
Parallel source GETs reduce serial latency but **do not** guarantee
the server will accept a massive multipart stream.

New `pkg/chunkfs/counted_source.go` records exactly how many ordered
source bytes were actually consumed, rather than reading concurrent
non-atomic source fields while the background prefetch producer runs.

`Volume.Finalize` chooses:

| Final size / immutable block size | Method |
| --- | --- |
| Up to 8 MiB | Fixed RAM prefetch |
| >8 through 32 MiB | Private <=32-MiB SSD spool from v106/v107 |
| >32 MiB, source blocks <=2 MiB | v108 four-worker ordered GET + fixed RAM prefetch |
| >32 MiB, source blocks >2 MiB | Previous sequential GET + fixed RAM prefetch |

All branches verify the full trusted digest BEFORE creating a final
upload intent. A failed warm step creates no multipart POST. Once a
POST might have begun, uncertain outcomes remain durably quarantined
and are never automatically retried.

## Offline test coverage

`pkg/chunkfs/parallel_source_test.go` verifies:

- A 36-block (35 MiB + 1,357 B) source remains byte-exact across
  concurrent unordered GET completion. Four GETs can overlap while
  the admitted workload never exceeds four blocks.
- An injected corrupted source chunk is stopped at its block boundary
  and cannot be skipped by subsequent reads.
- Worker cancellation with slow simulated GET returns promptly.
- Sparse zero-fill and partial final blocks match standard
  `chunkfs.Stream` logical semantics.
- Invalid or oversized parallel blocks are rejected.

`pkg/chunkfs/parallel_final_fault_test.go` verifies:

- Corruption in the initial prefetch window returns `ErrCorrupt`
  **before any final intent or cloud POST**.
- A later immutable GET failure, after multipart has begun, leaves
  the exact final name in the durable **uncertain** state.
- Reinvoking `Finalize` cannot send a second POST.
- The original staged/cloud content remains readable after the
  simulated failure.

`integrations/chunkfuse/backend_parallel_final_sdk_integration_test.go`
uses the **actual production Go SDK**, exactly named official HTTPS
destinations routed exclusively to an in-process local TLS server,
with no SberDisk login cookie or external network. This is more than
a mock of the finalizer alone: it exercises SDK upload sessions,
whole-file multipart Content-Length, authenticated-style readbacks,
SHA-256 verification, source chunk cleanup and persistent volume
reopen.

A successful run reported:

```
V108_REAL_SDK_HTTPS_34MIB_PARALLEL_FINAL_GC_PASS
bytes=35651707 uploads=36 deletes=35 peak_gets=4
```

The final cloud emulator contained **one normal file**, no temporary
source chunks, and no pending SDK upload sessions. Byte-for-byte
readback succeeded after volume restart.

To rerun under the target VPS limits:

```bat
call scripts\test_v108_parallel_limited.cmd
```

The container runtime is strictly `--network none`, 2 vCPU,
2 GiB memory and a bounded process count. It must find PASS markers
for both early/late error quarantine and the actual SDK 34-MiB case;
mere skipped tests do not count as acceptance.

## What is still NOT proven

- There has been no real SberDisk provider final upload in v108.
  A previous real-provider finalization request was blocked by an
  execution safety boundary; it was not repeated through alternate
  tooling. Existing user-owned test data remain untouched.
- A 34-MiB HTTPS emulator is not proof that a single 10-, 50-,
  or 100-GiB ordinary file can be uploaded to SberDisk.
- There is still no confirmed native server-side compose or
  resumable part-upload endpoint. It would be misleading to promise
  arbitrary-size final files without provider-side confirmation.
- Real soft-delete moves temporary chunk files into Trash without
  immediately recovering account quota; safe selective permanent
  deletion still requires a trusted, exact original-ID receipt and
  a permitted provider operation.
- The multi-worker reader increases request concurrency and must
  be monitored for provider throttling, 429, timeouts and bandwidth
  effects during an authorized long-running provider acceptance.
- The production memory limit is 2 GiB, so realistic large-file
  tests, bounded bandwidth measurements and final provider upload
  acceptance remain necessary.

The design leaves the stock torrent client unchanged. Transmission
writes into the FUSE destination directory; only the FUSE / cloud
storage layer handles staged chunks and final cloud objects.

## Verified full regression and constrained run

The full suite finished with this exact marker:

```
V108_FULL_RACE_SDK_KERNEL_FUSE_TRANSMISSION_REGRESSIONS_PASS
```

This included race-detected root SDK/chunkfs/chunkmerge tests,
`go vet` in both modules, Windows cross-compilation, actual
Linux kernel FUSE random writes / multifile / crash recovery
(v90-v92), and **unmodified Transmission** crash/restart
and byte-exact final verification (v95).

The reproducible container command:

```bat
call scripts\test_v108_parallel_limited.cmd
```

The runner checked the actual cgroup caps of 2 vCPU and
2 GiB RAM; it explicitly required the early-corruption and
late-no-retry markers as well as the normal 34-MiB SDK HTTPS
finalization marker. Runtime external network was disabled.

```
V108_EARLY_PARALLEL_CORRUPTION_FAILS_BEFORE_POST_PASS
V108_LATE_PARALLEL_READ_FAILURE_ONE_POST_NO_BLIND_RETRY_PASS
V108_36_BLOCK_ORDERED_PARALLEL_GET_BYTE_EXACT_PASS peak_concurrent=4
V108_REAL_SDK_HTTPS_34MIB_PARALLEL_FINAL_GC_PASS bytes=35651707 uploads=36 deletes=35 peak_gets=4
V108_CGROUP_MEMORY_PEAK_BYTES
1119313920
V108_2CPU_2G_NO_EXTERNAL_NETWORK_PARALLEL_SDK_PASS
V108_CONSTRAINED_PARALLEL_FINAL_ACCEPTANCE_PASS
```

The cgroup peak was **1,119,313,920 bytes (~1.04 GiB)**.
It includes the test process, full original and downloaded
34-MiB arrays, and in-process HTTPS emulator storage/copies.
It is **not** a measured production memory footprint nor a
guarantee of safe global memory consumption with numerous
simultaneous large-file finalizers.

The four-worker admission bound is **per finalizer**; aggregate
RAM usage and HTTP concurrency across all simultaneous
large files still needs an explicit mount-global limiter.
The existing v107 global SSD spool budget does not cover
v108's concurrent in-memory workers.
