# Bounded sequential reads of ordinary published files

## Timing for slow ordinary FUSE reads

During the original native 3 GiB cold read, the file offset advanced by
1 MiB about every 25 to 30 seconds between 08:43 and 08:47 UTC on
2026-12-04. The TCP byte counters had corresponding idle intervals.
Both provider hostnames resolved to the same addresses, so the socket
observations could not attribute the pause to a specific request phase.
The original mount continued reading and reached offset 2166358016 at
08:55:09 UTC. This observation does not identify a transport fault.

Ordinary SberDisk FUSE reads that take at least two seconds now emit
`CHUNKFS_SLOW_PUBLISHED_READ`. The event records the requested and read
byte counts, whole elapsed time, lookup, range opening, body read and
closing proof durations. A cache hit contributes only lookup time. The
closing duration includes the fresh object and receipt proof. A bounded
retry contributes to the same request's timings. The observer adds no
request, changes no deadline, and records no path, object ID, URL or
credential. The live 3 GiB actor uses its original sealed binary.

Eight Linux race repetitions on verified loopback TLS distinguished
cache hits from exact or window-filling reads without changing the
original GET, ledger and ownership checks. Sixteen FUSE logger cases
verified fixed numeric fields and the minimum duration. Full ChunkFS
race passed in 165.163s. The stock and kernel FUSE case delayed one
cold range's response headers by 2300ms and confirmed the delay under
`range_open_ms`. It passed in 225.024s, verifying the 33554469-byte final,
34 payload GETs and `EROFS` after 13 source GC/purge effects. Vet and
the owner build passed. That one-CPU, 2 GiB test exited with a peak of
867860480 bytes, zero memory events and no remaining test mounts.

The same isolated kernel timing case passed on the VPS in 382.53s.
Invocation `5221010bc46d4fba8a299833c46e03e3` ran with a quarter of one
vCPU, a 1.5 GiB ceiling and zero swap. It completed with 16 source
GC/purge effects against the local emulator, the same full cold digest and
34 payload GETs. The cgroup recorded 363696128 peak bytes and zero memory
events, and exited with no remaining test mounts. The native log SHA-256
is `0f07ccf9af0cd7d6efc0a66c5950317cd487f3d3f8f97622164b9d0865903c98`.

## Sequential payload windows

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
| File above 32 MiB, requests of at least 16 KiB and below 1 MiB, adjacent successful reads of the same publication | Up to 1 MiB window |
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

The separate real-provider read-only canary then passed in **70.31s** on the
VPS, invocation `277adb602872451e9019b8f958cb9d00`. It read 16 MiB at zero
and two 32 KiB ranges at the midpoint/tail of the already proven 512 MiB
final, checked each against the independent original seed, and enforced
EROFS. Actual cache statistics were 111 hits / 16 misses, exactly 16 MiB RAM;
admitted payload was 16973824 bytes for 16842752 logical bytes. Every hit
still performed its normal fresh proof. Peak process-group memory was
38006784 bytes, every memory event zero. Ordinary TLS and authorization
worked; there were no cloud mutations.

The same original 20 GB ledger advanced normally by 16973824 bytes and
162 operations to **14410133023 / 20000000000 / 15468**. No limit/spend was
reset or refunded. Independent root review proved successful terminal
journal, absent helper/cgroup/mount and all 2046 original evidence files
except that ledger byte-identical. Production RO stayed unchanged.
Action SHA-256: `fee73f9321530ca26c4f3afce23437e9b93997bd2288346891e0be96cda15c0c`;
root review: `24fe29b8bc10ee0480595b9b85f986de72df796508a2a62c7e6a4f080a49686a`.

This canary proves bounded real cache activation and sampled byte correctness.
It does not reverify every 512 MiB byte with this binary or provide a
same-condition before/after throughput comparison. The earlier 1 GiB actor
kept its original sealed `1373ac6` binaries and failed in upload preflight;
it cannot validate this later optimization or full v1. Private snapshots,
negative controls and initial fixture failures remain in
`dist/published-sequential-window-wip/`. All these actors are consumed.

## Short fragments from unaligned direct reads

A direct kernel read into an unaligned application buffer can arrive as
large requests followed by a short fragment. With 4 KiB pages the tail
can be at most 4 KiB. The previous code used the separate 32 KiB cache
for that fragment and left the recorded sequential offset behind. The
active native 512 MiB controller showed
128 KiB `pread` calls with sampled nonzero page offsets of 224 and 176
bytes. These samples do not change its sealed runtime or prove an
improvement on the real provider.

