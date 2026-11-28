# Bounded sequential reads of ordinary published files

The native retained 512 MiB final passed a complete cold FUSE SHA/EROFS
check, but took about 82 minutes. A separate ordinary rclone copy read the
same provider ID and full SHA in 61.74s. Kernel reads of 128 KiB previously
used a separate signed range GET plus fresh before/after identity and owned
receipt checks on every call. The existing cache only grouped tiny reads.

Large sequential reads now reuse a 1 MiB payload window within the existing
shared `ReadCache` RAM ceiling. The CLI's 16 MiB cache default is unchanged.
No disk cache, full local final, metadata TTL or new configuration is added.

| Read pattern | Payload admission |
| --- | --- |
| At most 4 KiB, file at least 32 KiB | Existing 32 KiB windows |
| File above 32 MiB, complete 16–128 KiB requests, adjacent successful reads of the same publication | Up to 1 MiB window |
| First/random read without an existing matching window | Original exact range |
| Request crosses its aligned window or the window exceeds the shared cache cap | Original exact range |
| Provider has no usable revision | Original exact range |
| Cumulative budget refuses prefetch but can admit the requested read | Original exact range |

One owner/end-offset/epoch hint per namespace records successful reads only.
It does not retain an unbounded map of files or streams. Interleaved files
can lose speculative admission; they do not bypass the network gate or
increase memory. Namespace invalidation also invalidates the hint. Cache
keys include the publication owner, window size and aligned offset, so tiny
and larger windows cannot be mistaken for each other.

Every cached result still freshly checks provider ID, available revision
and the original local ownership receipt. A changed revision drops the
entry and fails. Missing or foreign ownership fails before a payload GET.
Fetched windows retain the existing exact signed 206/Content-Range checks,
read/Close error propagation and fresh after-read revision proof. Provenance
is not cached. Source chunk reads, upload/delete/purge semantics, persistent
manifest formats and mutation approvals are unchanged.

The whole prefetched window is reserved in the same cumulative ledger
before IO. Unused bytes and failed attempts are not refunded. Existing RAM
reservations bound concurrent window buffers together with cached chunks;
every miss and fresh proof uses the existing network gate. Metadata-only
observations consume normal ledger operations even when they add no payload.
This can increase operation reservations relative to direct ranges.

The regression reads 4 MiB as 32 consecutive 128 KiB requests. The original
code makes 32 payload GETs; the new code needs five, reserving 4 MiB + 128 KiB
including the initial exact read. The same result passes through the actual
SDK, owned upload receipt and verified local TLS signed-range transport.
Independent random reads retain their original exact payload sizes. Tests
also cover shared RAM eviction, mixed tiny/large concurrent reads, changed
ID/revision, missing/foreign ownership, absent revisions, epoch invalidation
and denied prefetch with successful exact-read fallback.

Focused race and vet passed; the original-code control reproduced both
the synthetic and SDK GET-count failures. Native isolated SDK race passed
in 6.578s on one vCPU / 2 GiB, sampled cgroup peak 559255552 bytes, every
memory event zero. Invocation `d7df147731b447489229720a7742ab69` terminated
successfully with real credentials and external networking inaccessible.
The final full root race passed in 59.649s for ChunkFS, with root vet/build.
An earlier full root run passed in 58.084s before a test-only concurrent
failure-reporting correction. Both built the byte-identical candidate owner.
The first full FUSE/stock run finished in 1418.192s with 269 top-level passes,
99 gated skips and one failure in an existing negative approval fixture.
That test replaced the first digest nibble with `0`, sometimes supplying the
original valid SHA instead of a wrong one. Test-only fix `2a61986` guarantees
a distinct well-formed digest. It passed 64 race repetitions in 39.605s,
including five zero-prefixed original hashes; production approval code did
not change. The original FAIL is retained. The final full rerun passed in
1417.772s: 270 top-level passes / 100 opt-in skips, root and FUSE vet/build.
The extra skip is the new explicitly gated revision-backed kernel profile;
that profile passed separately as described below.

The dedicated gated kernel lifecycle sets a stable provider creation revision
and counts cold final GETs; the older emulator intentionally omits revision
metadata and cannot by itself demonstrate payload reuse in this new branch.
Select `TestLargeOrdinaryAutomaticLifecycleRevisionCacheSDKKernel` with
`SBERDISK_PUBLICATION_KERNEL_WINDOW=1` in the existing isolated FUSE image.
It passed race in 224.48s, including the original one-owner stock, full
source proofs, exact 17-source GC/purge/quota and cold full SHA/EROFS.
Cold kernel readback of 33554469 bytes required 34 payload GETs and admitted
33685541 bytes. Cache statistics were 223 hits / 33 misses and 15728677 bytes
under the unchanged 16 MiB shared cap.

The same gated case passed native VPS race in 265.79s on one vCPU / 2 GiB,
with 13 original sources and the same cold 34 GETs / full SHA / EROFS.
Invocation `270b94f385604040a994c28b16addcc6` exited 0. Its durable metrics
record sampled peak 773169152 bytes, every memory event zero and all test
mounts absent. Real credentials and external networking were inaccessible.

The candidate owner SHA-256 is
`fb6948c25427e7bfc4f567ec6d7cbd8bdfa60ce5d7086f750f5488b9c2d18f21`;
the final broad-suite race binary is
`be2b312c12aaaf3870f7a6dc4e88d58e35242e73de87a9159048c0cb8e77236f`.
Root, dedicated kernel and final broad-suite builds produced the same owner.

No real-provider speedup or full v1 acceptance is claimed yet. The active
fresh 1 GiB actor keeps its original sealed `1373ac6` binaries; its eventual
result cannot validate this later optimization. A separate bounded GET-only
native canary against an already proven final is required after the full
regressions pass. Private snapshots, negative controls and the initial
test-fixture root failure are retained under
`dist/published-sequential-window-wip/`.
