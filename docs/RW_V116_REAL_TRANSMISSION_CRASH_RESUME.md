# v116 — stock Transmission crash/recheck on real-provider FUSE

Date: 2026-11-16. **One bounded real-provider client crash/recheck case passed.**
This does not establish simultaneous FUSE/client hard-crash recovery or full v1.

## Harness correction and offline evidence

The original 1-MiB fixture failed its partial-state guard in three offline
runs. The diagnostic run observed exactly 524,288 response body bytes,
one active webseed request for `bytes=0-1048575`, no file-volume manifest
and zero backend payload admission. HEAD support and disabling the fixture
client's cache did not resolve that deadlock.

Transmission 4.0.5 publishes fetched blocks from its HTTP completion
callback; it requests contiguous batches of up to 256 protocol blocks
(4 MiB). The gate was stopping its only response before completion.
The fixture now exceeds a batch: **8 MiB**, with a 4-MiB aggregate response
gate and 256-KiB torrent pieces/backend blocks. The first batch can finish
while the other half remains unavailable. This follows the observed Range
and the [upstream 4.0.5 implementation](https://raw.githubusercontent.com/transmission/transmission/4.0.5/libtransmission/webseed.cc),
not an invented SberDisk endpoint or a modified torrent client.

Two corrected offline executions passed with actual kernel FUSE, stock
Transmission, `-race`, 2 CPU/2 GiB/zero swap and external networking disabled:

- Direct focused test: 28.25 seconds, 10 verified reusable source pieces,
  4,980,736 resumed webseed body bytes, verified ordinary final.
- Reproducible `scripts/test_v116_transmission_crash_limited.cmd`:
  28.28 seconds, the same reuse/body counts; cgroup peak 164,696,064 bytes.
  The script requires all positive markers so a skipped test cannot pass.
- Full module `go test -race` including the new opt-in case: 78.302 seconds;
  vet, current production CLI build and gofmt diff check passed.

The preceding usage-limit failure of automatic approval review was resolved.
Docker availability was checked again before resuming execution. No alternate
launcher or review bypass was used. Earlier failed runtimes were terminal;
no job was restarted merely because an observation timed out.

## Real scenario and safeguards

A fresh unique v116 disposable root and exclusive persistent fixture were
reserved. Independent Windows read-only preflight confirmed that root was
absent, authorization and TLS worked, and available quota was
**1,087,146,411,145 bytes**, Trash **115,956,433 bytes**.

The live runtime has 2 CPU/2 GiB/zero swap, a read-only root filesystem and
private persistent data volume. Only the service JWT enters a 0600 tmpfs
file; no SSO profile/cookie is copied. Provider TLS validation stays enabled.
The actual production SDK, immutable block backend and kernel FUSE are used.
The private torrent uses a loopback webseed/tracker with no external peers,
DHT/PEX/LPD/port forwarding disabled and fixture client cache disabled.

The fixed logical-file ceiling is 16 MiB, per-file dirty stage 1 MiB,
namespace stage 2 MiB, persistent transfer admission **150,000,000 bytes**,
and network admission four logical operations / 4 MiB/s. Admission counters
are application payload reservations, not exact TLS wire measurements.
The ledger, journal and namespace must never be reset to replay this run.

Before crash, the injector freezes its OWN Transmission process and waits
for a stable manifest, zero immutable pending intent and zero SDK pending
markers. It fsyncs an exclusive receipt, sends one SIGKILL only to that owned
client and verifies the signal wait status. It waits for the old webseed
requests to terminate before restarting. A timeout alone is not termination.
Cleanup will not release more webseed data or replace a mount if the exact
client's termination is unconfirmed.

**FUSE is gracefully unmounted/remounted here.** This is a real torrent
client crash/recheck, not a simultaneous hard FUSE crash or a mid-POST kill.
The new namespace/cache reopens the same durable cloud/dirty state. It
compares complete saved pieces against the independent fixture before
starting stock Transmission with the same torrent/config/data and `-v`.
Completion requires fewer resumed webseed bytes than a whole redownload,
old verified source refs unchanged, explicit fsync, full SHA-256, fresh-mount
full SHA-256 and production ordinary-final verification. No cleanup/GC or
cloud delete action exists in this harness.

## Terminal real-provider result

The sole live test was observed through its original handle to terminal
**exit 0 in 455.21 seconds**. Its actual checkpoints:

```text
V116_STOCK_TRANSMISSION_SIGKILL_CONFIRMED cloud_blocks=10 dirty_records=49 webseed_body_bytes=4194304
V116_FRESH_FUSE_PARTIAL_PIECES_VERIFIED pieces=10
V116_STOCK_TRANSMISSION_CRASH_RESUME_FSYNC_COLD_SHA_FINAL_PASS bytes=8388608 reused_pieces=10 resumed_webseed_bytes=4980736 reserved_bytes=52953088 operations=140
--- PASS: TestV116RealProviderTransmissionCrashResume (455.21s)
PASS
```

All 10 committed 256-KiB pieces matched the independent original after a
new namespace/cache. The resumed client received **4,980,736 bytes (4.75 MiB)**
of webseed response body rather than redownloading the whole 8 MiB. It
reused additional valid local dirty data; only the 10 cloud-backed pieces
are counted by the explicit minimum reuse assertion. Every one of those
old committed block keys/hashes remained unchanged at completion.

After completion, Transmission exited cleanly. Explicit fsync and full
FUSE SHA-256 passed. A further new namespace/cache read all 8 MiB with
32 remote cache misses and again matched the independent hash. After
unmounting, the production finalizer published the ordinary file and
independently downloaded/verified it. No source pruning was performed.

Fixture and ordinary-final SHA-256:
`abe17e9bccaa15dea801d6fee7e611c41d9ba6f4a002d65a2276f0daff6d3040`.

Independent preserved-state inspection found exactly 32 active block
references, zero retired refs, zero dirty records, no immutable pending
intent, no SDK journal files and `Final.Verified=true`. The retained
`result.json` records 140 logical operations and **52,953,088 reserved
payload bytes** under the unchanged 150,000,000-byte cap.

Independent Windows read-only quota measurements:

| Measurement | Bytes |
| --- | ---: |
| Available before | 1,087,146,411,145 |
| Available after | 1,087,129,633,929 |
| Difference | 16,777,216 |
| Retained sources (32 x 256 KiB) | 8,388,608 |
| Retained ordinary final | 8,388,608 |
| Trash, before and after | 115,956,433 |

The quota difference exactly equals sources plus final. The actual live
cgroup peak was **54,837,248 bytes**, measured for this non-race case;
`memory.swap.max=0` was confirmed. It is not an arbitrary workload/RSS
guarantee. No upload retry, source reset, cloud deletion or Trash mutation
was used to obtain the result. All earlier uncertain cases remain untouched.

After terminal PASS, process inspection confirmed no Transmission/test
writer remained, the FUSE mount was absent (mountpoint exit 32), and the
dedicated runtime was stopped to discard its tmpfs JWT. The named data
volume, source fixture, immutable refs, namespace/budget and exclusive
receipts remain available for inspection. They are private local state,
not material for a source/release archive.

## Remaining scope

Full v1 is incomplete. Real mid-body/session-creation crashes, pending-FUSE
reconciliation, simultaneous client/FUSE hard crash, multi-GB/concurrent
workloads, source pruning/final-only FUSE reads, automatic SSO renewal,
outbound-only NAT acceptance and ordinary rclone RW remain open.