One adjacent fragment after a successful large read now carries the
publication, end offset and epoch forward to the next request. It may use
an already populated 1 MiB window after a fresh identity, revision and
receipt check. If the window is absent, the fragment reads its exact
range. Only an adjacent large read may fill a large window. Ordinary
tiny-only reads retain their 32 KiB windows. The shared RAM cap and
cumulative transfer reservations still apply.

The split-range regression reads 4 MiB as 32 large/short pairs. The
previous implementation made 64 payload GETs. The updated fixture
passed with at most six, a budget of at most 4 MiB plus 128 KiB, and
fresh provenance observations. A stale revision fails on a short
fragment before any further payload GET. Focused race tests passed in
5.205s, and root/ChunkFUSE vet and the owner build passed.

The independent kernel lifecycle used a buffer shifted by 37 bytes
during cold reads. The previous code got the original bytes but failed
the range count guard with 193 payload GETs. The candidate passed in
220.87s with 34 payload GETs, all 33554469 final bytes verified, EROFS,
and 17 mock provider sources soft-deleted and purged before the cold
mount. The two-CPU, 2 GiB run exited 0 with a 794177536-byte peak and
all memory event counters zero. The earlier failed control is retained.
These counts measure the same cold read workload under loopback TLS.
Native loopback verification of the same owner and fixtures passed in
`a14c7b3eb9b94553945f5c4525da676f` under one CPU and 2 GiB. The native
kernel test took 253.74s and also used 34 cold payload GETs. The two
race binaries exited 0, mounts and cgroup were absent, and peak memory
was 561287168 bytes with zero memory events. Credentials were inaccessible.
The production RO service stayed on its original PID with zero restarts.
The full Linux race, vet and build run for `ae7583f` started from source
archive SHA-256 `64396633ae47aa14f0738594eec273dbe132a56941ac983b319c22c6190ef574`.

## Separate full 512 MiB cold read with the d3ed635 RC owner

Native invocation `d18dd0e9a1484a4ba4760985c8f143af` started a fresh
nil-writer kernel mount for final ID `1513647636`. A root check verified
the private FUSE mount's `ro` flag and its absence in PID 1's namespace.
The action pins all 536870875 logical bytes and the original SHA-256
`f2b824e690fb8a51825232f70344c92663ae0bd1bbe330894dcdf0d33789a6a3`.
The action SHA-256 is
`6c10aa54f19538553585a833305892fdc294b5ffedbf58788fe7fddd34c65adb`.
The owner matches the separately verified `d3ed635` RC binary with
SHA-256 `c9782c992e7617cafc94df731862e22e4b29b5da80c16a32d14a52c9f3b16753`.

The isolated unit uses one CPU, 1 GiB RAM, no swap and a two-hour
lifetime. The earlier 20 GB ledger was carried at 14410133023 bytes and
15468 operations. At 10:01 UTC it held 14422209615 bytes and 15761
operations. This records startup and read reservations. Full SHA-256,
write-open `EROFS`, cache use and teardown require the terminal proof.
The separate soft-delete scope and production RO continued running.

`scripts/audit_retained_final_read.py` checks the unique terminal report,
the complete final identity and hash, the ledger delta, non-ledger files,
and kernel mount/cgroup teardown. All six focused fixtures passed on the
native VPS with provider networking and credentials inaccessible. The
full local Python suite ran 262 tests with two gated skips.

The same cold read reached the 67108864-byte kernel milestone in the
controller journal. The 20 GB ledger held 14493589423 bytes and 17507
operations in the preceding snapshot. The actor continued under the
original two-hour limit. The milestone records sequential read progress.

A subsequent controller milestone confirmed 134217728 bytes read. At
the latest snapshot the same ledger held 14611737503 bytes and 20395
operations. This invocation uses the sealed `d3ed635` owner throughout.

The last recorded milestone was 268435456 bytes. The original unit then
failed with runtime timeout and SIGTERM, with no whole-file result marker.
The independent terminal inspection confirmed mount and cgroup absence,
2045 non-ledger files byte-identical, and ledger
14809251007 / 20000000000 bytes over 25224 operations. This timed-out
invocation is retained.

## Independent real 112 MiB unaligned comparison

