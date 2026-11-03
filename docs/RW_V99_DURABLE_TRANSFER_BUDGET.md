# v99 — durable total cloud payload admission budget

Date: 2026-11-03.

## Problem

The v94/v98 cloud test guard caps each logical file at 100,000,000
decimal bytes, but torrent write amplification can move more bytes
over the network than the logical file size. Read-modify-upload
cycles, source SHA verification, final streaming upload, independent
final object readback and later verification all create additional
remote traffic. A cap on individual files does not constrain repeated
cloud transfers across multiple files and restarts.

## Implemented

`pkg/chunkfs/transfer_budget.go` introduces `TransferBudget`,
a write-ahead, durable application-payload admission wrapper over
`Store`, `FinalStore` and `GCStore`.

It keeps `state/transfer-budget.json` with a version, exact
test sandbox identity, immutable configured limit, pessimistically
reserved bytes and attempted-operation count. An exclusive kernel
lock prevents simultaneous writers, and each mutation uses a
mode-0600 temporary file, fsync, atomic rename and parent-directory
fsync **before** the remote operation is admitted.

- `PutOnce`: reserves immutable chunk payload length before cloud POST.
- `Get`: reserves the configured full immutable block size before
  a remote GET; a returned object larger than that configured size
  is rejected. The live SDK adapter now uses exactly the same
  configured block size, refusing oversized metadata before
  downloading any bytes.
- `PutStreamOnce`: reserves the declared final complete-object
  payload size before starting the streaming multipart POST.
- `OpenFinal`: queries the independently observed final object's
  size and reserves that entire content length before a full-file
  verification GET. The SDK's metadata lookup itself is not a body
  transfer reservation.
- `ReadFinalAt`: reserves the maximum requested ranged result length.
- `DeleteChunk`/`ChunkExists`: reserve an operation slot but zero
  application payload bytes (the service may send metadata over
  the wire, still not covered by this byte counter).

**Reservations are never refunded, even on timeout, failure,
interrupted HTTP transport or process crash.** This is intentionally
conservative, because a lost reply does not prove that the server
did not receive the bytes. A cancelled context *before* the reservation
is persisted consumes nothing. The journal survives unmount, process
restart, or a cloud operation that later needs read-only
reconciliation.

A replacement ledger is REFUSED when an existing `tree.json` is
present. Changing the sandbox or raising/reducing the original
configured cap with the same journal is REFUSED. Existing v94-v98
cloud state without a transfer-budget ledger requires an explicit
reviewed migration, not implicit counter reset.

`NewTransferBudget` has a hard absolute safety maximum of
1,000,000,000 decimal reserved application payload bytes and
50,000 attempted operations per ledger. On exhaustion new I/O
fails closed with `chunkfs.ErrBudget`.

The Linux guarded SberDisk FUSE CLI gains:

```
-max-live-transfer-bytes 500000000
```

The default is 500,000,000 decimal bytes, maximum 1,000,000,000.
It is independently constrained from the
`-max-live-file-bytes 100000000` per-file size guard.

The `-action preflight` remains **READ-ONLY** and does not create
a transfer ledger or require write approvals. A live mount
or subsequent finalize/cleanup/recovery action attaches the same
persistent budget before opening the namespace.

## Verified

`TestV99TransferBudgetDurabilityAndFailClosed`:
- attempted immutable write, full remote read and conflicting
  immutable re-upload consume reservations as designed;
- reopening the budget preserves the reserved amount;
- a second request is rejected on exhaustion;
- changing the sandbox or cap is rejected;
- deleting the budget journal while the namespace exists cannot
  silently reset counters.

`TestV99TransferBudgetStreamsReserveKnownFullSize`:
- a 7,000-byte ordinary final object reserves 7,000 on upload and
  7,000 on full readback, rather than the larger 10,000-byte
  maximum file cap;
- a 500-byte ranged read reserves another 500.

`TestV99TransferBudgetConcurrentWritersAndLock`:
- 60 concurrent POST requests contend against a 24-block budget,
  exactly 24 are admitted with Go race detection;
- a second process/instance opening the same budget is rejected.

`TestV99TransferBudgetNoOvercommitFromCancelledContext`:
- cancelled operations do not consume budget;
- limits over 1 GB are rejected.

The existing stock Transmission 4.0.5 integration now exercises
**TransferBudget -> production SDK -> TLS mock** end-to-end, through
kernel FUSE and two final objects. Test fixture observations:

```
V99_DURABLE_TRANSFER_ADMISSION_PASS pessimistic_reserved_bytes=9240576 max_bytes=40000000 ops=121
V97_REAL_TRANSMISSION_KERNEL_FUSE_SDK_HTTPS_FINAL_GC_PASS files=2 bytes=1310720 uploads=24 deletes=22
```

The two torrent files total 1,310,720 bytes; remote payload
admission is much larger because verified chunks and final streams
are read/written multiple times. This is expected, not a leak.

## Important limitations

1. **This is NOT a meter of exact WAN wire bytes.** HTTP request and
   response headers, JSON metadata, TLS framing, metadata lookups,
   pre-buffered bytes, DNS, remote retries and server-side effects
   are not accounted as exact wire transfer. The number measures
   pessimistic **admitted application payload** only.
2. A blocked operation may consume an entire reserved amount even
   if zero bytes actually crossed the network. This is deliberate.
3. Cloud API upload POST/DELETE operations remain non-retriable
   without independent reconciliation.
4. Remote deletion may move temporary objects to the SberDisk trash;
   quota reclamation is still not proven by HTTP success.
5. The Ubuntu test container still resolves official hosts locally;
   the live DNS guard correctly refuses real cloud sessions.
6. Files exceeding the individual 100 MB cap or additional requests
   after the ledger is exhausted remain unsupported in this test
   mode. Larger real-account deployment needs separate acceptance.
7. A single `Get` can still incur small unmetered HTTP metadata
   overhead; the test budget is NOT an account billing guarantee.

## Commands

```sh
cd /project
GOMODCACHE=/go/pkg/mod GOPROXY=off GOSUMDB=off go test -race -count=1 ./...
GOMODCACHE=/go/pkg/mod GOPROXY=off GOSUMDB=off go vet ./...

cd integrations/chunkfuse
GOMODCACHE=/go/pkg/mod GOPROXY=off GOSUMDB=off go test -race -count=1 -timeout=210s ./...
GOMODCACHE=/go/pkg/mod GOPROXY=off GOSUMDB=off go build -o /tmp/chunkfuse-v99 .

# This is still only the local offline cloud emulator:
sh testdata/v92_offline_final_publish_gc.sh
V95_INJECT_CRASH=1 sh testdata/v95_transmission_real_client_offline.sh
```

No real SberDisk writes/deletions were made as part of v99.
