# v114 — real-provider large parallel final publication

Date: 2026-11-16. This is one bounded real-provider acceptance case,
not a production-scale or full v1 acceptance claim.

## Actual test

The opt-in Linux test `TestV114RealProviderLargeParallelFinal` writes an
independent random **33 MiB + 99 bytes (34,603,107 bytes)** through the real
SberDisk FUSE backend. Every 1-MiB write is explicitly fsynced. The final
99 bytes occupy a padded immutable block, giving 34 source objects of
1 MiB each. The test unmounts and constructs a new namespace/cache before
reading and hashing the complete logical file from the provider.

After unmounting again, it calls the production `Volume.Finalize` with the
independent fixture's size and SHA-256. Because the size exceeds the
32-MiB disk-spool threshold and blocks are at most 2 MiB, this executes
the bounded four-worker ordered remote source with the 8-MiB multipart
prefetch. It does not substitute a local whole-file upload for that path.

The ordinary final passes the finalizer's independent verification,
a second full remote SHA-256 read, and three positional reads: across a
block boundary, at 16 MiB + 123, and the last 99 bytes.

Fixture SHA-256:
`ae9cd2540eb2d8dcbdec7d2e358faa172224fcf182e46c0b29ddd257cd31a85a`.

Observed terminal result (exit 0, 1,059.87 seconds):

```text
V114_REAL_PROVIDER_33MIB_PARALLEL_FINAL_SHA256_RANGE_PASS bytes=34603107 reserved_bytes=282069388 operations=176 peak_logical_requests=5
V114_REAL_PROVIDER_LARGE_ACCEPTANCE_COMPLETE_SOURCES_RETAINED
--- PASS: TestV114RealProviderLargeParallelFinal (1059.87s)
PASS
```

The preserved manifest independently has 34 block references, zero
retired blocks, zero dirty records, no pending immutable operation, and
an ordinary final with `Verified=true`, `Pruning=false`, `GCDone=false`.
The SDK journal contains no pending files. FUSE was unmounted and no
test writer remained before stopping the dedicated runtime.

## Limits, quota and credential handling

The dedicated runtime had 2 vCPU, 2 GiB RAM, zero swap and a read-only
root filesystem. The actual cgroup peak was **119,848,960 bytes** for
this non-race live run. This is a measurement of one case, not a memory
guarantee for arbitrary concurrent workloads.

The unchanged persistent transfer ledger ended at **282,069,388 reserved
payload bytes / 176 logical operations**, below its 350,000,000-byte cap.
The shared network policy allowed eight logical operations and 8 MiB/s;
observed peak logical admission was five. These counters do not measure
exact concurrent HTTP requests or TLS wire bytes. Repeated integrity
reads contribute to reserved payload, whereas retained storage counts
each source/final object only once.

Independent Windows read-only API quota probes used normal TLS validation:

| Measurement | Bytes |
| --- | ---: |
| Available before | 1,087,216,927,980 |
| Available after | 1,087,146,673,289 |
| Difference | 70,254,691 |
| Retained source blocks (34 x 1 MiB) | 35,651,584 |
| Retained ordinary final | 34,603,107 |
| Trash, before and after | 115,956,433 |

The quota difference exactly matches sources plus final. No source,
ordinary final, old uncertain upload or Trash object was deleted.
The unique disposable root and one-use local fixture/receipt remain
available for inspection; neither was reset on an observation timeout.

The existing SberDisk JWT still worked. Only that service credential was
provided to a private tmpfs file (0600), not a browser/SSO profile. TLS
validation stayed enabled throughout; this run provides no evidence of
a revoked server certificate and required no bypass. The runtime was
stopped afterwards to discard its tmpfs credential, retaining the named
data volume. The SDK scope restricts paths in software; the account JWT
itself is not cryptographically restricted to the test directory.

## Diagnostic correction and regression

Chunkfs now preserves underlying provider errors with `%w` alongside
`ErrPending`, allowing typed HTTP/transport/protocol diagnosis through
the uncertainty wrapper. FUSE emits only whitelisted status/stage/cause
fields. It never logs raw provider errors, URLs, operation text, session
identifiers, credentials or cloud paths. Pending uncertainty takes
precedence over wrapped cancellation/budget errors and still returns EIO.

Negative tests cover preserved 429/503/401 error chains, no second upload
after an uncertain outcome, recovery by read-only verification, redaction
of hostile diagnostic strings and EIO precedence. Full offline root and
chunkfuse module `go test -race` / `go vet` passed, including actual kernel
FUSE and stock Transmission tests against loopback fixtures. The live
test skips by default and additionally requires explicit write opt-in,
an exact unique v114 scope, private credential file and exclusive fixture
directory creation. Failure preserves state instead of replaying uploads.

## Still open

This proves one actual >32-MiB finalization, not multi-GB/torrent-scale
throughput, concurrent large-file acceptance, or a final-only FUSE read
after source pruning. Sources remain intact. Real in-flight uncertain
POST crash/reconciliation, real Transmission crash/resume, automatic SSO
renewal, full outbound-only NAT acceptance and ordinary rclone RW remain
unverified. Full v1 is incomplete.