A different native stock test scope, with its verified 117440549-byte
ordinary final and 53 retained sources, provides a fresh comparison on
the real API. Both binaries read the identical 8 MiB prefix with 128 KiB
`preadv` calls into an mmap buffer at byte offset 37. The candidate also
reads the complete final and checks the original SHA-256, EOF and EROFS.
The opened mounts use the original queue, SDK receipts and cumulative
2 GB ledger. The original provider ID and full final SHA-256 are pinned.

The first unit exited before starting the owner. Its mount directory had
become a systemd bind mount due to the write-path setting. Its ledger and
evidence directory remained unchanged. The separate v2 namespace passed
the loopback-only preflight and started real invocation
`97b8e1ce136b475894e58cb4914ce34c` under one CPU and 1 GiB, with a
55-minute runtime limit and zero allowed mutations. The action SHA-256 is
`c2cb5e823778ba2148bc48910dd4b3c4aa1bc63a034772a5483ae43c7a408dfc`.

Both mounts read the same 8388608 bytes and returned the same SHA-256
`9ce7f961670795c537680e189101c6141acb936315777d838356dd256bbc8262`.
The control took 186.576s and reserved 10483392 payload bytes and 256
operations. The candidate took 59.383s and reserved 8519680 payload bytes
and 144 operations. These are sequential readings in one logged VPS
invocation. Ledger operations count admissions. The 3.14-fold elapsed
improvement describes this exact prefix measurement.

The comparison exited 0 after 1024.304s including both mounts. The
candidate read all 117440549 bytes, matched the original SHA-256 and
verified EOF and EROFS. Both owners exited 0, mounts and cgroup were
absent, peak memory was 51564544 bytes and all memory event counters
were zero. The unique journal report matched the terminal result.
All non-ledger evidence remained byte-identical. The ledger carried
1147369300 of 2000000000 bytes over 2709 operations, including
128055013 bytes and 2275 operations for this comparison.

## Full 512 MiB cold read with the updated owner

A separate invocation using packaged `ae7583f` started under
`b69e65050b92441a8645bf7c79d0c1bd` as controller PID 2963376.
It pins the original confirmed final, all 2045 non-ledger files and
the ledger carried from the earlier timed-out invocation
(14809251007 of 20000000000 bytes over 25224 operations). The same
read controller uses 128 KiB application reads. The new action SHA-256
is `a6fc7f72efedef48c62648de03aa598b2a1ef59afb23a58f5fe7f86892821591`.
The isolated preflight passed with one CPU, 1 GiB and a two-hour cap.
The root check observed the FUSE mount as ro in the new namespace and
absent from the host namespace. Full SHA-256 remains pending.

The same test file reached the first 64 MiB milestone after 530.881s
from service start, compared with 1542.074s for the timed-out
`d3ed635` invocation. Those numbers use the systemd start and controller
milestone for each run. They compare two observed intervals, with
different concurrent activity on the VPS. Whole-file verification is
separate.

The terminal observer in invocation `f52e9ab3dac446cc8197bb8e8c94379c`
is waiting on this exact controller with loopback only and credentials
hidden. Its SHA-256 is
`f0b6096874f1b3f869bc02c0353bb3ca0d016552e58044c1f64d40147bdbdc02`.
It binds the full read, ledger, original non-budget evidence and
teardown to the terminal systemd record before saving a local report.

## Stall limits for large publication verification

Large metered whole-file verification reads an ordinary published final
in exact windows of up to 8 MiB. Each attempt now has a two-minute
bound while waiting for response headers or while an individual body
read is in progress. The timer stops between reads so caller pacing
can continue while the range body stays open. The original operation
context still governs metadata, identity verification and the retry.

If a body stalls after a prefix was read, the existing recovery
closes the body, checks the original provider ID/revision and receipt,
then reserves and requests only the unread remainder. Each window
allows one retry. A failed close, changed identity, or exhausted
transfer budget still stops recovery.

The trusted-loopback TLS regression delivered 1024 bytes, waited
through a caller pause and then stalled the active read. The earlier
implementation reached the four-second parent deadline. The updated
path recovered exactly bytes 1024–8191, matched the complete response and
charged 15360 bytes over four operations. The adjacent tests covered
changed revision, persistent failure and a refused retry reservation.

