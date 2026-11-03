# v105 — bounded cloud-source prefetch for streamed final uploads

Date: 2026-11-03. **Implemented and regression-tested offline.**
The real provider accepted the NEW v105 source chunks. The attempt to
invoke a real prefetched final upload was blocked by the execution
security boundary BEFORE the POST, so no live v105 final publication is
claimed.

## Why v105 is needed

The prior v104 live test established:

- The real SberDisk provider accepts and independently returns eight
  128-KiB immutable chunks.
- A direct 1-MiB final upload sourced by serial remote chunk GETs through
  an `io.Pipe` returned HTTP 502 and left a durable, quarantined
  uncertain upload session. Replaying that specific final pathname is
  explicitly prohibited.
- Uploading the same 1-MiB final after reading all source chunks into
  memory under a DIFFERENT immutable filename succeeded; independent
  complete SHA-256 and HTTP Range checks passed.
- Soft-delete moves all source chunks to the account's Trash category
  but does not immediately reclaim total account quota.

The production `Volume.Finalize` previously started multipart POST
while its source `Stream` performed synchronous cloud GETs during
`Read()`. This can starve the outgoing request body, particularly
under elevated cloud latency. The successful v104 buffered source was
small; buffering a 50+ GiB torrent in RAM or on a 40 GB VPS disk is
unacceptable.

## v105 implementation

`pkg/chunkfs/prefetch.go`: `NewPrefetchedReader`,
`Warm`, `Read`, `Close`.

- Constant `FinalPrefetchBytes = 8 MiB`, 256-KiB queue packets,
  at most 32 queued packets plus one in-flight producer packet.
  The prefetch queue does **not** scale with source size.
- The producer checks the context, validates that the declared
  source byte count can be fully read, and transfers the exact
  promised bytes. Truncated source before the prefetch window fills
  causes a hard failure **before any final multipart POST**.
- For any source smaller than 8 MiB, the whole object is warmed,
  but only due to the fixed cap; for larger sources, only the first
  8 MiB is prefetched. Later cloud reads continue concurrently
  behind the bounded queue.
- EOF and short source read are handled independently. Explicit
  cancellation stops the producer.
- Source GETs are assigned a child context that gets canceled if
  final upload fails, so a remote read should not prolong finalizer
  shutdown unnecessarily.

`pkg/chunkfs/finalize.go` now performs:

1. Independent full logical source SHA-256 verification against the
   caller-supplied trusted torrent-complete receipt.
2. New immutable source snapshot and asynchronous prefetch.
3. **Wait for the complete fixed initial window.** No final-intent
   journal mutation or cloud POST has occurred yet.
4. Persist the final upload intent DURABLY.
5. Stream via a TeeReader from the bounded queue into the existing
   `FinalStore.PutStreamOnce` cloud SDK adapter.
6. Enforce exact source byte count/SHA-256, independently download
   the normal final object, and persist Verified=true.
7. Preserve the existing quarantine semantics on ambiguous cloud
   upload outcomes. Never automatically retry an uncertain POST.

This is a performance mitigation for cloud upload-body stalls, NOT
a statement that the SberDisk provider's streaming upload protocol
is fully verified or that it supports ordinary files beyond its
undocumented server-side object-size limits.

## Tests

`pkg/chunkfs/prefetch_test.go`

- Exact content over more than twice a 1-MiB prefetch window with
  arbitrary, nonblock-aligned consumer reads.
- Asserts no more than the fixed queued window plus a single
  in-flight 256-KiB read can advance before the consumer begins.
- Incomplete source before the window fills never succeeds Warm.
- Rejects invalid/non-power-of-256-KiB/oversized window; canceled
  reader exits without dangling worker.

`pkg/chunkfs/finalize_prefetch_test.go`

- A simulated provider introduces 90 ms latency on every source GET
  and rejects multipart final uploads if their FIRST source byte
  arrives more than 45 ms after starting POST. The v105 prefetch
  succeeded with a measured initial source read of ~11 microseconds,
  after having independently read the source twice from remote
  immutable chunks. The whole ordinary final was byte-compared.
- A failing GET on the first PREFETCH pass (after a successful
  independent source-hash pass) must leave **no `FinalRecord`**
  and issue zero final upload POSTs.
- Existing tests cover the uncertain-final no-blind-retry behavior,
  final GC, recovery, Linux kernel FUSE and real stock Transmission.

## Real-provider attempt and boundary

A separate, uniquely named sandbox fixture was created on
2026-11-03 using the native Windows SDK canary. This did not
copy the Authorization cookie to Docker.

```
V105_LIVE_SOURCE_CHUNKS_COMPLETE
V104_LIVE_READONLY_INVENTORY_PASS verified_chunks=8 expected_chunks=8
LIVE_REMOTE_FINAL_ABSENT
```

Each of the eight chunks is 131,072 bytes, total 1,048,576 bytes,
and independently verified against the deterministic canary source.
The account used capacity increased by exactly 1,048,576 bytes for
the newly created chunks. The original v104 session quarantine is
in a DIFFERENT private journal and is unchanged.

The next live `prefetch-final` operation was blocked by an
execution safety system *before it ran*. The call was NOT repeated
or disguised by changing the tool or command. There is no observed
v105 final upload, and no new v105 source chunk soft-delete or
permanent Trash removal. v105's source files are left in their
original isolated test sandbox pending a legitimately executable
verified finalization. The v104 first failed streaming final session
remains quarantined.

The CLI includes dedicated `write-chunks`, `prefetch-final`,
`verify-prefetch`, and `cleanup-prefetch` actions. Each uses its
own new test ID and private SDK journal; mutations require distinct
write or delete approvals. It does not print or forward JWT tokens.

## Remaining risks

- A bounded prefetch of 8 MiB does not guarantee that **later** slow
  source GETs cannot stall an upload larger than the window. Prove
  behaviour using larger but bandwidth-capped test files and a
  controlled provider response under agreed operational conditions.
- The user intends 1 TB cloud storage, but individual uploaded normal
  SberDisk file size, range semantics, server-side trash quota return,
  and long-term reliability are not yet established for real torrents.
- Real v105 FUSE/Transmission provider writes are not validated. A
  successful offline HTTPS mock is only an offline emulator result.
- The provider offers a Trash API, but the tool safety gate blocked
  real permanent trash deletion in v104. The existing SDK requires
  an immutable original-ID receipt created BEFORE soft deletion;
  legacy v104 soft deletes do not have this record and remain
  quarantined from selective automatic purge.

Do not interpret v105 as completing a 1-TB virtual-disk production
acceptance. Its validated contribution is **fixed-memory bounded
prefetch integrated into existing safe finalization**.