Focused Linux race passed in 2.521s. Full ChunkFS and SDK race passed
in 103.243s and 38.698s, and root/ChunkFUSE vet and owner build passed.
The final container exited 0 with a 1249300480-byte peak and all
memory event counters zero. The one-CPU native loopback invocation
`6706f5598eb842a1bb23480bd2c6f569` passed eight tests and subtests in
2.450s with a 41369600-byte peak, all memory events zero and the
provider credential hidden. Real large verification with this bound
is pending.

## Stall limit for direct FUSE publication reads

The earlier `ae7583f` cold 512 MiB actor reached a `pread` at the
178 MiB boundary. Its position and transfer ledger remained stationary
across checks from 15:25 to 15:32 UTC. The actor returned a FUSE read
timeout after 2304.26s. The exact failing transport stage is unresolved.
The independent terminal audit matched the sealed failed result, confirmed
mount and cgroup absence, and verified all 2045 non-budget files. The ledger
reached 14997077183 of 20000000000 bytes over 28430 attempts. Peak memory
was 56336384 bytes with zero memory events. Whole-file SHA is pending.

The ordinary publication path used by FUSE `ReadAt`, including cache
fills, now uses the same active range timeout. The original context
still pins the provider identity and receipt on close. A stalled direct
read returns an error to FUSE after the range times out and the close
checks finish. The transfer ledger charges one range attempt. The
whole-file verifier retains its separate, metered remainder retry.

With a trusted loopback TLS response that stopped after 1024 bytes,
the prior direct read waited for the four-second outer deadline. The
updated direct read returned the range timeout with its parent context
still live, one exact GET and one ledger reservation. The new subtest
passed in 0.27s, and 28 publication tests and subtests passed under
Linux race in 9.211s.

Full ChunkFS race passed in 113.982s with root and ChunkFUSE vet and
owner build. The isolated native one-CPU TLS run passed four tests and
subtests in a 6.162s unit with zero memory events, a 1 GiB memory limit
and credentials masked. Its direct stall case took 0.26s. The real
provider still needs a separate full-file read with the updated owner.

## One metered retry for a direct publication read

When the first direct range fails with a transient timeout, truncated
response or signed HTTP 502, the metered FUSE path can request the same
exact interval once. It retains the original network permit, paces and
reserves the entire interval again, and requires the original receipt,
provider ID, size and available revision. A body close or identity
failure stops recovery before a retry. The second response replaces
the whole interval, including any bytes returned by the first attempt.

A failed window fill whose retry admission is denied returns the failure
without opening another, smaller cache request. A fill rejected before
its first GET can still fall back to the original caller range. The
existing whole-file verification path still retries only the unread
remainder within its separate range and budget.

The prior implementation returned the active body timeout with one GET
and a 1024-byte prefix in the regression control. The updated signed TLS
tests passed whole-interval replacement, a second stall, changed revision
and refused cache retry. They check exact Range headers, the durable ledger
and a single network permit. Focused Linux race passed in 9.456s.

Full ChunkFS race passed in 119.352s with root and ChunkFUSE vet and
owner build. The first one-CPU native test stopped because the fixture
inherited a journal directory mode other than 0700. Creating that directory
with mode 0700 fixed the fixture. The separate run under umask 0022
passed nine tests and subtests in a 7.378s unit, with the token hidden
and all memory event counters zero. The production owner stayed identical.

A fresh 512 MiB provider read started with `adaac40` on one CPU and
1 GiB RAM, invocation `cdab187c0a3f480a9c68081d83905326`. Its exact
read-only action SHA-256 is
`838859d4bef2a497c446292221b493918415b06ab9e8ca5db484b84dcc2c7ab1`.
The plan carries 14997077183 of 20000000000 bytes over 28430 attempts,
pins the same original final and 2045 non-ledger files, and checks its
800 MiB and 12000-attempt action caps around each application read.
Its mount was independently observed `ro`. The observer started in
invocation `b0b3efaebfd048f59a85e1b816304b1f` with the credential
directory hidden and loopback only. The full SHA is pending.

### Truncated cache fill through kernel FUSE

Set `SBERDISK_PUBLICATION_KERNEL_RANGE_RETRY=1` and select
`TestLargeOrdinaryLifecycleColdRangeRetrySDKKernel` in the network-disabled
stock Transmission and FUSE test image. The one-owner fixture publishes
33554469 bytes and completes GC and purge before the cold mount. Only the
first cold GET of `bytes=1048576-2097151` for the verified final gets a 1024-byte
body. The fixture checks that exactly two GETs used this range, then requires
the complete SHA-256, EROFS, an unchanged final ID and both owners' unmounts.

The `058712a` control had a kernel read EIO after the truncated response
and exited the fixture after 218.84s. The same fixture with `c9c689f` passed
Linux race in 242.57s, with 35 cold payload GETs including the repeat,
21 confirmed GC and purge effects, and no remaining test mount. Vet passed.
The candidate used one CPU and 2 GiB without swap, reached a cgroup peak
of 817229824 bytes and recorded zero memory events. This fixture exercises
the download-by-ID route against the local TLS emulator. The signed-URL
fault matrix uses the separate SDK loopback tests above.

On the VPS, the same fixture passed in 239.41s under invocation
`2c6017477abf40018a0e57ad5e9f3c58`. The one-CPU unit used a 1536 MiB
limit with no swap, a private loopback-only network, and a masked
credential directory. It confirmed 13 source effects of each kind,
two exact requests for the interrupted window and full cold SHA-256
with 35 payload GETs and EROFS. Its peak was 331100160 bytes with zero
memory events. The terminal journal and local checks confirmed exit 0
and absence of the test mounts and cgroup.

## Stage and HTTP diagnostics for published reads

The `adaac40` full 512 MiB provider reader advanced past the earlier
178 MiB stall and confirmed the 192 MiB checkpoint. It exited 1 on a
kernel EIO after 1530.34s. The owner recorded `cause=unknown`, so the
provider-side cause is unresolved. The independent terminal audit bound
the failed report to the invocation, confirmed mount and cgroup absence,
and matched all 2045 non-budget files. The reader spent 219283456 payload
bytes over 3757 attempts. Its carried ledger reached 15216360639 of
20000000000 bytes over 32187 attempts. Peak memory was 55091200 bytes,
with zero memory events.

Published-read diagnostics now distinguish metadata lookup, exact-range
headers, body reads, close proof and retry admission. The kernel errno
and error chain are preserved. For exact-range responses, logs report the
numeric HTTP status and fixed reason `status`, `content_range` or
`content_length`. They exclude headers, URLs, paths and credentials.

A trusted TLS fixture returned a malformed `Content-Range` with HTTP
206. The earlier owner surfaced EIO with `cause=unknown`. The same
fixture now logs `range_contract`, `published_range_open`, `http=206`
and `range_problem=content_range`. It checks that private values stay
out of the log. This reproduces an ambiguous diagnostic, and the live
cause still needs an observation with the new build.

Linux focused FUSE race passed in 1.152s, full ChunkFS and SDK race in
99.551s and 37.554s, and both module vet checks and owner build passed.
The isolated container exited 0 with peak 1354625024 bytes and zero
memory events.

The exact `14fa896` owner then passed a bounded 64 MiB provider read at
offset 184549376 (176–240 MiB) in 462.4s. The range's SHA-256 matched the
independent virtual seed and the kernel returned EROFS. The terminal
audit SHA-256 is
`5b6efe4993fae682eb16a072623ef4442f447c0c2bbea7812b619b126ac44c7f`.
It confirmed all 2045 non-budget files, no remaining mount or cgroup,
67239936 payload bytes over 1152 attempts, and a 55717888-byte memory
peak with zero memory events. The full ledger was 15283600575 of
20000000000 bytes over 33339 attempts. The earlier EIO did not recur
during this range read.

A fresh full-file read with the same owner is active in invocation
`5c7258639910482d94b4319dee17f093`. Its sealed action SHA-256 is
`b50366085959731cd6b2419a53e5d7815d2a43fcb9757447f33c6a0b2bd35e1f`.
It carries the range reader's ledger, caps the additional action at
800 MiB and 12000 attempts, and records the exact offset of a kernel
read failure. The mount was observed read-only. The terminal observer
in invocation `45d3e06775d64ee9891f8ac8e378c775` will match the original
full-file SHA-256, ledger and teardown. Full-file proof is pending.

That full reader exited 1 after 242.83s on EIO at byte 35651584
(34 MiB). Its diagnostics identify `connection_reset` in
`published_range_open`, before the exact-range headers were accepted.
The independent terminal audit confirmed all 2045 non-budget files,
mount and cgroup absence, a 52838400-byte peak and zero memory events.
The cumulative ledger reached 15320431807 of 20000000000 bytes over
33953 attempts.

The exact-range GET retry now handles `ECONNRESET`. It uses the same
single retry, separate transfer admission and original identity checks.
The TLS loopback control reset a TCP connection before response headers.
The old reader returned the reset after one GET. The updated reader
issued two metered GETs for the original interval and returned all the
expected bytes. Focused ChunkFS race passed in 4.645s, the Windows ChunkFS
test binary cross-compiled, and Linux root/ChunkFUSE vet, owner build and
the native lifecycle test build passed.

### Native full-file read of the 475c9e8 release candidate

The full retained 512 MiB final is being rechecked by the packaged
`475c9e8` owner, SHA-256
`eaa7cca7f08ace2c90826b0186116445db4414ef5a8e3321519bb31c441dbe54`.
The exact action SHA-256 is
`9cb62390a6aea632f20cab91d4e1a9a60695792f082c54f742ceaf0111b72c4a`.
It carries the original ledger at 15320431807 of 20000000000 bytes over
33953 operations and bounds the new reads to 800 MiB and 12000 operations.
The read-only process has one CPU, 1 GiB without swap and two hours. Its
first preparation stopped before FUSE startup because the systemd writable
mountpoint path created a self-bind. The loopback-only namespace check
identified that condition. The separate v2 launch grants write access to
the parent sandbox and explicitly binds the SDK journal read-only.

Invocation `ee2da3bc90624ed3b9b69e5ebed86ed7` read through the 384 MiB
checkpoint, beyond the previous connection reset at 34 MiB. The terminal
observer `d0aacdedd57d4d88aa51322ae1fb6c5c` has a private network and no
credential access. Full SHA-256, EROFS and teardown remain pending.

The exact invocation then completed the entire 536870875-byte kernel read
in 3516.10s. The independent terminal audit matched provider ID 1513647636,
the expected full SHA-256
`f2b824e690fb8a51825232f70344c92663ae0bd1bbe330894dcdf0d33789a6a3`,
and EROFS. It also checked the 2045 non-budget files, owner exit and absence
of the private mount and cgroup. The terminal audit SHA-256 is
`4d8f49ecd3c5687d3281fa3ae4d59e16593622b071a960c1399223ac1e4f3124`.

Peak memory was 57954304 bytes with zero memory events. The cache reported
7678 hits and 512 misses. This invocation reserved 537001947 payload bytes
over 9216 operations, carrying the ledger to 15857433754 of 20000000000
bytes over 43169 operations. The independent audit made zero provider
calls. This closes the whole-file cold FUSE check for this retained final.

### SDK cache fills reuse the exact range close proof

The 9216 operations in the completed 512 MiB kernel read are durable
ledger admissions. The SDK can make several HTTP requests under one
range admission. Each cache hit still requires one fresh metadata and
local receipt proof. A successful SDK window fill previously admitted
the cache's initial observation, the range itself and a second cache
observation after the range's own close verification.

The cache now passes the exact observed ID and revision tuple into the
SDK range. The SDK checks it before opening the signed range and at
close, with a fresh original receipt check at both points. This includes
optional revision fields appearing or disappearing. The cache copies
bytes to the caller only after the close proof succeeds. A store without
the pinned-range capability retains the independent cache close
observation. Each hit still checks fresh identity and the cache continues
to reserve the complete admitted range before transfer.

For 32 sequential 128 KiB reads through the SDK and verified loopback
TLS, the sealed baseline made 45 metadata GETs and 40 ledger admissions.
The candidate made 41 metadata GETs and 36 admissions with the same five
signed GETs and 4325376 reserved bytes. The SDK regression also exercises
an optional revision field appearing during a fill, stale cache hits and
a missing original receipt. The 512 MiB trace had 512 misses. Repeating
that access pattern with the new path would save one metadata GET and one
admission per successful fill. No real-provider timing comparison has
been run for this change.

The focused Linux race suite passed in 9.647s and the full ChunkFS race
suite in 118.661s. ChunkFS and ChunkFUSE vet and the owner build passed.
The first focused run exposed two stale fixture assumptions. The failed
fill could evict the cache entry selected for the later hit check, and
the tiny-sector fixture still expected the old extra admission. The
final suite used a three-window budget for the former and checked the
new exact operation count for the latter.

On the one-vCPU VPS, native invocation
`df0e1f4fce8b4b9aa0cde44fc6997db4` passed the two SDK race tests in
8.302s with a half-CPU quota, 1 GiB memory cap and no swap. It used
only loopback TLS, with credentials inaccessible. The cgroup recorded
535592960 peak bytes and zero memory events before exit.

The gated stock/kernel race test passed in 218.56s. It published
33554469 bytes, proved and purged 14 owned source blocks, then reopened
the final read-only and matched its full SHA-256 and EROFS. The injected
truncation of the 1 MiB window required exactly two attempts. The cold
read used 35 signed payload GETs including that retry. The container
recorded 974024704 peak bytes and zero memory events. Its launcher
returned 1 because its log matcher omitted the range field between the
retry marker and attempt count. The Go test log contains its terminal
PASS and the separate ChunkFUSE vet and owner build exited 0.

### Larger direct requests on read-only ChunkFUSE mounts

The read-only SberDisk namespace with ordinary publication and a large
file allowance now negotiates up to 1 MiB per kernel request. go-fuse
sets both the kernel page limit and `max_read` from its request-size
option, even on a read-only mount. Read-write, legacy and offline mounts
retain their usual negotiation. Files remain direct IO. Large partial
requests can use the existing 1 MiB payload window and shared RAM cap.
A full 1 MiB request follows the exact range path. All requests retain
their original fresh revision, identity and receipt checks.

Two network-isolated Linux runs used one CPU and 2 GiB with no swap.
Each read the same 33554469 final bytes through a fresh kernel mount,
verified full SHA-256 and EROFS, and recovered one deliberately
truncated signed range with exactly two attempts.

| Cold read metric | Previous mount | Larger request mount |
| --- | ---: | ---: |
| Observed kernel `max_read` | 131072 | 1048576 |
| Final metadata GETs | 454 | 197 |
| Signed payload GETs | 35 | 35 |
| Ledger admissions | 419 | 162 |
| Reserved payload bytes | 34734080 | 34865189 |
| Peak bytes for the whole container | 851161088 | 859037696 |

Both runs exited 0 with zero memory events. The phases before cold
read used 16 and 17 source objects respectively. The comparison of
requests applies to the isolated cold phase and the workload's 256 KiB
read buffer. It does not establish a timing improvement on the real
provider or for an application with smaller read buffers.

The larger-window SDK/race checks and full ChunkFS race passed, with
the latter taking 114.975s. ChunkFS and ChunkFUSE vet and the owner
build passed. Native VPS invocation `0988daa81c064c47815be7e7a48aa115`
passed the same fixture in 266.74s on kernel 6.8.0-106-generic. It observed
`max_read=1048576`, 197 metadata GETs, 35 payload GETs and 162 ledger
admissions for the entire 33554469-byte cold final. The exact injected
range recovered in two attempts and all 16 source effects were confirmed
in the loopback test. The service used 75% of one CPU, 1 GiB and no swap,
exited 0 with 333692928 peak bytes and zero memory events, and verified
mount absence. The separate whole-file real 1 GiB read used its original
sealed build.

### Isolated signed range retry after a timeout

A verified HTTP/2 fixture kept another signed response active on the
same connection. The previous direct-range and streaming paths each
reused that connection for their one allowed retry. Both hit a second
deadline in all three race repetitions.

After a signed range timeout, the existing repeat uses a separate TLS
connection with reuse disabled. The direct read replaces the entire
interval. Streaming verification requests the exact unread remainder.
The same ledger charges, network permits and fresh receipt, ID and
revision checks apply. The concurrently held stream retained its
connection and returned all of its bytes.

The focused Linux matrix passed five race repetitions in 22.443s.
It covered direct and streaming recovery, exact byte and operation
accounting, refusal when the ledger cannot fund a repeat, and a
changed revision. The first fixed test build stopped on two stale
calls to the range opener. The complete repeat used the corrected
call sites.

Full Linux ChunkFS race passed in 135.407s. The kernel FUSE race
passed in 217.996s with a 33554469-byte stock Transmission final,
15 confirmed source GC/purge effects, cold SHA-256 and `EROFS`.
The injected truncated 1 MiB interval used exactly two attempts.
ChunkFS and ChunkFUSE vet and the owner build passed. The one-CPU,
2 GiB network-isolated container exited 0 with 1084133376 peak
bytes and zero memory events. The HTTP/2 stall fixture and kernel
truncation fixture are separate local checks.

| Private validation log | SHA-256 |
| --- | --- |
| Negative race control | `95f5f649be9539785ed41a4e3fc6547eb294b63130c6f255af919c0a201a5e98` |
| Five fixed race repetitions | `fe749a98ac53f00415c530cd5a9ae0555f8da8d5e2b660439684e5d4ccb76b77` |
| Full ChunkFS race | `06e4c7c407a887c40112c30190a59dc09f23c1c7c3f53744aa0731ceb65183ab` |
| Kernel FUSE race | `a8a03e0fa88bee6288fc0ee46acee9312abaa55d440a0ee923018db0a42d6cd4` |

### Isolated signed range retry after a TCP reset

A classified connection reset now selects the independent signed
TLS transport for the existing range retry. Direct reads replace
the requested interval. Streaming verification reads the unread
remainder. Both paths retain their original admission, exact range
and ownership checks.

The verified HTTP/2 control held an active signed peer. An ordinary
probe used that peer's connection. The old retry policy selected the
same socket after a typed reset. The fixed policy used a different
connection, returned the exact five requested bytes and completed the
held peer with its original bytes. The retry context test injects the
typed reset at the classification boundary. The adjacent direct-range
test resets an actual TLS TCP connection and verifies the retry counts.

Five focused Linux race repetitions passed in 12.398s. Full ChunkFS
race passed in 146.870s (357 passes including subtests). The
stock and cold kernel FUSE run passed in 221.673s. It verified the
33554469-byte final and `EROFS`, confirmed 16 source purges and
recovered the separate truncated 1 MiB cold interval in two attempts.
Both vet checks and the owner build passed. The one-CPU, 2 GiB
network-disabled container exited 0 with 1127718912 peak bytes, zero
memory events and no remaining FUSE mounts.

| Private validation log | SHA-256 |
| --- | --- |
| Old HTTP/2 policy | `c529ed2fedeb99fe412891e63fbfa0a87875e160123c8cd62191631dbf8025d8` |
| Five fixed race repetitions | `78ff8af87e7c3da90b30a3a5c0a881ea22d95866b038f4b6b2c9a96386732b62` |
| Full ChunkFS race | `ee7a85bf5a83e7c892c18f3b6149e17667e7a0abe5c91d8de5e29b2a02e2fa43` |
| Focused FUSE race | `abb9c92f251832bd14286bac3d2fff1d253c445adfd0875d46dc1923032e1050` |
| Built owner | `a2549b2c54025869eb935f5b8154ea7ae9feda2de23c984a49d225a7ff1cd93a` |

### Retry an early EOF in a lengthless range

A streamed 206 response can carry an exact `Content-Range` with
no `Content-Length`. When the body returns EOF with missing bytes,
the streaming verifier treats it as an interrupted range and uses
the existing single retry. The body close checks ownership before
the retry. A fresh range observation and reservation cover only
the unread bytes. A repeated early EOF remains terminal.

The verified HTTP/2 control sent a 1024-byte prefix for an announced
16384-byte range and ended the body cleanly. The old reader stopped
with unexpected EOF after one GET. The fixed reader completed the
full bytes with exactly one GET for the unread 15360 bytes and four
ledger operations including the two identity pins. The separate
persistent-short-range fixture stopped with unexpected EOF after
the retry. The provider emulator saw a single initial upload.

Five focused Linux race repetitions passed in 9.419s. Full ChunkFS
race passed in 148.064s (358 passes including subtests). Focused
ChunkFUSE race passed in 6.034s, including large GC range accounting,
the cold owner purge and published diagnostics. Both vet checks and
the owner build passed. The one-CPU, 2 GiB network-disabled container
exited 0 with 1027350528 peak bytes, zero memory events and no remaining
FUSE mounts.

| Private validation log | SHA-256 |
| --- | --- |
| Old EOF behavior | `d8d61a16714ba4fea2313939dc8e4b9dce570592f08cd7a546fd3c505e5d47ec` |
| Focused Linux race | `cf91677357a94207024b1fb5959547e4b302034f3dae41bac16528f76b4761e3` |
| Full ChunkFS race | `fddc94cce75290cd7f038d48b757681269519f442699a4435c3669f1f1436ab9` |
| Focused FUSE race | `65b72885776a460bfb4ab68809607e72b3dd947cbe7a35f00ec63c8ff5180968` |
| Built owner | `fc3450074e199e94105917941b210412db259b6d8aa06c839402a62d220a53cf` |
